package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	fakeModule  = "example.com/source"
	fakeVersion = "v0.0.0-20260101000000-0123456789ab"
	fakeCommit  = "0123456789ab0123456789ab0123456789ab0123"
	fakeImport  = "example.com/main/internal/copy"
)

// fakeZip zips testdata/fakemod as the proxy would serve the fake module.
func fakeZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	root := filepath.Join("testdata", "fakemod")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		w, err := zw.Create(fakeModule + "@" + fakeVersion + "/" + filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipSum(t *testing.T, data []byte) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	_, sum, err := readZip(z)
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

type fixture struct {
	root string // the main module
	dir  string // the copy's directory
	zip  string // the fake module zip
	m    Manifest
}

// newFixture lays out a main module with a copy directory holding a
// manifest and the given test patches.
func newFixture(t *testing.T, patches ...string) *fixture {
	t.Helper()
	root := t.TempDir()
	f := &fixture{root: root, dir: filepath.Join(root, "internal", "copy"), zip: filepath.Join(root, "source.zip")}
	data := fakeZip(t)
	writeFile(t, f.zip, data)
	writeFile(t, filepath.Join(root, "source.info"), infoJSON(fakeCommit))
	writeFile(t, filepath.Join(root, "go.mod"), []byte("module example.com/main\n\ngo 1.22\n"))
	writeFile(t, filepath.Join(root, "go.sum"), nil)
	writeFile(t, filepath.Join(f.dir, "doc.go"), []byte("package copy\n"))
	f.m = Manifest{
		Module: fakeModule, Version: fakeVersion, Commit: fakeCommit, Sum: zipSum(t, data),
		ImportPath: fakeImport,
		Packages:   []string{"a", "b"},
		Licenses:   []string{"LICENSE"},
		Local:      []string{"doc.go", manifestName, "patches/"},
		Tests: TestsManifest{
			Packages: []string{"c"},
			Data:     []string{"b/testdata/"},
			Require: []Requirement{{
				Path: "example.com/testdata", Version: "v1.0.0",
				Sum:      "h1:" + strings.Repeat("A", 43) + "=",
				GoModSum: "h1:" + strings.Repeat("B", 43) + "=",
			}},
		},
	}
	for _, p := range patches {
		data, err := os.ReadFile(filepath.Join("testdata", "patches", p))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(f.dir, "patches", p), data)
		f.m.Patches = append(f.m.Patches, p)
	}
	f.writeManifest(t)
	return f
}

func (f *fixture) writeManifest(t *testing.T) {
	t.Helper()
	data, err := json.MarshalIndent(f.m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(f.dir, manifestName), data)
}

func (f *fixture) run(t *testing.T, args ...string) error {
	t.Helper()
	return run(append([]string{"-dir", f.dir, "-zip", f.zip}, args...), io.Discard)
}

func (f *fixture) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeFile(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// snapshot returns every file under dir with its contents.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		out[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameSnapshot(t *testing.T, want, got map[string]string) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("tree has %d files, want %d", len(got), len(want))
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s changed", k)
		}
	}
}

func TestGenerateCopiesRewritesAndPatches(t *testing.T) {
	f := newFixture(t, "0001-b-add-surname.patch", "0002-a-add-extra.patch")
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	got := snapshot(t, f.dir)
	var names []string
	for p := range got {
		rel, _ := filepath.Rel(f.dir, p)
		names = append(names, filepath.ToSlash(rel))
	}
	want := map[string]bool{
		"doc.go": true, manifestName: true, vendorName: true, "LICENSE": true,
		"a/a.go": true, "a/extra.go": true, "b/b.go": true,
		"patches/0001-b-add-surname.patch": true, "patches/0002-a-add-extra.patch": true,
	}
	if len(names) != len(want) {
		t.Fatalf("files %v, want %v", names, want)
	}
	for _, n := range names {
		if !want[n] {
			t.Fatalf("unexpected file %s (have %v)", n, names)
		}
	}

	a := f.read(t, "a/a.go")
	for _, s := range []string{
		`"` + fakeImport + `/b"`,
		"// Copyright 2026 The fake authors. Authorship header kept by the copy.",
		"// Original go:generate go run ../tools",
	} {
		if !strings.Contains(a, s) {
			t.Errorf("a/a.go lacks %q:\n%s", s, a)
		}
	}
	if strings.Contains(a, fakeModule) || strings.Contains(a, "//go:generate") {
		t.Errorf("a/a.go was not rewritten:\n%s", a)
	}
	if b := f.read(t, "b/b.go"); !strings.Contains(b, "func Surname() string") {
		t.Errorf("patch 0001 not applied:\n%s", b)
	}
	extra := f.read(t, "a/extra.go")
	if !strings.Contains(extra, `"`+fakeImport+`/b"`) || strings.Contains(extra, "//go:generate") {
		t.Errorf("patched file was not sanitized:\n%s", extra)
	}

	vendor := f.read(t, vendorName)
	for _, s := range []string{
		"Commit: `" + fakeCommit + "`",
		"`0001-b-add-surname.patch` · SHA-256 `",
		"`0002-a-add-extra.patch` · SHA-256 `",
		"| `a/a.go` |", "| `LICENSE` |",
	} {
		if !strings.Contains(vendor, s) {
			t.Errorf("VENDOR.md lacks %q:\n%s", s, vendor)
		}
	}
	if strings.Index(vendor, "0001-b") > strings.Index(vendor, "0002-a") {
		t.Error("VENDOR.md does not list the patches in order")
	}
	if err := f.run(t, "-check"); err != nil {
		t.Fatalf("check after generate: %v", err)
	}

	// Regenerating is a no-op.
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	sameSnapshot(t, got, snapshot(t, f.dir))
}

