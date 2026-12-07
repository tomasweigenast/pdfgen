package main

import (
	"context"
	"io"
	"log/slog"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// setupLogging sends the messages of the rendering to w as the options ask
// for, and returns a function that restores the previous output.
func setupLogging(cfg *config, w io.Writer) (restore func()) {
	switch {
	case cfg.quiet:
		restoreLog := logging.SetOutput(w, logging.Silent)
		return restoreLog
	case cfg.debug:
		return setDebugOutput(w)
	case cfg.verbose:
		restoreProgress := logging.SetProgressOutput(w)
		restoreLog := logging.SetOutput(w, slog.LevelInfo)
		return func() { restoreLog(); restoreProgress() }
	}
	return logging.SetOutput(w, slog.LevelWarn)
}

// setDebugOutput sends every message to w, each with the place of the code
// that logged it: "DEBUG: pdfgen file.go:42 (function): message".
func setDebugOutput(w io.Writer) (restore func()) {
	out := &sync.Mutex{}
	previousLogger, previousProgress := logging.Logger, logging.Progress
	logging.Logger = slog.New(&debugHandler{out: out, w: w, name: "pdfgen"})
	logging.Progress = slog.New(&debugHandler{out: out, w: w, name: "pdfgen.progress"})
	return func() { logging.Logger, logging.Progress = previousLogger, previousProgress }
}

type debugHandler struct {
	out   *sync.Mutex
	w     io.Writer
	name  string
	attrs []slog.Attr
}

func (h *debugHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *debugHandler) Handle(_ context.Context, r slog.Record) error {
	file, line, function := callSite(r.PC)
	var b strings.Builder
	b.WriteString(levelName(r.Level))
	b.WriteString(": ")
	b.WriteString(h.name)
	b.WriteByte(' ')
	b.WriteString(file)
	b.WriteByte(':')
	b.WriteString(strconv.Itoa(line))
	b.WriteString(" (")
	b.WriteString(function)
	b.WriteString("): ")
	b.WriteString(r.Message)
	write := func(a slog.Attr) bool {
		b.WriteByte(' ')
		b.WriteString(a.String())
		return true
	}
	for _, a := range h.attrs {
		write(a)
	}
	r.Attrs(write)
	b.WriteByte('\n')
	h.out.Lock()
	defer h.out.Unlock()
	_, err := io.WriteString(h.w, b.String())
	return err
}

func (h *debugHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.attrs = append(append([]slog.Attr(nil), h.attrs...), attrs...)
	return &c
}

func (h *debugHandler) WithGroup(string) slog.Handler { return h }

func levelName(l slog.Level) string {
	switch {
	case l >= slog.LevelError:
		return "ERROR"
	case l >= slog.LevelWarn:
		return "WARNING"
	case l >= slog.LevelInfo:
		return "INFO"
	}
	return "DEBUG"
}

// callSite finds the code that logged a record. The helpers of the logging
// package that format the message are not that code: it is the first caller
// outside them.
func callSite(pc uintptr) (file string, line int, function string) {
	at, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	if !isLoggingHelper(at.Function) {
		return describeFrame(at)
	}
	pcs := make([]uintptr, 32)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	found := false
	for {
		f, more := frames.Next()
		if found && !isLoggingHelper(f.Function) {
			return describeFrame(f)
		}
		if f.Function == at.Function && f.Line == at.Line {
			found = true
		}
		if !more {
			break
		}
	}
	return describeFrame(at)
}

func isLoggingHelper(function string) bool {
	return strings.Contains(function, "/internal/logging.") || strings.HasPrefix(function, "log/slog.")
}

// describeFrame returns the base name of the file, the line and the bare name
// of the function, without its package or receiver.
func describeFrame(f runtime.Frame) (file string, line int, function string) {
	file = f.File
	if i := strings.LastIndexAny(file, `/\`); i >= 0 {
		file = file[i+1:]
	}
	function = f.Function
	if i := strings.LastIndex(function, "/"); i >= 0 {
		function = function[i+1:]
	}
	if i := strings.Index(function, "."); i >= 0 {
		function = function[i+1:]
	}
	if i := strings.LastIndex(function, ")."); i >= 0 {
		function = function[i+2:]
	}
	return file, f.Line, function
}
