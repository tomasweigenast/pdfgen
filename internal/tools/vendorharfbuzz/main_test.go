package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeTree writes a small installed tree for the given file list, with a
// manifest and source stamp that verify() accepts, and returns its directory.
func fakeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	names := make([]string, 0, len(files))
	for name, body := range files {
		names = append(names, name)
		path := filepath.Join(dir, "hb", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := fileList
	slices.Sort(names)
	fileList = strings.Join(names, "\n")
	t.Cleanup(func() { fileList = old })

	m, err := scan(filepath.Join(dir, "hb"))
	if err != nil {
		t.Fatal(err)
	}
	record, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	record = append(record, '\n')
	write(t, filepath.Join(dir, "manifest.json"), record)
	write(t, filepath.Join(dir, "source_stamp.h"), stamp(record))
	return dir
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestVerify(t *testing.T) {
	files := map[string]string{
		"src/hb.hh":      "header\n",
		"src/hb.cc":      "source\n",
		"COPYING":        "license\n",
		"src/OT/deep.hh": "deep\n",
	}
	readManifest := func(t *testing.T, dir string) manifest {
		t.Helper()
		var m manifest
		data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	writeManifest := func(t *testing.T, dir string, m manifest) {
		t.Helper()
		record, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		record = append(record, '\n')
		write(t, filepath.Join(dir, "manifest.json"), record)
		write(t, filepath.Join(dir, "source_stamp.h"), stamp(record))
	}

	cases := []struct {
		name    string
		mutate  func(t *testing.T, dir string)
		wantErr string // empty: the check passes
	}{
		{name: "clean tree", mutate: func(*testing.T, string) {}},
		{
			name: "changed file",
			mutate: func(t *testing.T, dir string) {
				write(t, filepath.Join(dir, "hb", "src", "hb.cc"), []byte("tampered\n"))
			},
			wantErr: "installed HarfBuzz differs from its manifest",
		},
		{
			name: "missing file",
			mutate: func(t *testing.T, dir string) {
				if err := os.Remove(filepath.Join(dir, "hb", "src", "hb.hh")); err != nil {
					t.Fatal(err)
				}
			},
			wantErr: "installed HarfBuzz differs from its manifest",
		},
		{
			name: "extra file",
			mutate: func(t *testing.T, dir string) {
				write(t, filepath.Join(dir, "hb", "src", "extra.cc"), []byte("extra\n"))
			},
			wantErr: "installed HarfBuzz differs from its manifest",
		},
		{
			name: "extra nested file",
			mutate: func(t *testing.T, dir string) {
				write(t, filepath.Join(dir, "hb", "src", "OT", "extra.hh"), []byte("extra\n"))
			},
			wantErr: "installed HarfBuzz differs from its manifest",
		},
		{
			name: "manifest lacks a listed file",
			mutate: func(t *testing.T, dir string) {
				m := readManifest(t, dir)
				delete(m.Files, "COPYING")
				writeManifest(t, dir, m)
			},
			wantErr: "manifest missing COPYING",
		},
		{
			name: "manifest has a file outside the list",
			mutate: func(t *testing.T, dir string) {
				m := readManifest(t, dir)
				m.Files["src/unlisted.cc"] = strings.Repeat("0", 64)
				writeManifest(t, dir, m)
			},
			wantErr: "manifest contains unexpected files",
		},
		{
			name: "file list gains an entry",
			mutate: func(t *testing.T, dir string) {
				fileList += "\nsrc/new.cc"
			},
			wantErr: "manifest missing src/new.cc",
		},
		{
			name: "file list loses an entry",
			mutate: func(t *testing.T, dir string) {
				fileList = strings.Replace(fileList, "COPYING", "", 1)
			},
			wantErr: "manifest contains unexpected files",
		},
		{
			name: "stale source stamp",
			mutate: func(t *testing.T, dir string) {
				write(t, filepath.Join(dir, "source_stamp.h"), []byte("// stale\n"))
			},
			wantErr: "source_stamp.h differs from the manifest",
		},
		{
			name: "missing manifest",
			mutate: func(t *testing.T, dir string) {
				if err := os.Remove(filepath.Join(dir, "manifest.json")); err != nil {
					t.Fatal(err)
				}
			},
			wantErr: "manifest.json",
		},
		{
			name: "malformed manifest",
			mutate: func(t *testing.T, dir string) {
				write(t, filepath.Join(dir, "manifest.json"), []byte("{"))
			},
			wantErr: "unexpected end of JSON input",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := fakeTree(t, files)
			c.mutate(t, dir)
			err := verify(dir)
			switch {
			case c.wantErr == "" && err != nil:
				t.Fatalf("verify failed: %v", err)
			case c.wantErr != "" && err == nil:
				t.Fatalf("verify passed; want error containing %q", c.wantErr)
			case c.wantErr != "" && !strings.Contains(err.Error(), c.wantErr):
				t.Fatalf("verify error = %q; want it to contain %q", err, c.wantErr)
			}
		})
	}
}

// The shipped file list must match the installed tree and its manifest.
func TestInstalledTreeVerifies(t *testing.T) {
	if err := verify(filepath.Join("..", "..", "harfbuzz")); err != nil {
		t.Fatal(err)
	}
}

func TestFileListHasNoDuplicates(t *testing.T) {
	seen := map[string]bool{}
	for _, name := range strings.Fields(fileList) {
		if seen[name] {
			t.Errorf("%s is listed twice", name)
		}
		seen[name] = true
	}
	if len(seen) == 0 {
		t.Fatal("the file list is empty")
	}
}