func TestConflictingPatchLeavesTreeIntact(t *testing.T) {
	f := newFixture(t, "0001-b-add-surname.patch")
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("testdata", "patches", "0002-b-conflict.patch"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(f.dir, "patches", "0002-b-conflict.patch"), data)
	f.m.Patches = append(f.m.Patches, "0002-b-conflict.patch")
	f.writeManifest(t)
	before := snapshot(t, f.dir)

	err = f.run(t)
	if err == nil || !strings.Contains(err.Error(), "0002-b-conflict.patch") || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("err = %v, want a conflict in 0002-b-conflict.patch", err)
	}
	sameSnapshot(t, before, snapshot(t, f.dir))
}

func TestCheckDetectsDifferences(t *testing.T) {
	f := newFixture(t)
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		edit func()
		undo func()
		want string
	}{{
		name: "edit",
		edit: func() { writeFile(t, filepath.Join(f.dir, "b", "b.go"), []byte(f.read(t, "b/b.go")+"\n// edit\n")) },
		want: "modified b/b.go",
	}, {
		name: "extra",
		edit: func() { writeFile(t, filepath.Join(f.dir, "b", "new.go"), []byte("package b\n")) },
		want: "unexpected b/new.go",
	}, {
		name: "missing",
		edit: func() {
			if err := os.Remove(filepath.Join(f.dir, "LICENSE")); err != nil {
				t.Fatal(err)
			}
		},
		want: "missing LICENSE",
	}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.edit()
			err := f.run(t, "-check")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			// Regenerate to restore the tree for the next case.
			if err := os.Remove(filepath.Join(f.dir, "b", "new.go")); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if err := f.run(t); err != nil {
				t.Fatal(err)
			}
			if err := f.run(t, "-check"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCheckFailsWithoutInstalledCopy(t *testing.T) {
	f := newFixture(t)
	if err := f.run(t, "-check"); err == nil || !strings.Contains(err.Error(), "missing "+vendorName) {
		t.Fatalf("err = %v, want missing files", err)
	}
}

func TestHashMismatchLeavesTreeIntact(t *testing.T) {
	f := newFixture(t)
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	f.m.Sum = "h1:" + strings.Repeat("C", 43) + "="
	f.writeManifest(t)
	before := snapshot(t, f.dir)
	if err := f.run(t); err == nil || !strings.Contains(err.Error(), "manifest pins") {
		t.Fatalf("err = %v, want a hash mismatch", err)
	}
	sameSnapshot(t, before, snapshot(t, f.dir))
}

func TestInstallRefusesUnknownFiles(t *testing.T) {
	f := newFixture(t)
	writeFile(t, filepath.Join(f.dir, "notes.go"), []byte("package copy\n"))
	if err := f.run(t); err == nil || !strings.Contains(err.Error(), "notes.go is not generated") {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, vendorName)); !os.IsNotExist(err) {
		t.Fatalf("install wrote files before refusing: %v", err)
	}
}

func TestInstallRemovesStaleFiles(t *testing.T) {
	f := newFixture(t)
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	f.m.Packages = []string{"a"}
	f.m.Tests.Data = nil
	f.writeManifest(t)
	// a imports b, which the copy no longer has: the build only copies, so
	// this checks file bookkeeping, not compilability.
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "b")); !os.IsNotExist(err) {
		t.Fatalf("stale package b was not removed: %v", err)
	}
	if err := f.run(t, "-check"); err != nil {
		t.Fatal(err)
	}
}

func TestUnlistedPatchIsRejected(t *testing.T) {
	f := newFixture(t)
	writeFile(t, filepath.Join(f.dir, "patches", "0009-stray.patch"), []byte("--- a/b/b.go\n"))
	if err := f.run(t); err == nil || !strings.Contains(err.Error(), "not listed") {
		t.Fatalf("err = %v, want an unlisted patch error", err)
	}
}

func TestTestsModeWritesModule(t *testing.T) {
	f := newFixture(t, "0001-b-add-surname.patch")
	out := filepath.Join(t.TempDir(), "suite")
	if err := f.run(t, "-tests", out); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(out, "internal", "copy")
	for _, name := range []string{"a/a.go", "a/a_test.go", "b/b.go", "b/b_test.go", "c/c.go", "b/testdata/fixture.txt", "LICENSE"} {
		if _, err := os.Stat(filepath.Join(base, filepath.FromSlash(name))); err != nil {
			t.Errorf("test copy lacks %s: %v", name, err)
		}
	}
	for _, name := range []string{"tools/main.go", "b/README.md", vendorName, "doc.go"} {
		if _, err := os.Stat(filepath.Join(base, filepath.FromSlash(name))); !os.IsNotExist(err) {
			t.Errorf("test copy has %s", name)
		}
	}
	if c, err := os.ReadFile(filepath.Join(base, "c", "c.go")); err != nil || !strings.Contains(string(c), `"`+fakeImport+`/a"`) {
		t.Errorf("c/c.go not rewritten: %s %v", c, err)
	}
	mod, _ := os.ReadFile(filepath.Join(out, "go.mod"))
	sum, _ := os.ReadFile(filepath.Join(out, "go.sum"))
	if !strings.Contains(string(mod), "module example.com/main") || !strings.Contains(string(mod), "example.com/testdata v1.0.0") {
		t.Errorf("go.mod:\n%s", mod)
	}
	if !strings.Contains(string(sum), "example.com/testdata v1.0.0/go.mod h1:") {
		t.Errorf("go.sum:\n%s", sum)
	}
	if err := f.run(t, "-tests", out); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Fatalf("err = %v, want refusal to write into a non-empty directory", err)
	}
}

