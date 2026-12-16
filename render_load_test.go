package pdfgen_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// TestRenderLoad exercises the same rendering paths as the short concurrency
// tests. PDFGEN_TEST_LOAD=1 selects the full corpus, matrix and soak. Build
// the cgo soak with -tags=pdfgen_hb_alloc to measure HarfBuzz allocations.
func TestRenderLoad(t *testing.T) {
	heavy := os.Getenv("PDFGEN_TEST_LOAD") == "1" && !testing.Short()
	var paths []string
	if heavy {
		root := testutil.ModuleRoot(t)
		fontFixtures := os.Getenv("PDFGEN_LOAD_FONT_FIXTURES")
		if fontFixtures == "" {
			fontFixtures = filepath.Join(root, ".plan", "spikes", "m14-fontload", "fixtures")
		}
		for _, dir := range []string{filepath.Join(root, "testdata", "bench"), fontFixtures} {
			matches, err := filepath.Glob(filepath.Join(dir, "*.html"))
			if err != nil || len(matches) == 0 {
				t.Fatalf("load fixtures in %s: found %d HTML files (%v)", dir, len(matches), err)
			}
			paths = append(paths, matches...)
		}
	}

	for _, shared := range []bool{true, false} {
		mode := "own"
		if shared {
			mode = "shared"
		}
		if !heavy {
			t.Run(mode+"/smoke", func(t *testing.T) {
				h := concurrencyHTML(t)
				runRenderLoad(t, shared, false, 4, 8, 1, func(int) (*pdfgen.HTML, error) { return h, nil })
			})
			continue
		}
		open := func(i int) (*pdfgen.HTML, error) {
			path := paths[i%len(paths)]
			h, err := pdfgen.HTMLFromFile(path)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			return h, nil
		}
		// Use the same number of whole corpus passes at every concurrency.
		jobs := ((128 + len(paths) - 1) / len(paths)) * len(paths)
		for _, workers := range []int{1, 4, 16, 64} {
			t.Run(fmt.Sprintf("%s/N%d", mode, workers), func(t *testing.T) {
				runRenderLoad(t, shared, true, workers, jobs, 1, open)
			})
		}
		t.Run(mode+"/soak", func(t *testing.T) {
			if _, tracked := harfbuzz.LiveAllocationBytes(); harfbuzz.Available() && !tracked {
				t.Fatal("the cgo soak requires -tags=pdfgen_hb_alloc to measure live HarfBuzz allocations")
			}
			// Each of the five checkpoints follows the same mix of inputs.
			runRenderLoad(t, shared, true, 16, 30*len(paths), 5, open)
		})
	}
}

func runRenderLoad(t *testing.T, shared, measureMemory bool, workers, jobs, rounds int, open func(int) (*pdfgen.HTML, error)) {
	t.Helper()
	// Ordinary fixture warnings would otherwise dominate the log. Keep a
	// recovered panic or a render error visible even if WritePDF succeeds.
	logger := slog.New(slog.NewTextHandler(loadLog{t}, &slog.HandlerOptions{Level: slog.LevelWarn}))
	options := pdfgen.Options{Logger: logger}
	if shared {
		options.FontConfig = pdfgen.NewFontConfiguration()
		options.Cache = pdfgen.NewCache()
	}
	latencies := make([]time.Duration, jobs*rounds)
	baseline := runtime.NumGoroutine()
	if measureMemory {
		logRenderLoadMemory(t, 0)
	}
	var elapsed time.Duration
	for round := range rounds {
		start := time.Now()
		var wg sync.WaitGroup
		var next atomic.Int64
		for range workers {
			wg.Go(func() {
				for i := int(next.Add(1)) - 1; i < jobs; i = int(next.Add(1)) - 1 {
					job := round*jobs + i
					start := time.Now()
					if err := writeLoadPDF(open, job, options, shared); err != nil {
						t.Errorf("job %d: %v", job, err)
					}
					latencies[job] = time.Since(start)
				}
			})
		}
		wg.Wait()
		elapsed += time.Since(start)
		if measureMemory {
			logRenderLoadMemory(t, (round+1)*jobs)
		}
	}
	runtime.KeepAlive(options)
	checkLoadGoroutines(t, baseline)
	slices.Sort(latencies)
	n := len(latencies)
	t.Logf("renders=%d elapsed=%v renders/s=%.2f p50=%v p99=%v",
		n, elapsed, float64(n)/elapsed.Seconds(), latencies[(n+1)/2-1], latencies[(99*n+99)/100-1])
}

