package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"unicode/utf8"
)

// Silent is a level above every entry the pipeline writes.
const Silent = slog.LevelError + 4

// SetOutput sends the entries of Logger at level and above to w, one line
// each, as "WARNING: message". It returns a function that restores the
// previous output.
func SetOutput(w io.Writer, level slog.Level) (restore func()) {
	return setHandler(Logger, &lineHandler{out: &lockedWriter{w: w}, level: level})
}

// SetHandler sends the entries of Logger to h, which filters them by level,
// and drops them all when h is nil. It returns a function that restores the
// previous handler.
func SetHandler(h slog.Handler) (restore func()) {
	if h == nil {
		h = slog.DiscardHandler
	}
	return setHandler(Logger, h)
}

// SetProgressOutput sends the rendering steps of Progress to w, and nothing
// when w is nil. It returns a function that restores the previous output.
func SetProgressOutput(w io.Writer) (restore func()) {
	if w == nil {
		return setHandler(Progress, &lineHandler{out: &lockedWriter{w: io.Discard}, level: Silent})
	}
	return setHandler(Progress, &lineHandler{out: &lockedWriter{w: w}, level: slog.LevelInfo})
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) write(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = io.WriteString(l.w, s)
}

// lineHandler writes each entry as a line made of its level and message,
// followed by its attributes.
type lineHandler struct {
	out   *lockedWriter
	level slog.Level
	attrs []slog.Attr
}

func (h *lineHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.level }

func (h *lineHandler) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(levelName(r.Level))
	b.WriteString(": ")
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
	h.out.write(escapeControls(b.String()) + "\n")
	return nil
}

// escapeControls replaces the characters that would end the line or act on
// the terminal that shows it with \x and \u escapes: the line breaks and
// control characters, including the escape sequences of terminals, and the
// Unicode line and paragraph separators. Messages quote what the document
// holds, which an attacker may choose. Tabs stay.
func escapeControls(s string) string {
	clean := true
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if mustEscape(r, n) {
			clean = false
			break
		}
		i += n
	}
	if clean {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && n == 1:
			// A byte that is not UTF-8 may act as a control character on
			// terminals that read 8-bit controls.
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case !mustEscape(r, n):
			b.WriteString(s[i : i+n])
		case r < 0x100:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
		i += n
	}
	return b.String()
}

func mustEscape(r rune, n int) bool {
	return r == utf8.RuneError && n == 1 || r < 0x20 && r != '\t' || r >= 0x7f && r < 0xa0 || r == 0x2028 || r == 0x2029
}

func (h *lineHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.attrs = append(append([]slog.Attr(nil), h.attrs...), attrs...)
	return &c
}

func (h *lineHandler) WithGroup(string) slog.Handler { return h }
