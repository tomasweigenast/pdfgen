// Package heapbudget bounds the heap that one test or fuzz execution may
// hold. It is meant for fuzz targets: an input that makes the code under test
// allocate without bound would otherwise be stopped only by an external
// guard, which kills the whole process group before the fuzzing coordinator
// can write the input to testdata/fuzz. Failing inside the worker instead
// makes the coordinator record the input like any other crasher.
//
// Behavior once the budget is exceeded:
//
//   - In a fuzz worker (go test -fuzz) the process writes a message to
//     stderr and exits with status [WorkerExitCode]. The coordinator sees a
//     worker that terminated unexpectedly and saves the input it was running
//     under testdata/fuzz/<FuzzName>/.
//   - Anywhere else (a plain go test run, which executes the seed corpus,
//     and the coordinator itself) the test fails with a message through
//     [testing.TB.Errorf]. The package keeps running and reports the other
//     results.
package heapbudget

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/metrics"
	"sync"
	"testing"
	"time"
)

// FuzzLimit is the heap budget of one execution of the fuzz targets that
// guard against runaway allocation. A document or font that makes the code
// hold more than this is a defect, whatever the machine: the fuzz engine
// itself keeps about 100 MiB in each worker, so the code under test gets a
// little over 650 MiB, while the legitimate executions stay far below. It is
// well under the 4 GB at which an external guard would kill the process
// group, which is what keeps the failing input from being saved. Lower it
// locally to catch blowups sooner.
const FuzzLimit = 768 << 20

// WorkerExitCode is the exit status of a fuzz worker that went over budget.
const WorkerExitCode = 3

// sampleInterval is how often the heap is sampled while a test runs. Reading
// one runtime metric costs well under a microsecond and does not stop the
// world, so the sampling is not measurable next to the work being fuzzed.
const sampleInterval = 20 * time.Millisecond

// heapObjects is the memory occupied by heap objects, live or not yet swept.
const heapObjects = "/memory/classes/heap/objects:bytes"

// heapLive is the heap that the most recent collection found reachable.
const heapLive = "/gc/heap/live:bytes"

// gcCycles is the number of collections completed so far.
const gcCycles = "/gc/cycles/total:gc-cycles"

// inWorker reports whether the process is a fuzz worker. The flag is set by
// cmd/go on the workers it starts; the coordinator and plain runs leave it
// unset. It is a variable so the tests of this package can exercise both
// behaviors.
var inWorker = func() bool {
	fl := flag.Lookup("test.fuzzworker")
	return fl != nil && fl.Value.String() == "true"
}

// exit ends the process; the tests of this package do not replace it, they
// run the failing case in a subprocess.
var exit = os.Exit

// Watch starts sampling the heap and fails tb, or ends the fuzz worker, when
// it holds more than limit bytes. Call it at the start of one execution (the
// body of the f.Fuzz callback) and defer the returned stop:
//
//	f.Fuzz(func(t *testing.T, data []byte) {
//		defer heapbudget.Watch(t, budget)()
//		...
//	})
//
// stop ends the sampling goroutine, waits for it, and checks the heap once
// more, so an execution shorter than the sampling interval is covered too.
// It is safe to call more than once.
//
// The sampled figure includes garbage the collector has not swept yet, so a
// reading over the limit is confirmed after a forced collection and only the
// memory that survives counts. That costs time only when the budget is about
// to be reported.
//
// The fuzz engine keeps about 100 MiB of heap in every worker (its mutation
// buffers), which counts against limit. To hunt allocation blowups faster,
// pass a smaller limit, keeping it above that baseline: the execution that
// goes over it is the one recorded. A blowup that is freed within one
// sampling interval, with no collection in between, can go unseen; the
// external RSS guard remains the backstop for those.
func Watch(tb testing.TB, limit uint64) (stop func()) {
	tb.Helper()
	_, _, cycles := heapSizes()
	w := &watcher{tb: tb, limit: limit, startCycles: cycles, done: make(chan struct{}), exited: make(chan struct{})}
	go w.run()
	return w.stop
}

type watcher struct {
	tb    testing.TB
	limit uint64
	// startCycles is the number of completed collections when the watch
	// started. The live heap of a collection counts only once a whole
	// cycle has run after it: before that, the figure is what a previous
	// execution held, which would be blamed on this one.
	startCycles uint64

	once   sync.Once
	done   chan struct{}
	exited chan struct{}

	mu       sync.Mutex
	reported bool
}

func (w *watcher) run() {
	defer close(w.exited)
	ticker := time.NewTicker(sampleInterval)
	defer ticker.Stop()
	for {
		select {
		case <-w.done:
			return
		case <-ticker.C:
			if w.check() {
				return
			}
		}
	}
}

func (w *watcher) stop() {
	w.once.Do(func() {
		close(w.done)
		<-w.exited
		w.check()
	})
}

// check reports whether the budget was exceeded, after having reported it.
func (w *watcher) check() bool {
	got, over := exceeds(w.limit, w.startCycles)
	if !over {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.reported {
		return true
	}
	w.reported = true
	msg := fmt.Sprintf("heap budget exceeded: %d MiB of live heap, limit %d MiB",
		got>>20, w.limit>>20)
	if inWorker() {
		fmt.Fprintf(os.Stderr, "%s: %s\n", w.tb.Name(), msg)
		exit(WorkerExitCode)
		return true
	}
	w.tb.Errorf("%s", msg)
	return true
}

// exceeds reports the heap size when it is over limit. Two figures count: the
// live heap that the last collection marked, which still shows a peak that
// was freed before the execution ended, and the heap objects at this moment,
// which are confirmed after a collection so that garbage does not count. The
// live heap counts only when a collection began and ended after startCycles
// collections: a cycle that was running when the watch started marked what
// the previous execution still held.
func exceeds(limit, startCycles uint64) (uint64, bool) {
	objects, live, cycles := heapSizes()
	if cycles >= startCycles+2 && live > limit {
		return live, true
	}
	if objects <= limit {
		return objects, false
	}
	runtime.GC()
	objects, _, _ = heapSizes()
	return objects, objects > limit
}

func heapSizes() (objects, live, cycles uint64) {
	s := []metrics.Sample{{Name: heapObjects}, {Name: heapLive}, {Name: gcCycles}}
	metrics.Read(s)
	if s[0].Value.Kind() == metrics.KindUint64 {
		objects = s[0].Value.Uint64()
	}
	if s[1].Value.Kind() == metrics.KindUint64 {
		live = s[1].Value.Uint64()
	}
	if s[2].Value.Kind() == metrics.KindUint64 {
		cycles = s[2].Value.Uint64()
	}
	return objects, live, cycles
}