// TestDigestFile checks the generated digest of the copy: it is the same in
// the installed and the test copy, follows the patches and is verified by
// -check.
func TestDigestFile(t *testing.T) {
	digest := func(t *testing.T, f *fixture) string {
		t.Helper()
		if err := f.run(t); err != nil {
			t.Fatal(err)
		}
		src := f.read(t, "a/"+digestFile)
		if !strings.Contains(src, "package a\n") || !strings.Contains(src, "// Code generated by vendorgotext. DO NOT EDIT.") {
			t.Fatalf("unexpected digest file:\n%s", src)
		}
		if _, err := parser.ParseFile(token.NewFileSet(), digestFile, src, 0); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(f.read(t, vendorName), "`a/"+digestFile+"`") {
			t.Error("VENDOR.md does not list the digest file")
		}
		return src
	}

	f := newFixture(t, "0001-b-add-surname.patch")
	f.m.Digest = "a"
	f.writeManifest(t)
	plain := digest(t, f)
	if err := f.run(t, "-check"); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "suite")
	if err := f.run(t, "-tests", out); err != nil {
		t.Fatal(err)
	}
	suite, err := os.ReadFile(filepath.Join(out, "internal", "copy", "a", digestFile))
	if err != nil || string(suite) != plain {
		t.Fatalf("test copy digest differs: %v\n%s", err, suite)
	}

	patched := newFixture(t, "0001-b-add-surname.patch", "0002-a-add-extra.patch")
	patched.m.Digest = "a"
	patched.writeManifest(t)
	if digest(t, patched) == plain {
		t.Fatal("digest did not change with a patch")
	}

	writeFile(t, filepath.Join(f.dir, "a", digestFile), []byte(strings.Replace(plain, `= "`, `= "0`, 1)))
	if err := f.run(t, "-check"); err == nil {
		t.Fatal("check accepted a modified digest")
	}
}

// digestConstant returns the copyDigest declared in a copy_digest.go.
func digestConstant(t *testing.T, src string) string {
	t.Helper()
	_, rest, ok := strings.Cut(src, `copyDigest = "`)
	if !ok {
		t.Fatalf("no copyDigest constant in:\n%s", src)
	}
	digest, _, ok := strings.Cut(rest, `"`)
	if !ok || len(digest) != 2*sha256.Size {
		t.Fatalf("malformed copyDigest in:\n%s", src)
	}
	return digest
}

// TestInstalledCopyDigestMatchesFiles checks the digest declared by the
// installed copy_digest.go is the one computed from the copy's files, so a
// stale or wrongly computed digest is caught without the source module. The
// digest covers the generated files before VENDOR.md and the digest file
// itself are added, excluding the test-only material.
func TestInstalledCopyDigestMatchesFiles(t *testing.T) {
	root, err := findRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "internal", "gotext")
	m, err := loadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Digest == "" {
		t.Fatal("manifest names no digest package")
	}
	src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(m.Digest), digestFile))
	if err != nil {
		t.Fatal(err)
	}
	want := digestConstant(t, string(src))

	have, err := scan(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	b := newBuilder(m, false)
	h := sha256.New()
	for _, name := range sortedKeys(have) {
		if name == vendorName || name == m.Digest+"/"+digestFile || b.testOnly(name) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(h, "%s\x00%d\x00", name, len(data))
		h.Write(data)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		t.Fatalf("copyDigest is %s, files hash to %s", want, got)
	}
}

