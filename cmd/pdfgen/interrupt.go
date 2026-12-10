package main

import (
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// registry holds the functions that remove what a running conversion has
// left on disk: the temporary file of the output and the files of the cache.
type registry struct {
	mu   sync.Mutex
	next int
	fns  map[int]func()
}

// cleanups is the registry of the running command.
var cleanups registry

// add registers fn and returns the function that unregisters it, which the
// caller runs when it has cleaned up by itself.
func (r *registry) add(fn func()) (forget func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fns == nil {
		r.fns = map[int]func(){}
	}
	id := r.next
	r.next++
	r.fns[id] = fn
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.fns, id)
	}
}

// run calls every registered function once.
func (r *registry) run() {
	r.mu.Lock()
	ids := make([]int, 0, len(r.fns))
	fns := r.fns
	r.fns = nil
	for id := range fns {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	for _, id := range ids {
		fns[id]()
	}
}

// handleInterrupts removes the files of a conversion that is cut short and
// exits with the status a shell reports for a process ended by the signal:
// 128 plus its number. The rendering keeps no state that needs more than that.
func handleInterrupts() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-ch
		cleanups.run()
		code := 130
		if sig == syscall.SIGTERM {
			code = 143
		}
		os.Exit(code)
	}()
}
