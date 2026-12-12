package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// manifestName is the manifest's file name inside the copy's directory.
const manifestName = "manifest.json"

// Manifest pins the source module and lists what the copy contains.
type Manifest struct {
	// Module and Version name the source module as the Go module proxy
	// serves it; Sum is its go.sum hash ("h1:..."), checked against the
	// downloaded zip; Commit is the full Git commit the version resolves to.
	Module  string `json:"module"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Sum     string `json:"sum"`

	// ImportPath replaces Module in the import paths of the copied files.
	ImportPath string `json:"import_path"`

	// Packages are the directories, relative to the module root, whose
	// non-test Go files are copied. Subdirectories are not implied.
	Packages []string `json:"packages"`

	// Licenses are the license files copied verbatim.
	Licenses []string `json:"licenses"`

	// Digest, when set, names one of Packages that receives a generated
	// copy_digest.go declaring copyDigest, the SHA-256 of the copy's
	// non-test files after patching. Code in the copy can use it to tell
	// data it wrote from data written by any other version of the copy.
	Digest string `json:"digest,omitempty"`

	// Patches are the file names under patches/, applied in this order.
	Patches []string `json:"patches"`

	// Local are the maintained paths inside the copy's directory that the
	// generator neither writes nor removes. A trailing slash names a
	// directory.
	Local []string `json:"local"`

	// Tests describes the throwaway copy that runs the source's test suite.
	Tests TestsManifest `json:"tests"`
}

// TestsManifest describes the additional material of the test copy.
type TestsManifest struct {
	// Packages are directories needed only by the tests.
	Packages []string `json:"packages"`
	// Data are directories (with a trailing slash) of test fixtures,
	// copied recursively.
	Data []string `json:"data"`
	// Require are the modules the tests need besides those of the main
	// module, with their go.sum hashes.
	Require []Requirement `json:"require"`
	// Sums are further go.sum lines the test module's graph needs.
	Sums []string `json:"sums"`
}

// Requirement is a module required by the test copy.
type Requirement struct {
	Path     string `json:"path"`
	Version  string `json:"version"`
	Sum      string `json:"sum"`
	GoModSum string `json:"go_mod_sum"`
}

var (
	commitRE    = regexp.MustCompile(`^[0-9a-f]{40}$`)
	sumRE       = regexp.MustCompile(`^h1:[A-Za-z0-9+/]{43}=$`)
	pseudoRE    = regexp.MustCompile(`-(?:0\.)?\d{14}-([0-9a-f]{12})$`)
	patchNameRE = regexp.MustCompile(`^\d{4}-[a-z0-9][a-z0-9._-]*\.patch$`)
	sumLineRE   = regexp.MustCompile(`^\S+ v\S+ h1:[A-Za-z0-9+/]{43}=$`)
)

func loadManifest(dir string) (*Manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", manifestName, err)
	}
	if dec.More() {
		return nil, fmt.Errorf("%s: trailing data", manifestName)
	}
	if err := m.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", manifestName, err)
	}
	return &m, nil
}

func (m *Manifest) validate() error {
	if m.Module == "" || m.ImportPath == "" || m.Version == "" {
		return fmt.Errorf("module, version and import_path are required")
	}
	if !commitRE.MatchString(m.Commit) {
		return fmt.Errorf("commit must be a full lowercase Git commit ID, got %q", m.Commit)
	}
	if sub := pseudoRE.FindStringSubmatch(m.Version); sub != nil && !strings.HasPrefix(m.Commit, sub[1]) {
		return fmt.Errorf("version %s does not name commit %s", m.Version, m.Commit)
	}
	if !sumRE.MatchString(m.Sum) {
		return fmt.Errorf("sum must be a go.sum h1 hash, got %q", m.Sum)
	}
	if len(m.Packages) == 0 {
		return fmt.Errorf("packages is empty")
	}
	all := append(slices.Clone(m.Packages), m.Tests.Packages...)
	if err := checkPaths("package", all, false); err != nil {
		return err
	}
	if err := checkPaths("license", m.Licenses, false); err != nil {
		return err
	}
	if err := checkPaths("test data directory", m.Tests.Data, true); err != nil {
		return err
	}
	if err := checkPaths("local path", m.Local, false); err != nil {
		return err
	}
	if !m.isLocal(manifestName) {
		return fmt.Errorf("local paths must include %s", manifestName)
	}
	if !m.isLocal("patches/x") {
		return fmt.Errorf("local paths must include patches/")
	}
	for _, p := range append(slices.Clone(all), m.Licenses...) {
		if m.isLocal(p) || m.isLocal(p+"/x") {
			return fmt.Errorf("%s is both generated and local", p)
		}
	}
	if m.Digest != "" && !slices.Contains(m.Packages, m.Digest) {
		return fmt.Errorf("digest package %q is not listed in packages", m.Digest)
	}
	for i, name := range m.Patches {
		if !patchNameRE.MatchString(name) {
			return fmt.Errorf("patch %q is not named NNNN-description.patch", name)
		}
		if i > 0 && name <= m.Patches[i-1] {
			return fmt.Errorf("patches must be listed in ascending order: %s after %s", name, m.Patches[i-1])
		}
	}
	for _, r := range m.Tests.Require {
		if r.Path == "" || r.Version == "" || !sumRE.MatchString(r.Sum) || !sumRE.MatchString(r.GoModSum) {
			return fmt.Errorf("test requirement %q needs path, version, sum and go_mod_sum", r.Path)
		}
	}
	for _, line := range m.Tests.Sums {
		if !sumLineRE.MatchString(line) {
			return fmt.Errorf("malformed go.sum line %q", line)
		}
	}
	return nil
}

// checkPaths rejects absolute, unclean, escaping or duplicate slash paths.
// Directories are given with a trailing slash when dirs is set.
func checkPaths(kind string, paths []string, dirs bool) error {
	seen := map[string]bool{}
	for _, p := range paths {
		q := p
		if dirs {
			if !strings.HasSuffix(p, "/") {
				return fmt.Errorf("%s %q must end with a slash", kind, p)
			}
			q = strings.TrimSuffix(p, "/")
		} else {
			q = strings.TrimSuffix(p, "/")
		}
		if !validRel(q) {
			return fmt.Errorf("invalid %s %q", kind, p)
		}
		if seen[q] {
			return fmt.Errorf("duplicate %s %q", kind, p)
		}
		seen[q] = true
	}
	return nil
}

// validRel reports whether p is a clean, relative, slash-separated path that
// stays inside its root.
func validRel(p string) bool {
	return p != "" && p != "." && path.Clean(p) == p && !path.IsAbs(p) &&
		p != ".." && !strings.HasPrefix(p, "../") && !strings.ContainsAny(p, `\:`)
}

// isLocal reports whether the slash path p (relative to the copy's
// directory) is maintained by hand.
func (m *Manifest) isLocal(p string) bool {
	for _, l := range m.Local {
		if dir, ok := strings.CutSuffix(l, "/"); ok {
			if p == dir || strings.HasPrefix(p, l) {
				return true
			}
		} else if p == l {
			return true
		}
	}
	return false
}