// TestDigestCoversOnlyProductionFiles checks the digest ignores the material
// that only the test copy carries and follows every production file.
func TestDigestCoversOnlyProductionFiles(t *testing.T) {
	digestOf := func(files map[string][]byte) string {
		m := &Manifest{Digest: "a", Tests: TestsManifest{
			Packages: []string{"c"},
			Data:     []string{"b/testdata/"},
		}}
		b := newBuilder(m, true)
		b.tree = files
		if err := b.addDigest(); err != nil {
			t.Fatal(err)
		}
		return digestConstant(t, string(b.tree["a/"+digestFile]))
	}
	clone := func(files map[string][]byte) map[string][]byte {
		out := make(map[string][]byte, len(files))
		for name, data := range files {
			out[name] = data
		}
		return out
	}
	base := map[string][]byte{
		"LICENSE":                []byte("license"),
		"a/a.go":                 []byte("package a\n"),
		"a/other.go":             []byte("package a\n"),
		"a/a_test.go":            []byte("package a\n"),
		"b/testdata/fixture.txt": []byte("fixture"),
		"c/c.go":                 []byte("package c\n"),
	}
	want := digestOf(clone(base))
	if again := digestOf(clone(base)); again != want {
		t.Fatalf("digest is not deterministic: %s then %s", want, again)
	}

	testOnly := map[string]func(map[string][]byte){
		"test file changed":    func(f map[string][]byte) { f["a/a_test.go"] = []byte("package a\n// changed\n") },
		"test file added":      func(f map[string][]byte) { f["a/more_test.go"] = []byte("package a\n") },
		"test data changed":    func(f map[string][]byte) { f["b/testdata/fixture.txt"] = []byte("other") },
		"test package changed": func(f map[string][]byte) { f["c/c.go"] = []byte("package c\n// changed\n") },
	}
	for name, mutate := range testOnly {
		files := clone(base)
		mutate(files)
		if got := digestOf(files); got != want {
			t.Errorf("%s: digest changed", name)
		}
	}

	production := map[string]func(map[string][]byte){
		"package file changed": func(f map[string][]byte) { f["a/a.go"] = []byte("package a\n// changed\n") },
		"package file added":   func(f map[string][]byte) { f["a/extra.go"] = []byte("package a\n") },
		"package file removed": func(f map[string][]byte) { delete(f, "a/other.go") },
		"license changed":      func(f map[string][]byte) { f["LICENSE"] = []byte("other license") },
	}
	for name, mutate := range production {
		files := clone(base)
		mutate(files)
		if got := digestOf(files); got == want {
			t.Errorf("%s: digest did not change", name)
		}
	}
}

// TestDownloadThroughProxy serves the fake module from a file:// GOPROXY,
// so the go command path runs without network access, and checks that the
// zip hash matches the one the go command records.
func TestDownloadThroughProxy(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go command not found:", err)
	}
	f := newFixture(t)
	proxy := t.TempDir()
	v := filepath.Join(proxy, filepath.FromSlash(fakeModule), "@v")
	zipData, err := os.ReadFile(f.zip)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(v, "list"), []byte(fakeVersion+"\n"))
	writeFile(t, filepath.Join(v, fakeVersion+".info"), []byte(`{"Version":"`+fakeVersion+`","Time":"2026-01-01T00:00:00Z","Origin":{"VCS":"git","URL":"https://example.com/source","Hash":"`+fakeCommit+`"}}`))
	writeFile(t, filepath.Join(v, fakeVersion+".mod"), []byte("module "+fakeModule+"\n"))
	writeFile(t, filepath.Join(v, fakeVersion+".zip"), zipData)

	cache := t.TempDir()
	t.Setenv("GOPROXY", "file://"+filepath.ToSlash(proxyURLPath(proxy)))
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GONOSUMDB", "")
	t.Setenv("GOPRIVATE", "")
	t.Setenv("GOMODCACHE", cache)
	t.Setenv("GOFLAGS", "-modcacherw")
	t.Setenv("GOTOOLCHAIN", "local")

	if err := run([]string{"-dir", f.dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-dir", f.dir, "-check"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	recorded, err := os.ReadFile(filepath.Join(cache, "cache", "download", filepath.FromSlash(fakeModule), "@v", fakeVersion+".ziphash"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(recorded)); got != f.m.Sum {
		t.Fatalf("go command hashed the zip as %s, generator as %s", got, f.m.Sum)
	}

	// A proxy that records no commit for the version is rejected.
	writeFile(t, filepath.Join(v, fakeVersion+".info"), []byte(`{"Version":"`+fakeVersion+`"}`))
	t.Setenv("GOMODCACHE", t.TempDir())
	if err := run([]string{"-dir", f.dir, "-check"}, io.Discard); err == nil || !strings.Contains(err.Error(), "no recorded commit") {
		t.Fatalf("err = %v, want a missing commit error", err)
	}

	// A proxy that reports another commit for the version is rejected.
	writeFile(t, filepath.Join(v, fakeVersion+".info"), []byte(`{"Version":"`+fakeVersion+`","Origin":{"VCS":"git","Hash":"`+strings.Repeat("f", 40)+`"}}`))
	t.Setenv("GOMODCACHE", t.TempDir())
	if err := run([]string{"-dir", f.dir, "-check"}, io.Discard); err == nil || !strings.Contains(err.Error(), "comes from commit") {
		t.Fatalf("err = %v, want a commit mismatch", err)
	}
}

// proxyURLPath turns an absolute path into the path part of a file URL.
func proxyURLPath(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // Windows drive letter paths
	}
	return p
}

