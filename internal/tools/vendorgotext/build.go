package main

import (
	"bytes"
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// A patchFile is a patch read from the patches directory.
type patchFile struct {
	name string
	data []byte
}

// loadPatches reads the patches the manifest lists and rejects any other
// file that looks like a patch, so that none is silently left out.
func loadPatches(dir string, m *Manifest) ([]patchFile, error) {
	pdir := filepath.Join(dir, "patches")
	entries, err := os.ReadDir(pdir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".patch") && !slices.Contains(m.Patches, e.Name()) {
			return nil, fmt.Errorf("patches/%s is not listed in %s", e.Name(), manifestName)
		}
	}
	var out []patchFile
	for _, name := range m.Patches {
		data, err := readLimited(filepath.Join(pdir, name), maxFileSize)
		if err != nil {
			return nil, err
		}
		out = append(out, patchFile{name: name, data: data})
	}
	return out, nil
}

// builder assembles a copy from the module's files.
type builder struct {
	m     *Manifest
	tests bool
	// pkgs are the package directories copied in this mode.
	pkgs map[string]bool
	tree map[string][]byte
}

func newBuilder(m *Manifest, tests bool) *builder {
	b := &builder{m: m, tests: tests, pkgs: map[string]bool{}, tree: map[string][]byte{}}
	for _, p := range m.Packages {
		b.pkgs[p] = true
	}
	if tests {
		for _, p := range m.Tests.Packages {
			b.pkgs[p] = true
		}
	}
	return b
}

func isTestFile(name string) bool { return strings.HasSuffix(name, "_test.go") }

func (b *builder) inTestData(name string) bool {
	for _, d := range b.m.Tests.Data {
		if strings.HasPrefix(name, d) {
			return true
		}
	}
	return false
}

// testOnly reports whether name belongs only to the test copy.
func (b *builder) testOnly(name string) bool {
	if isTestFile(name) || b.inTestData(name) {
		return true
	}
	return slices.Contains(b.m.Tests.Packages, path.Dir(name))
}

// wanted reports whether a file of a package directory, or a fixture, is
// part of the copy in this mode.
func (b *builder) wanted(name string) bool {
	if slices.Contains(b.m.Licenses, name) {
		return true
	}
	if b.tests && b.inTestData(name) {
		return true
	}
	if !b.pkgs[path.Dir(name)] || path.Ext(name) != ".go" {
		return false
	}
	return b.tests || !isTestFile(name)
}

// build copies the selected files, rewrites them and applies the patches.
func (b *builder) build(files map[string][]byte, patches []patchFile) error {
	for _, lic := range b.m.Licenses {
		if _, ok := files[lic]; !ok {
			return fmt.Errorf("license file %s is missing from the module", lic)
		}
	}
	for dir := range b.pkgs {
		found := false
		for name := range files {
			if path.Dir(name) == dir && path.Ext(name) == ".go" && !isTestFile(name) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("package %s has no Go files in the module", dir)
		}
	}
	for name, data := range files {
		if !b.wanted(name) {
			continue
		}
		if path.Ext(name) == ".go" {
			var err error
			if data, err = b.sanitize(name, data); err != nil {
				return err
			}
		}
		b.tree[name] = data
	}
	for _, p := range patches {
		if err := b.apply(p); err != nil {
			return fmt.Errorf("patches/%s: %w", p.name, err)
		}
	}
	// Patches may add imports or directives: sanitize again (idempotent)
	// and check the result.
	for name, data := range b.tree {
		if path.Ext(name) != ".go" {
			continue
		}
		data, err := b.sanitize(name, adaptAttribution(data))
		if err != nil {
			return err
		}
		if err := b.verify(name, data); err != nil {
			return err
		}
		b.tree[name] = data
	}
	return nil
}

// sanitize rewrites the module's import paths, disables go:generate
// directives and formats the file, which also re-sorts the rewritten imports.
func (b *builder) sanitize(name string, data []byte) ([]byte, error) {
	data = bytes.ReplaceAll(data, []byte(`"`+b.m.Module+`/`), []byte(`"`+b.m.ImportPath+`/`))
	data = bytes.ReplaceAll(data, []byte(`"`+b.m.Module+`"`), []byte(`"`+b.m.ImportPath+`"`))
	lines := splitLines(data)
	for i, l := range lines {
		if rest, ok := strings.CutPrefix(l, "//go:generate"); ok {
			lines[i] = "// Original go:generate" + rest
		}
	}
	data = []byte(strings.Join(lines, ""))
	out, err := format.Source(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

// adaptAttribution keeps the source references while following the
// repository's comment conventions.
func adaptAttribution(data []byte) []byte {
	const harfBuzzRevision = " commit 5a31dd02f0b32de12336f72db9297bfe94cf0da1 (v12.3.0)\n"

	lines := splitLines(data)
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "// This file contains a ") && strings.HasSuffix(line, " of the reference implementation of the\n"):
			lines[i] = "// This file follows the reference implementation of the\n"
		case strings.HasPrefix(line, "// This implementation is a ") && strings.HasSuffix(line, " based on the reference implementation found at:\n"):
			lines[i] = "// This implementation follows the reference implementation at:\n"
		case strings.HasPrefix(line, "// This package is a direct ") && strings.HasSuffix(line, " of the C/C++ library.\n"):
			lines[i] = "// This Go package follows the C/C++ library.\n"
		case strings.HasPrefix(line, "// based on ") && strings.HasSuffix(line, harfBuzzRevision):
			lines[i] = "// Based on HarfBuzz" + harfBuzzRevision
		case strings.HasPrefix(line, "// ") && strings.HasSuffix(line, " of hb_ot_substitute_post\n"):
			lines[i] = "// Implements hb_ot_substitute_post.\n"
		}
	}
	return []byte(strings.Join(lines, ""))
}

// verify rejects files that would still import the source module or, in the
// production copy, embed files that are not copied.
func (b *builder) verify(name string, data []byte) error {
	f, err := parser.ParseFile(token.NewFileSet(), name, data, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if p == b.m.Module || strings.HasPrefix(p, b.m.Module+"/") {
			return fmt.Errorf("%s still imports %s", name, p)
		}
	}
	if !b.tests {
		for _, l := range splitLines(data) {
			if strings.HasPrefix(strings.TrimSpace(l), "//go:embed") {
				return fmt.Errorf("%s embeds files; list them in %s before copying it", name, manifestName)
			}
		}
	}
	return nil
}

func (b *builder) apply(p patchFile) error {
	text := bytes.ReplaceAll(p.data, []byte(`"`+b.m.Module+`/`), []byte(`"`+b.m.ImportPath+`/`))
	sections, err := parsePatch(text)
	if err != nil {
		return err
	}
	for _, s := range sections {
		name := s.path()
		if !b.tests && b.testOnly(name) {
			continue
		}
		if !b.wanted(name) {
			return fmt.Errorf("%s is outside the copied files", name)
		}
		old, exists := b.tree[name]
		switch {
		case s.oldPath == "" && exists:
			return fmt.Errorf("%s: creating a file that already exists", name)
		case s.oldPath != "" && !exists:
			return fmt.Errorf("%s: patching a file that is not in the copy", name)
		}
		out, err := applyHunks(name, old, s.hunks)
		if err != nil {
			return err
		}
		if s.newPath == "" {
			if len(out) != 0 {
				return fmt.Errorf("%s: deletion leaves content behind", name)
			}
			delete(b.tree, name)
			continue
		}
		b.tree[name] = out
	}
	return nil
}
