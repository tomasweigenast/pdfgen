package main

import (
	"bytes"
	"io"
	"regexp"
	"sync"
)

// credentials matches the password in the user information of a URL:
// scheme://user:password@host.
var credentials = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://[^\s/@:'"]*):[^\s/@'"]*@`)

// redactor hides the passwords of URLs in what is written through it, one
// line at a time so that a URL split between two writes is still found. The
// address of a resource is useful in a message, its credentials are not,
// and the terminal or the log that holds the messages may be shared.
type redactor struct {
	mu  sync.Mutex // the messages of the rendering come from several goroutines
	w   io.Writer
	buf []byte
}

func newRedactor(w io.Writer) *redactor { return &redactor{w: w} }

func (r *redactor) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, p...)
	for {
		i := bytes.IndexByte(r.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		line := r.buf[:i+1]
		_, err := r.w.Write(credentials.ReplaceAll(line, []byte("$1:***@")))
		r.buf = r.buf[i+1:]
		if err != nil {
			return len(p), err
		}
	}
}

// Flush writes the text that does not end with a line break yet.
func (r *redactor) Flush() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.buf) == 0 {
		return nil
	}
	_, err := r.w.Write(credentials.ReplaceAll(r.buf, []byte("$1:***@")))
	r.buf = nil
	return err
}
