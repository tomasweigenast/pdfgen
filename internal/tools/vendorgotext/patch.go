package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// A filePatch is one file's section of a unified diff. An empty oldPath
// creates the file and an empty newPath deletes it.
type filePatch struct {
	oldPath, newPath string
	hunks            []hunk
}

// path is the file the section applies to.
func (f *filePatch) path() string {
	if f.newPath != "" {
		return f.newPath
	}
	return f.oldPath
}

type hunk struct {
	header             string
	oldStart, oldCount int
	old, new           []string
}

var hunkRE = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// Git extended headers that describe changes this applier cannot express.
var unsupportedHeaders = []string{
	"rename from ", "rename to ", "copy from ", "copy to ",
	"GIT binary patch", "Binary files ", "old mode ", "new mode ",
}

// parsePatch parses a unified diff with a/ and b/ prefixes, as produced by
// git diff or git format-patch. Text outside file sections (a commit
// message, a signature) is ignored.
func parsePatch(data []byte) ([]*filePatch, error) {
	lines := splitLines(data)
	var files []*filePatch
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		for _, h := range unsupportedHeaders {
			if strings.HasPrefix(line, h) {
				return nil, fmt.Errorf("line %d: unsupported change %q", i+1, strings.TrimSpace(line))
			}
		}
		if !strings.HasPrefix(line, "--- ") {
			if strings.HasPrefix(line, "@@ ") {
				return nil, fmt.Errorf("line %d: hunk outside a file section", i+1)
			}
			continue
		}
		if i+1 >= len(lines) || !strings.HasPrefix(lines[i+1], "+++ ") {
			continue // a "--- " line in a commit message
		}
		oldPath, err := diffPath(line[4:], "a/")
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		newPath, err := diffPath(lines[i+1][4:], "b/")
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+2, err)
		}
		if oldPath == "" && newPath == "" {
			return nil, fmt.Errorf("line %d: both sides are /dev/null", i+1)
		}
		if oldPath != "" && newPath != "" && oldPath != newPath {
			return nil, fmt.Errorf("line %d: renames are not supported (%s -> %s)", i+1, oldPath, newPath)
		}
		fp := &filePatch{oldPath: oldPath, newPath: newPath}
		i += 2
		for i < len(lines) && strings.HasPrefix(lines[i], "@@ ") {
			h, next, err := parseHunk(lines, i)
			if err != nil {
				return nil, err
			}
			fp.hunks = append(fp.hunks, h)
			i = next
		}
		if i < len(lines) {
			l := lines[i]
			if strings.HasPrefix(l, "+") || strings.HasPrefix(l, " ") ||
				(strings.HasPrefix(l, "-") && !strings.HasPrefix(l, "--- ") && l != "-- \n") {
				return nil, fmt.Errorf("line %d: %s: more lines than the hunk header declares", i+1, fp.path())
			}
		}
		if len(fp.hunks) == 0 {
			return nil, fmt.Errorf("%s: file section without hunks", fp.path())
		}
		files = append(files, fp)
		i-- // the loop increments past the last consumed line
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no file changes found")
	}
	return files, nil
}

func diffPath(field, prefix string) (string, error) {
	if tab := strings.IndexByte(field, '\t'); tab >= 0 {
		field = field[:tab]
	}
	field = strings.TrimRight(field, "\r\n")
	if field == "/dev/null" {
		return "", nil
	}
	p, ok := strings.CutPrefix(field, prefix)
	if !ok || !validRel(p) {
		return "", fmt.Errorf("invalid path %q (want %s<path>)", field, prefix)
	}
	return p, nil
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, _ := strconv.Atoi(s)
	return n
}

