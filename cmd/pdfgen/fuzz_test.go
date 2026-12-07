package main

import (
	"errors"
	"strings"
	"testing"
)

func FuzzParseArgs(f *testing.F) {
	for _, args := range [][]string{
		{"in.html", "out.pdf"},
		{"-pq", "-j10", "--no-http", "-", "-"},
		{"-s", "a.css", "--stylesheet=b.css", "-u", "", "--", "-", "-"},
		{"--pdf", "x", "-"},
		{"-z", "1e309", "-t", "-5", "--allowed-protocols", " HTTP, ,data", "-", "-"},
		{"--http-header", "a:b", "--http-header", "c", "-D", "-3", "in", "out"},
		{"-v", "-d", "-h"},
		{"--version", "--info"},
	} {
		f.Add(strings.Join(args, "\x00"))
	}
	f.Fuzz(func(t *testing.T, joined string) {
		args := strings.Split(joined, "\x00")
		cfg, err := parseArgs(args)
		var usage *usageError
		if err != nil {
			if !errors.As(err, &usage) {
				t.Fatalf("parse %q: error %v is not a usage error", args, err)
			}
			return
		}
		if cfg.action != kindBool {
			return
		}
		// Building the fetcher checks the URL options.
		_, _ = newFetcher(cfg)
	})
}
