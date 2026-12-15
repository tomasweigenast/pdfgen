package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var updateCLI = flag.Bool("update-cli", false, "rewrite the golden file of the command-line interface")

// The help text lists every option, its spelling, its values and its
// description, so it is the snapshot of the command-line interface that users
// script against. A change to it shows up in review. Run
//
//	go test -run TestCommandLineSnapshot -update-cli ./cmd/pdfgen
//
// to rewrite the golden file after an intended change.
func TestCommandLineSnapshot(t *testing.T) {
	golden := filepath.Join("testdata", "cli", "help.golden")
	got := helpText()
	if *updateCLI {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v: run go test -run TestCommandLineSnapshot -update-cli ./cmd/pdfgen", err)
	}
	// A checkout with core.autocrlf has CRLF line ends.
	want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
	if string(want) != got {
		t.Errorf("the help text changed; if this is intended, run go test -run TestCommandLineSnapshot -update-cli ./cmd/pdfgen\n--- want\n%s\n--- got\n%s", want, got)
	}
}