func TestManifestValidation(t *testing.T) {
	valid := func() Manifest {
		return Manifest{
			Module: fakeModule, Version: fakeVersion, Commit: fakeCommit,
			Sum: "h1:" + strings.Repeat("A", 43) + "=", ImportPath: fakeImport,
			Packages: []string{"a"}, Local: []string{manifestName, "patches/"},
		}
	}
	if m := valid(); m.validate() != nil {
		t.Fatal(m.validate())
	}
	cases := map[string]func(*Manifest){
		"short commit":     func(m *Manifest) { m.Commit = "0123456789ab" },
		"commit mismatch":  func(m *Manifest) { m.Commit = strings.Repeat("e", 40) },
		"bad sum":          func(m *Manifest) { m.Sum = "sha256:x" },
		"escaping package": func(m *Manifest) { m.Packages = []string{"../a"} },
		"no packages":      func(m *Manifest) { m.Packages = nil },
		"patch order":      func(m *Manifest) { m.Patches = []string{"0002-b.patch", "0001-a.patch"} },
		"patch name":       func(m *Manifest) { m.Patches = []string{"fix.patch"} },
		"manifest not local": func(m *Manifest) {
			m.Local = []string{"patches/"}
		},
		"package is local": func(m *Manifest) { m.Local = append(m.Local, "a/") },
		"digest package":   func(m *Manifest) { m.Digest = "c" },
		"data without slash": func(m *Manifest) {
			m.Tests.Data = []string{"a/testdata"}
		},
	}
	for name, mutate := range cases {
		m := valid()
		mutate(&m)
		if m.validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestApplyHunks(t *testing.T) {
	src := "one\ntwo\nthree\nfour\nfive"
	patch := "--- a/f.go\n+++ b/f.go\n" +
		// Stated two lines off: relocated.
		"@@ -3,2 +3,2 @@\n one\n-two\n+TWO\n" +
		"@@ -4,2 +4,2 @@\n four\n-five\n\\ No newline at end of file\n+FIVE\n"
	files, err := parsePatch([]byte(patch))
	if err != nil {
		t.Fatal(err)
	}
	out, err := applyHunks("f.go", []byte(src), files[0].hunks)
	if err != nil {
		t.Fatal(err)
	}
	if want := "one\nTWO\nthree\nfour\nFIVE\n"; string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}

	bad := []string{
		"--- a/f.go\n+++ b/g.go\n@@ -1 +1 @@\n-one\n+uno\n",              // rename
		"--- a/f.go\n+++ b/f.go\n@@ -1,2 +1,2 @@\n-one\n+uno\n",          // truncated
		"--- a/../f.go\n+++ b/../f.go\n@@ -1 +1 @@\n-one\n+uno\n",        // escaping path
		"diff --git a/f b/f\nold mode 100644\nnew mode 100755\n",         // mode change
		"--- f.go\n+++ f.go\n@@ -1 +1 @@\n-one\n+uno\n",                  // no prefixes
		"--- a/f.go\n+++ b/f.go\n@@ -1 +1 @@\n-one\n+uno\n+dos\n+tres\n", // too many lines
	}
	for _, p := range bad {
		if _, err := parsePatch([]byte(p)); err == nil {
			t.Errorf("accepted %q", p)
		}
	}
	files, err = parsePatch([]byte("--- a/f.go\n+++ b/f.go\n@@ -2 +2 @@\n-zwei\n+two\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := applyHunks("f.go", []byte(src), files[0].hunks); err == nil {
		t.Error("applied a hunk whose context does not match")
	}
	// Away from its stated line, a context that occurs twice is ambiguous.
	files, err = parsePatch([]byte("--- a/f.go\n+++ b/f.go\n@@ -1 +1 @@\n-x\n+y\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := applyHunks("f.go", []byte("a\nx\nb\nx\n"), files[0].hunks); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("err = %v, want an ambiguous match", err)
	}
}

func infoJSON(commit string) []byte {
	return []byte(`{"Version":"` + fakeVersion + `","Time":"2026-01-01T00:00:00Z","Origin":{"VCS":"git","URL":"https://example.com/source","Hash":"` + commit + `"}}`)
}

func TestLocalZipNeedsTheFullCommit(t *testing.T) {
	f := newFixture(t)
	info := filepath.Join(f.root, "source.info")
	cases := map[string][]byte{
		// Same 12-character prefix as the pinned commit, different commit.
		"other commit":  infoJSON(fakeCommit[:12] + strings.Repeat("f", 28)),
		"no origin":     []byte(`{"Version":"` + fakeVersion + `"}`),
		"other version": []byte(`{"Version":"v1.0.0","Origin":{"Hash":"` + fakeCommit + `"}}`),
	}
	for name, data := range cases {
		writeFile(t, info, data)
		if err := f.run(t); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := os.Remove(info); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t); err == nil || !strings.Contains(err.Error(), "source.info") {
		t.Fatalf("err = %v, want a missing .info error", err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, vendorName)); !os.IsNotExist(err) {
		t.Fatal("a rejected source was installed")
	}
}

// TestInterruptedInstallRecovers fails an install halfway, after stale files
// would have been dropped from the record, and checks that the tree fails
// -check and that the next install completes and removes them.
func TestInterruptedInstallRecovers(t *testing.T) {
	f := newFixture(t)
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("testdata", "patches", "0002-a-add-extra.patch"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(f.dir, "patches", "0002-a-add-extra.patch"), data)
	f.m.Patches = []string{"0002-a-add-extra.patch"}
	f.m.Packages = []string{"a"}
	f.m.Tests.Data = nil
	f.writeManifest(t)
	// A directory where the new file goes makes its write fail.
	blocker := filepath.Join(f.dir, "a", "extra.go", "x")
	writeFile(t, blocker, nil)
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t); err == nil {
		t.Fatal("install over a directory succeeded")
	}
	if err := f.run(t, "-check"); err == nil {
		t.Fatal("-check accepted an interrupted install")
	}
	if err := os.Remove(filepath.Join(f.dir, "a", "extra.go")); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t); err != nil {
		t.Fatalf("install after an interrupted one: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "b")); !os.IsNotExist(err) {
		t.Fatalf("stale package b was not removed: %v", err)
	}
	if err := f.run(t, "-check"); err != nil {
		t.Fatal(err)
	}
}

func TestInstallRemovesLeftoverTempFiles(t *testing.T) {
	f := newFixture(t)
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(f.dir, "b", tempPrefix+"123")
	writeFile(t, leftover, []byte("partial"))
	if err := f.run(t, "-check"); err == nil || !strings.Contains(err.Error(), "unexpected b/"+tempPrefix+"123") {
		t.Fatalf("err = %v, want the leftover reported", err)
	}
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Fatalf("leftover temporary file kept: %v", err)
	}
	if err := f.run(t, "-check"); err != nil {
		t.Fatal(err)
	}
}

func TestZipLimits(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i < 2; i++ {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: fakeModule + "@" + fakeVersion + "/f" + string(rune('a'+i)), Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		// Highly compressible: tiny archive, large declared contents.
		if _, err := w.Write(make([]byte, maxFileSize)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	// The declared sizes are checked before any file is decompressed.
	z.File[0].UncompressedSize64 = maxFileSize + 1
	if _, _, err := readZip(z); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("err = %v, want a size limit error before decompressing", err)
	}
	z.File[0].UncompressedSize64 = maxTotalSize
	if _, _, err := readZip(z); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("err = %v, want a total size limit error", err)
	}
}

type zipEntry struct {
	name string
	mode fs.FileMode
}

// makeZip builds the bytes of a module zip from the given entries.
func makeZip(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("x\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestZipRejectsHostileEntries(t *testing.T) {
	if _, _, err := readZip(&zip.Reader{File: make([]*zip.File, maxFiles+1)}); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Errorf("err = %v, want a file count error", err)
	}
	cases := map[string]struct {
		entries []zipEntry
		want    string
	}{
		"newline in a name": {entries: []zipEntry{{name: "a\nb"}}, want: "newline"},
		"duplicate name":    {entries: []zipEntry{{name: "a"}, {name: "a"}}, want: "duplicate"},
	}
	for name, c := range cases {
		data := makeZip(t, c.entries...)
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := readZip(z); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

func TestOpenModuleRejectsHostileEntries(t *testing.T) {
	prefix := fakeModule + "@" + fakeVersion + "/"
	open := func(t *testing.T, data []byte) (map[string][]byte, error) {
		t.Helper()
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		_, sum, err := readZip(z)
		if err != nil {
			t.Fatal(err)
		}
		m := &Manifest{Module: fakeModule, Version: fakeVersion, Commit: fakeCommit, Sum: sum}
		return openModule(m, data)
	}
	cases := map[string]struct {
		entries []zipEntry
		want    string
	}{
		"outside the module": {entries: []zipEntry{{name: "other/x.go"}}, want: "outside"},
		"escaping name":      {entries: []zipEntry{{name: prefix + "../x.go"}}, want: "invalid file name"},
		"not a regular file": {entries: []zipEntry{{name: prefix + "x.go", mode: fs.ModeDir | 0o755}}, want: "not a regular file"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := open(t, makeZip(t, c.entries...)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
	t.Run("regular file", func(t *testing.T) {
		files, err := open(t, makeZip(t, zipEntry{name: prefix + "x.go"}))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := files["x.go"]; !ok {
			t.Fatalf("files = %v, want x.go", files)
		}
	})
}

func TestVendorRecordsFileAndPatchHashes(t *testing.T) {
	f := newFixture(t, "0001-b-add-surname.patch")
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	vendor := f.read(t, vendorName)
	b := []byte(f.read(t, "b/b.go"))
	if want := fmt.Sprintf("| `%x` | `b/b.go` |", sha256.Sum256(b)); !strings.Contains(vendor, want) {
		t.Errorf("VENDOR.md lacks %q", want)
	}
	patch, err := os.ReadFile(filepath.Join(f.dir, "patches", "0001-b-add-surname.patch"))
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("`0001-b-add-surname.patch` · SHA-256 `%x`", sha256.Sum256(patch)); !strings.Contains(vendor, want) {
		t.Errorf("VENDOR.md lacks %q", want)
	}
}

func TestDeletePatchRemovesFile(t *testing.T) {
	f := newFixture(t, "0003-b-delete-b.patch")
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "b", "b.go")); !os.IsNotExist(err) {
		t.Fatalf("b/b.go was not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "b")); !os.IsNotExist(err) {
		t.Fatalf("empty package directory b was not removed: %v", err)
	}
	if err := f.run(t, "-check"); err != nil {
		t.Fatal(err)
	}
}

func TestPatchOutsideCopiedFilesFails(t *testing.T) {
	f := newFixture(t, "0004-tools-outside.patch")
	before := snapshot(t, f.dir)
	err := f.run(t)
	if err == nil || !strings.Contains(err.Error(), "outside the copied files") {
		t.Fatalf("err = %v, want a refusal", err)
	}
	sameSnapshot(t, before, snapshot(t, f.dir))
}

func TestSanitizeRewritesRootImport(t *testing.T) {
	f := newFixture(t)
	f.m.Packages = append(f.m.Packages, "d")
	f.writeManifest(t)
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	got := f.read(t, "d/d.go")
	for _, s := range []string{`"` + fakeImport + `"`, `"` + fakeImport + `/a"`} {
		if !strings.Contains(got, s) {
			t.Errorf("d/d.go lacks %q:\n%s", s, got)
		}
	}
	if strings.Contains(got, fakeModule) {
		t.Errorf("d/d.go still names the source module:\n%s", got)
	}
}

func TestLoadManifestRejectsBadJSON(t *testing.T) {
	dir := t.TempDir()
	base := `{"module":"` + fakeModule + `","version":"` + fakeVersion + `","commit":"` + fakeCommit +
		`","sum":"h1:` + strings.Repeat("A", 43) + `=","import_path":"` + fakeImport +
		`","packages":["a"],"local":["` + manifestName + `","patches/"]}`
	cases := map[string]string{
		"unknown field":     strings.Replace(base, `"packages":["a"]`, `"packages":["a"],"unknown":true`, 1),
		"trailing data":     base + ` {}`,
		"duplicate package": strings.Replace(base, `"packages":["a"]`, `"packages":["a","a"]`, 1),
	}
	for name, data := range cases {
		writeFile(t, filepath.Join(dir, manifestName), []byte(data))
		if _, err := loadManifest(dir); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestFlagsAreValidated(t *testing.T) {
	f := newFixture(t)
	out := filepath.Join(t.TempDir(), "suite")
	if err := f.run(t, "-check", "-tests", out); err == nil || !strings.Contains(err.Error(), "exclusive") {
		t.Fatalf("err = %v, want -check and -tests to be exclusive", err)
	}
	if err := f.run(t, "extra"); err == nil || !strings.Contains(err.Error(), "unexpected arguments") {
		t.Fatalf("err = %v, want positional arguments rejected", err)
	}
}

// TestAdaptAttribution checks the wording rules that keep the copied files in
// line with the repository's comment conventions.
func TestAdaptAttribution(t *testing.T) {
	const revision = "5a31dd02f0b32de12336f72db9297bfe94cf0da1"
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "file reference",
			in:   "// This file contains a Go implementation of the reference implementation of the\n",
			want: "// This file follows the reference implementation of the\n",
		},
		{
			name: "implementation reference",
			in:   "// This implementation is a Go version based on the reference implementation found at:\n",
			want: "// This implementation follows the reference implementation at:\n",
		},
		{
			name: "package reference",
			in:   "// This package is a direct translation of the C/C++ library.\n",
			want: "// This Go package follows the C/C++ library.\n",
		},
		{
			name: "harfbuzz revision",
			in:   "// based on HarfBuzz commit " + revision + " (v12.3.0)\n",
			want: "// Based on HarfBuzz commit " + revision + " (v12.3.0)\n",
		},
		{
			name: "substitute post",
			in:   "// This function is a copy of hb_ot_substitute_post\n",
			want: "// Implements hb_ot_substitute_post.\n",
		},
		{
			name: "unrelated based on",
			in:   "// based on the earlier draft\n",
			want: "// based on the earlier draft\n",
		},
		{
			name: "another project revision",
			in:   "// based on FreeType commit 0123456789abcdef0123456789abcdef01234567\n",
			want: "// based on FreeType commit 0123456789abcdef0123456789abcdef01234567\n",
		},
		{
			name: "unrelated text",
			in:   "// Copyright 2026 The fake authors.\n\npackage a\n",
			want: "// Copyright 2026 The fake authors.\n\npackage a\n",
		},
		{
			name: "empty",
			in:   "",
			want: "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := string(adaptAttribution([]byte(c.in)))
			if got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
			if again := string(adaptAttribution([]byte(got))); again != got {
				t.Fatalf("not idempotent: %q then %q", got, again)
			}
		})
	}
}

// TestBuildAdaptsAttribution checks that the rewrite runs on the copied tree,
// not only on patch files.
func TestBuildAdaptsAttribution(t *testing.T) {
	f := newFixture(t)
	f.m.Packages = append(f.m.Packages, "e")
	f.writeManifest(t)
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	got := f.read(t, "e/e.go")
	for _, want := range []string{
		"// This file follows the reference implementation of the",
		"// This implementation follows the reference implementation at:",
		"// This Go package follows the C/C++ library.",
		"// Based on HarfBuzz commit 5a31dd02f0b32de12336f72db9297bfe94cf0da1",
		"// Implements hb_ot_substitute_post.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("e/e.go lacks %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{
		"contains a Go implementation",
		"reference implementation found at:",
		"is a direct translation",
		"based on HarfBuzz",
		"is a copy of hb_ot_substitute_post",
	} {
		if strings.Contains(got, unwanted) {
			t.Errorf("e/e.go still contains %q:\n%s", unwanted, got)
		}
	}
}

// vendorFiles maps each file listed in a provenance record to its recorded hash.
func vendorFiles(record []byte) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(string(record), "\n") {
		fields := strings.Split(l, "`")
		if len(fields) == 5 && strings.HasPrefix(l, "| `") && len(fields[1]) == 64 {
			out[fields[3]] = fields[1]
		}
	}
	return out
}

func slashDir(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[:i]
	}
	return "."
}

// TestInstalledCopyMatchesProvenance checks the checked-in copy against the
// revision and hashes its provenance record lists, so manual edits and stale
// generations are caught without downloading the source module.
func TestInstalledCopyMatchesProvenance(t *testing.T) {
	root, err := findRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "internal", "gotext")
	m, err := loadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	patches, err := loadPatches(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	record, err := os.ReadFile(filepath.Join(dir, vendorName))
	if err != nil {
		t.Fatal(err)
	}
	text := string(record)
	for _, want := range []string{
		"Module: `" + m.Module + "@" + m.Version + "`",
		"Commit: `" + m.Commit + "`",
		"Module hash: `" + m.Sum + "`",
		"Import path: `" + m.ImportPath + "`",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s lacks %q", vendorName, want)
		}
	}
	for _, p := range patches {
		if !strings.Contains(text, "`"+p.name+"` · SHA-256 `") {
			t.Errorf("%s does not list patch %s", vendorName, p.name)
		}
	}

	listed := vendorFiles(record)
	have, err := scan(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range listed {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Errorf("listed file: %v", err)
			continue
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != want {
			t.Errorf("%s has hash %s, %s records %s", name, got, vendorName, want)
		}
	}
	for name := range have {
		if name == vendorName {
			continue
		}
		if _, ok := listed[name]; !ok {
			t.Errorf("installed file %s is not listed in %s", name, vendorName)
		}
	}

	dirs := map[string]bool{}
	for name := range listed {
		dirs[slashDir(name)] = true
	}
	for _, pkg := range m.Packages {
		if !dirs[pkg] {
			t.Errorf("copy has no files for package %s", pkg)
		}
	}
	for _, lic := range m.Licenses {
		if _, ok := listed[lic]; !ok {
			t.Errorf("copy lacks license %s", lic)
		}
	}

	for name := range listed {
		if filepath.Ext(name) != ".go" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), `"`+m.Module+`/`) || strings.Contains(string(data), `"`+m.Module+`"`) {
			t.Errorf("%s still imports %s", name, m.Module)
		}
		for _, line := range splitLines(data) {
			if strings.HasPrefix(line, "//go:generate") {
				t.Errorf("%s keeps an active go:generate directive", name)
			}
		}
	}
}

// TestMainModuleDoesNotRequireSourceModule checks that the source module is no
// longer a requirement now that the copy is built in.
func TestMainModuleDoesNotRequireSourceModule(t *testing.T) {
	root, err := findRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadManifest(filepath.Join(root, "internal", "gotext"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if fields := strings.Fields(line); len(fields) > 0 && fields[0] == m.Module {
				t.Errorf("%s still lists %s", name, m.Module)
			}
		}
	}
}

// TestMainModuleUsesTheInternalCopy checks that no Go file of the main module
// imports the source module, and that the main module does import the copy, so
// a missed import swap is caught instead of silently pulling the source back in.
func TestMainModuleUsesTheInternalCopy(t *testing.T) {
	root, err := findRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadManifest(filepath.Join(root, "internal", "gotext"))
	if err != nil {
		t.Fatal(err)
	}
	used := false
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			switch filepath.Base(rel) {
			case ".git", ".plan":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), rel, data, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		copied := strings.HasPrefix(rel, "internal/gotext/")
		for _, imp := range f.Imports {
			src, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if src == m.Module || strings.HasPrefix(src, m.Module+"/") {
				return fmt.Errorf("%s imports %s", rel, src)
			}
			if !copied && (src == m.ImportPath || strings.HasPrefix(src, m.ImportPath+"/")) {
				used = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !used {
		t.Errorf("no file of the main module imports %s", m.ImportPath)
	}
}

// TestInstalledCopyHasNoTestOnlyFiles checks the production copy carries no
// test files, test-only packages or fixtures, which would pull the source
// module's test-only requirements back into go.mod.
func TestInstalledCopyHasNoTestOnlyFiles(t *testing.T) {
	root, err := findRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "internal", "gotext")
	m, err := loadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	have, err := scan(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	// inTestData lives on the builder; a production builder answers with the
	// same manifest the copy was generated from.
	b := newBuilder(m, false)
	for name := range have {
		if isTestFile(name) {
			t.Errorf("copy has test file %s", name)
		}
		if b.inTestData(name) {
			t.Errorf("copy has test data %s", name)
		}
		for _, pkg := range m.Tests.Packages {
			if name == pkg || strings.HasPrefix(name, pkg+"/") {
				t.Errorf("copy has test-only package file %s", name)
			}
		}
	}
}

// TestSubstitutionTableUsesInternalCopy checks that the local generator's
// output imports the internal copy instead of the source module.
func TestSubstitutionTableUsesInternalCopy(t *testing.T) {
	root, err := findRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadManifest(filepath.Join(root, "internal", "gotext"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "internal", "text", "fonts", "substitutions_table_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if want := `"` + m.ImportPath + `/language"`; !strings.Contains(text, want) {
		t.Errorf("table does not import %s", want)
	}
	if want := "from internal/gotext/fontscan/substitutions_table.go"; !strings.Contains(text, want) {
		t.Errorf("table header does not record its source")
	}
	if strings.Contains(text, m.Module) {
		t.Errorf("table still names %s", m.Module)
	}
}
