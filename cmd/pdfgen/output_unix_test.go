//go:build unix

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestReplacedOutputKeepsItsPermissions(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	out := writeFile(t, dir, "out.pdf", "OLD")
	if err := os.Chmod(out, 0o640); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := inProcess(t, "", in, out); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if fi, err := os.Stat(out); err != nil || fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, err %v; want 0640", fi.Mode(), err)
	}
}

// A new file gets what the umask allows, not the owner-only mode that
// temporary files usually have.
func TestNewOutputFollowsTheUmask(t *testing.T) {
	old := syscall.Umask(0o027)
	defer syscall.Umask(old)
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	out := filepath.Join(dir, "out.pdf")
	if code, _, stderr := inProcess(t, "", in, out); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if fi, err := os.Stat(out); err != nil || fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, err %v; want 0640", fi.Mode(), err)
	}
}

func TestOutputThroughASymbolicLinkKeepsTheLink(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	real := writeFile(t, dir, "real.pdf", "OLD")
	link := filepath.Join(dir, "link.pdf")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := inProcess(t, "", in, link); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v, %v", fi, err)
	}
	if got := readPDF(t, real); len(got) < 5 || string(got[:5]) != "%PDF-" {
		t.Errorf("the file behind the link holds %q", got[:min(len(got), 8)])
	}
}

func TestOutputToADeviceIsWrittenInPlace(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	if code, _, stderr := inProcess(t, "", in, os.DevNull); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if fi, err := os.Stat(os.DevNull); err != nil || fi.Mode().IsRegular() {
		t.Errorf("%s is now %v (%v)", os.DevNull, fi, err)
	}
	assertFiles(t, dir, "in.html")
}

// A reader that went away is not a success: the command ends instead of
// hanging or reporting an exit status of 0.
func TestClosedStandardOutputEndsTheCommand(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	r.Close() // nobody reads: every write gets EPIPE
	cmd := exec.Command(binary(t), "-", "-")
	cmd.Stdin = strings.NewReader(page)
	cmd.Stdout = w
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Run()
	w.Close()
	if err == nil {
		t.Fatal("exit status 0 with nobody reading the output")
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("run: %v", err)
	}
	// Either the shell convention for a broken pipe, or the status 1 of a failed write.
	if ws, ok := exit.Sys().(syscall.WaitStatus); !(ok && ws.Signaled() && ws.Signal() == syscall.SIGPIPE) && exit.ExitCode() != 1 {
		t.Errorf("ended with %v, stderr %q", exit, stderr.Bytes())
	}
}