func checkLoadGoroutines(t *testing.T, baseline int) {
	t.Helper()
	got := runtime.NumGoroutine()
	if got > baseline {
		// Runtime cleanups can still be running when the render workers stop.
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		deadline := time.NewTimer(time.Second)
		defer deadline.Stop()
		for got > baseline {
			select {
			case <-ticker.C:
				got = runtime.NumGoroutine()
			case <-deadline.C:
				buf := make([]byte, 64<<10)
				t.Errorf("goroutines after load = %d, started with %d\n%s", got, baseline, buf[:runtime.Stack(buf, true)])
				return
			}
		}
	}
	t.Logf("goroutines before=%d after=%d", baseline, got)
}

func writeLoadPDF(open func(int) (*pdfgen.HTML, error), i int, options pdfgen.Options, shared bool) error {
	h, err := open(i)
	if err != nil {
		return err
	}
	if !shared {
		options.FontConfig = pdfgen.NewFontConfiguration()
		options.Cache = pdfgen.NewCache()
	}
	var out bytes.Buffer
	if err := h.WritePDF(&out, options); err != nil {
		return err
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(out.Bytes()), []byte("%%EOF")) {
		return fmt.Errorf("incomplete PDF (%d bytes)", out.Len())
	}
	return nil
}

type loadLog struct{ t *testing.T }

func (l loadLog) Write(p []byte) (int, error) {
	line := string(p)
	if strings.Contains(line, "level=ERROR") || strings.Contains(line, "Text shaping failed for font") || strings.Contains(strings.ToLower(line), "panic") {
		l.t.Error(strings.TrimSpace(line))
	}
	return len(p), nil
}

func logRenderLoadMemory(t *testing.T, completed int) {
	t.Helper()
	var native string
	if _, tracked := harfbuzz.LiveAllocationBytes(); tracked {
		// Go cleanups release native faces and fonts asynchronously. Drain
		// cleanups queued by GC before comparing idle native allocations.
		runtime.GC()
		waitForLoadCleanups(t)
	}
	// Let completed documents go and return idle Go heap pages before taking
	// each sample. The external guard still measures the peak under load.
	debug.FreeOSMemory()
	if _, tracked := harfbuzz.LiveAllocationBytes(); tracked {
		waitForLoadCleanups(t)
	}
	if live, tracked := harfbuzz.LiveAllocationBytes(); tracked {
		native = strconv.FormatUint(live, 10)
	} else if harfbuzz.Available() {
		native = "untracked"
	} else {
		native = "n/a"
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(os.Getpid())).Output()
	if err != nil {
		t.Logf("completed=%d heap_live=%d hb_live_bytes=%s RSS unavailable: %v", completed, stats.HeapAlloc, native, err)
		return
	}
	t.Logf("completed=%d heap_live=%d hb_live_bytes=%s rss_kib=%s", completed, stats.HeapAlloc, native, strings.TrimSpace(string(out)))
}

func waitForLoadCleanups(t *testing.T) {
	t.Helper()
	samples := []metrics.Sample{
		{Name: "/gc/cleanups/queued:cleanups"},
		{Name: "/gc/cleanups/executed:cleanups"},
	}
	deadline := time.Now().Add(time.Second)
	for {
		metrics.Read(samples)
		if samples[1].Value.Uint64() >= samples[0].Value.Uint64() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("Go cleanup queue did not drain before the HarfBuzz memory sample")
		}
		time.Sleep(time.Millisecond)
	}
}
