package main

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

func TestCleanupsRunOnceAndForgottenOnesNever(t *testing.T) {
	var r registry
	var mu sync.Mutex
	calls := map[string]int{}
	note := func(name string) func() {
		return func() { mu.Lock(); calls[name]++; mu.Unlock() }
	}
	r.add(note("kept"))
	forget := r.add(note("forgotten"))
	forget()
	forget() // forgetting twice is harmless
	r.run()
	r.run()
	if calls["kept"] != 1 || calls["forgotten"] != 0 {
		t.Errorf("calls = %v", calls)
	}
}

func TestDebugHandlerKeepsAttributes(t *testing.T) {
	var out bytes.Buffer
	restore := setDebugOutput(&out)
	defer restore()
	logger := slog.New(&debugHandler{out: &sync.Mutex{}, w: &out, name: "pdfgen"}).With("a", 1).WithGroup("g")
	logger.Debug("message", "b", 2)
	logger.Error("failed")
	got := out.String()
	for _, want := range []string{"DEBUG: pdfgen unit_test.go:", "message a=1 b=2", "ERROR: pdfgen", "failed a=1"} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

func TestLevelNames(t *testing.T) {
	for level, want := range map[slog.Level]string{
		slog.LevelDebug: "DEBUG", slog.LevelInfo: "INFO", slog.LevelWarn: "WARNING", slog.LevelError: "ERROR",
		slog.LevelError + 4: "ERROR", slog.LevelDebug - 4: "DEBUG",
	} {
		if got := levelName(level); got != want {
			t.Errorf("levelName(%v) = %q, want %q", level, got, want)
		}
	}
}

func TestMachineNameIsNeverEmpty(t *testing.T) {
	if machineName() == "" || readSystemInfo().System == "" {
		t.Error("the system information has an empty name")
	}
}
