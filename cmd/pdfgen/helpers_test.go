package main

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
	"unicode/utf16"
)

// runIn runs the command in a directory, with extra environment variables,
// and the given standard input.
func runIn(t *testing.T, dir string, env []string, stdin string, args ...string) result {
	t.Helper()
	cmd := exec.Command(binary(t), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	res := result{stdout: stdout.Bytes(), stderr: stderr.Bytes()}
	if exitErr, ok := err.(*exec.ExitError); ok {
		res.exit = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("run %s: %v", binary(t), err)
	}
	return res
}

// mustRun runs the command and fails the test unless it exits with status 0.
func mustRun(t *testing.T, dir string, stdin string, args ...string) result {
	t.Helper()
	res := runIn(t, dir, nil, stdin, args...)
	if res.exit != 0 {
		t.Fatalf("pdfgen %s: exit %d, stderr %q", strings.Join(args, " "), res.exit, res.stderr)
	}
	return res
}

// stderrLines splits what the command wrote to standard error.
func stderrLines(res result) []string {
	s := strings.TrimRight(string(res.stderr), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// utf16BE encodes text as UTF-16 with the most significant byte first.
func utf16BE(text string) (string, error) {
	units := utf16.Encode([]rune(text))
	b := make([]byte, 0, 2*len(units))
	for _, u := range units {
		b = append(b, byte(u>>8), byte(u))
	}
	return string(b), nil
}
