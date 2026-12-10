package heapbudget

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// sink keeps allocations reachable so the collector cannot free them.
var sink []byte

// recorder is a testing.TB that records failures instead of failing.
type recorder struct {
	testing.TB
	mu   sync.Mutex
	errs []string
}

func (r *recorder) Helper()      {}
func (r *recorder) Name() string { return "recorder" }
func (r *recorder) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errs = append(r.errs, format)
}
func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.errs)
}

func hold(mib int) {
	sink = make([]byte, mib<<20)
	for i := 0; i < len(sink); i += 4096 {
		sink[i] = 1
	}
}

func TestWatchBelowLimitDoesNotFire(t *testing.T) {
	rec := &recorder{TB: t}
	stop := Watch(rec, 512<<20)
	hold(8)
	time.Sleep(3 * sampleInterval)
	stop()
	sink = nil
	if n := rec.count(); n != 0 {
		t.Fatalf("%d failures below the limit", n)
	}
}

func TestWatchAboveLimitFailsTheTest(t *testing.T) {
	rec := &recorder{TB: t}
	stop := Watch(rec, 16<<20)
	hold(64)
	time.Sleep(3 * sampleInterval)
	stop()
	sink = nil
	if n := rec.count(); n != 1 {
		t.Fatalf("%d failures above the limit, want exactly 1", n)
	}
}

func TestWatchChecksOnStopForShortExecutions(t *testing.T) {
	rec := &recorder{TB: t}
	stop := Watch(rec, 16<<20)
	hold(64) // done long before the first sample
	stop()
	sink = nil
	if n := rec.count(); n != 1 {
		t.Fatalf("%d failures, want 1: stop must sample once more", n)
	}
}

func TestWatchIgnoresGarbage(t *testing.T) {
	sink = make([]byte, 128<<20)
	sink = nil
	runtime.GC() // dead before the execution starts, as after a previous one
	rec := &recorder{TB: t}
	stop := Watch(rec, 64<<20)
	time.Sleep(2 * sampleInterval)
	stop()
	if n := rec.count(); n != 0 {
		t.Fatalf("%d failures for garbage", n)
	}
}

func TestWatchIgnoresWhatThePreviousExecutionHeld(t *testing.T) {
	hold(128)
	runtime.GC() // the last collection finds 128 MiB live
	sink = nil   // freed by the previous execution, with no collection since
	rec := &recorder{TB: t}
	stop := Watch(rec, 64<<20)
	time.Sleep(2 * sampleInterval)
	stop()
	if n := rec.count(); n != 0 {
		t.Fatalf("%d failures for the heap of a previous execution", n)
	}
}

func TestWatchCountsAPeakFreedBeforeStop(t *testing.T) {
	rec := &recorder{TB: t}
	stop := Watch(rec, 64<<20)
	hold(128)
	runtime.GC()
	runtime.GC() // a whole cycle marks the peak while the execution runs
	sink = nil
	stop()
	if n := rec.count(); n != 1 {
		t.Fatalf("%d failures, want 1 for a peak freed before stop", n)
	}
}

func TestStopEndsTheSampler(t *testing.T) {
	before := runtime.NumGoroutine()
	rec := &recorder{TB: t}
	for range 20 {
		stop := Watch(rec, 1<<40)
		stop()
		stop() // idempotent
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Fatalf("%d goroutines before, %d after stop", before, after)
	}
	// Nothing is reported after stop, even when the heap grows.
	hold(64)
	time.Sleep(3 * sampleInterval)
	sink = nil
	if n := rec.count(); n != 0 {
		t.Fatalf("%d failures after stop", n)
	}
}

// TestHelper is the body run in a subprocess by the tests below.
func TestHelper(t *testing.T) {
	mode := os.Getenv("HEAPBUDGET_HELPER")
	if mode == "" {
		t.Skip("subprocess only")
	}
	inWorker = func() bool { return mode == "worker" }
	stop := Watch(t, 32<<20)
	defer stop()
	hold(128)
	time.Sleep(5 * time.Second) // the sampler must end the process before this
	t.Log("helper survived")
}

func runHelper(t *testing.T, mode string) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelper$", "-test.v")
	cmd.Env = append(os.Environ(), "HEAPBUDGET_HELPER="+mode)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = ee.ExitCode()
	}
	return string(out), code
}

func TestWorkerExitsWithMessageWhenOverBudget(t *testing.T) {
	out, code := runHelper(t, "worker")
	if code != WorkerExitCode {
		t.Fatalf("exit status %d, want %d\n%s", code, WorkerExitCode, out)
	}
	if !strings.Contains(out, "heap budget exceeded") || strings.Contains(out, "survived") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestPlainRunFailsReadably(t *testing.T) {
	out, code := runHelper(t, "plain")
	if code != 1 {
		t.Fatalf("exit status %d, want 1 (test failure)\n%s", code, out)
	}
	if !strings.Contains(out, "heap budget exceeded") || !strings.Contains(out, "--- FAIL: TestHelper") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}