func parseHunk(lines []string, i int) (hunk, int, error) {
	sub := hunkRE.FindStringSubmatch(lines[i])
	if sub == nil {
		return hunk{}, 0, fmt.Errorf("line %d: malformed hunk header %q", i+1, strings.TrimSpace(lines[i]))
	}
	h := hunk{
		header:   strings.TrimSpace(lines[i]),
		oldStart: atoiDefault(sub[1], 0),
		oldCount: atoiDefault(sub[2], 1),
	}
	newCount := atoiDefault(sub[4], 1)
	i++
	var oldN, newN int
	// last points at the slice that received the previous line, for a
	// following "\ No newline at end of file" marker.
	var last []*[]string
	for oldN < h.oldCount || newN < newCount || (i < len(lines) && strings.HasPrefix(lines[i], `\`)) {
		if i >= len(lines) {
			return hunk{}, 0, fmt.Errorf("%s: truncated hunk", h.header)
		}
		line := lines[i]
		if line == "" {
			return hunk{}, 0, fmt.Errorf("line %d: empty hunk line", i+1)
		}
		body := line[1:]
		switch line[0] {
		case ' ':
			h.old = append(h.old, body)
			h.new = append(h.new, body)
			oldN++
			newN++
			last = []*[]string{&h.old, &h.new}
		case '-':
			h.old = append(h.old, body)
			oldN++
			last = []*[]string{&h.old}
		case '+':
			h.new = append(h.new, body)
			newN++
			last = []*[]string{&h.new}
		case '\\':
			if last == nil {
				return hunk{}, 0, fmt.Errorf("line %d: misplaced %q", i+1, strings.TrimSpace(line))
			}
			for _, s := range last {
				n := len(*s) - 1
				(*s)[n] = strings.TrimSuffix((*s)[n], "\n")
			}
			last = nil
		default:
			return hunk{}, 0, fmt.Errorf("line %d: unexpected line in %s", i+1, h.header)
		}
		i++
		if oldN > h.oldCount || newN > newCount {
			return hunk{}, 0, fmt.Errorf("%s: more lines than its header declares", h.header)
		}
	}
	return h, i, nil
}

// applyHunks applies the hunks to src. Context must match exactly; a hunk may
// move from its stated line, as with git apply, but never overlap a previous
// hunk. Any mismatch is an error.
func applyHunks(name string, src []byte, hunks []hunk) ([]byte, error) {
	lines := splitLines(src)
	var out []string
	pos := 0
	for _, h := range hunks {
		at, err := findHunk(lines, pos, h)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", name, h.header, err)
		}
		out = append(out, lines[pos:at]...)
		out = append(out, h.new...)
		pos = at + len(h.old)
	}
	out = append(out, lines[pos:]...)
	return []byte(strings.Join(out, "")), nil
}

func findHunk(lines []string, pos int, h hunk) (int, error) {
	want := h.oldStart - 1
	if h.oldCount == 0 {
		// A pure insertion goes after line oldStart; without context it
		// cannot be relocated.
		want = h.oldStart
		if len(h.old) == 0 {
			if want < pos || want > len(lines) {
				return 0, fmt.Errorf("insertion point %d is out of range", want)
			}
			return want, nil
		}
	}
	matches := func(at int) bool {
		if at < pos || at+len(h.old) > len(lines) {
			return false
		}
		for k, l := range h.old {
			if lines[at+k] != l {
				return false
			}
		}
		return true
	}
	if matches(want) {
		return want, nil
	}
	// Away from its stated line, a hunk applies only where its context is
	// unique, so a moved block never lands on a lookalike.
	found := -1
	for at := pos; at+len(h.old) <= len(lines); at++ {
		if matches(at) {
			if found >= 0 {
				return 0, fmt.Errorf("context moved and matches at lines %d and %d (ambiguous)", found+1, at+1)
			}
			found = at
		}
	}
	if found < 0 {
		return 0, fmt.Errorf("context does not match (conflict)")
	}
	return found, nil
}

// splitLines splits after each newline, keeping it.
func splitLines(data []byte) []string {
	var lines []string
	for len(data) > 0 {
		n := bytes.IndexByte(data, '\n') + 1
		if n == 0 {
			n = len(data)
		}
		lines = append(lines, string(data[:n]))
		data = data[n:]
	}
	return lines
}
