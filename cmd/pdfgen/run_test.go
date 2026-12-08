package main

import (
	"bytes"
	"strings"
	"testing"
)

// inProcess runs the command in this process, which the coverage of the
// command needs, with the given standard input.
func inProcess(t *testing.T, stdin string, args ...string) (code int, stdout, stderr []byte) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.Bytes(), errOut.Bytes()
}
