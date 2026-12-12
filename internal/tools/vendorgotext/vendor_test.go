package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestVendorDescribesWhatTheGeneratorChanges checks the provenance record says
// which rewrites the copy carries, since its files no longer look like the
// source module's files.
func TestVendorDescribesWhatTheGeneratorChanges(t *testing.T) {
	m := &Manifest{Licenses: []string{"LICENSE"}}
	record := string(renderVendor(m, nil, map[string][]byte{"LICENSE": []byte("license")}))
	for _, want := range []string{
		"The generator rewrites imports, disables source generation directives,",
		"and adapts attribution comments while preserving the source references.",
	} {
		if !strings.Contains(record, want) {
			t.Errorf("provenance record lacks %q:\n%s", want, record)
		}
	}
}

// TestInstalledCopyIsSelfContained checks that a copied file imports only the
// copy's own packages and not another package of the main module, so the copy
// stays a standalone module that can be regenerated and reasoned about alone.
func TestInstalledCopyIsSelfContained(t *testing.T) {
	root, err := findRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "internal", "gotext")
	m, err := loadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	gomod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	mainModule := modulePath(gomod)
	if mainModule == "" {
		t.Fatal("go.mod declares no module")
	}
	have, err := scan(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	for name := range have {
		if filepath.Ext(name) != ".go" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, data, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if p == mainModule || strings.HasPrefix(p, mainModule+"/") {
				if p != m.ImportPath && !strings.HasPrefix(p, m.ImportPath+"/") {
					t.Errorf("%s imports %s from outside the copy", name, p)
				}
			}
		}
	}
}
