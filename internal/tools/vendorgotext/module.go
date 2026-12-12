package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"sort"
	"strings"
)

// Limits on the source module. The pinned module is a few MiB; anything far
// larger means the wrong input.
const (
	maxZipSize   = 64 << 20
	maxFileSize  = 32 << 20
	maxTotalSize = 256 << 20
	maxFiles     = 20000
)

// download fetches the pinned module zip through the go command, which
// honours GOPROXY, GOFLAGS and the module cache, and returns its bytes. The
// command runs in an empty directory so that no go.mod is consulted or edited.
func download(m *Manifest) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "vendorgotext-download-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	cmd := exec.Command("go", "mod", "download", "-json", m.Module+"@"+m.Version)
	cmd.Dir = tmp
	cmd.Env = append(os.Environ(), "GOWORK=off", "GO111MODULE=on")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()
	var info struct {
		Version string
		Zip     string
		Error   string
		Origin  *origin
	}
	if err := json.Unmarshal(out, &info); err != nil {
		if runErr != nil {
			return nil, fmt.Errorf("go mod download: %v: %s", runErr, strings.TrimSpace(stderr.String()))
		}
		return nil, fmt.Errorf("go mod download: %w", err)
	}
	if info.Error != "" || runErr != nil {
		return nil, fmt.Errorf("go mod download %s@%s: %s %v", m.Module, m.Version, info.Error, runErr)
	}
	if info.Version != m.Version {
		return nil, fmt.Errorf("go mod download resolved %s, want %s", info.Version, m.Version)
	}
	if err := checkOrigin(m, info.Origin); err != nil {
		return nil, err
	}
	return readLimited(info.Zip, maxZipSize)
}

// origin is the source revision the go command records for a module version.
type origin struct{ VCS, URL, Hash string }

// checkOrigin requires the recorded revision to be the manifest's full
// commit: the version alone names only a 12-character prefix of it.
func checkOrigin(m *Manifest, o *origin) error {
	if o == nil || o.Hash == "" {
		return fmt.Errorf("%s@%s has no recorded commit; cannot confirm it is %s", m.Module, m.Version, m.Commit)
	}
	if o.Hash != m.Commit {
		return fmt.Errorf("%s@%s comes from commit %s, want %s", m.Module, m.Version, o.Hash, m.Commit)
	}
	return nil
}

// readLocal reads a module zip and the .info file next to it, as the module
// cache stores them (<version>.zip and <version>.info), and checks both.
func readLocal(m *Manifest, zipPath string) ([]byte, error) {
	infoPath := strings.TrimSuffix(zipPath, ".zip") + ".info"
	data, err := readLimited(infoPath, 1<<20)
	if err != nil {
		return nil, fmt.Errorf("the commit of %s is read from %s: %w", zipPath, infoPath, err)
	}
	var info struct {
		Version string
		Origin  *origin
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, fmt.Errorf("%s: %w", infoPath, err)
	}
	if info.Version != m.Version {
		return nil, fmt.Errorf("%s describes %s, want %s", infoPath, info.Version, m.Version)
	}
	if err := checkOrigin(m, info.Origin); err != nil {
		return nil, err
	}
	return readLimited(zipPath, maxZipSize)
}

func readLimited(name string, limit int64) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", name, limit)
	}
	return data, nil
}

// readZip reads every file of a module zip once, within the size and count
// limits (checked against the declared sizes before anything is
// decompressed, and again while reading), and returns the contents by zip
// name together with the go.sum "h1:" hash, computed as the go command does:
// SHA-256 of the sorted "<sha256>  <name>\n" lines of its files.
func readZip(z *zip.Reader) (map[string][]byte, string, error) {
	if len(z.File) > maxFiles {
		return nil, "", fmt.Errorf("more than %d files", maxFiles)
	}
	var declared uint64
	for _, f := range z.File {
		declared += f.UncompressedSize64
		if f.UncompressedSize64 > maxFileSize || declared > maxTotalSize {
			return nil, "", errors.New("contents exceed the size limit")
		}
	}
	contents := map[string][]byte{}
	var total int64
	h := sha256.New()
	for _, f := range slicesSortedByName(z.File) {
		if strings.Contains(f.Name, "\n") {
			return nil, "", fmt.Errorf("file name %q contains a newline", f.Name)
		}
		if _, dup := contents[f.Name]; dup {
			return nil, "", fmt.Errorf("duplicate file %q", f.Name)
		}
		data, err := readZipFile(f)
		if err != nil {
			return nil, "", err
		}
		total += int64(len(data))
		if total > maxTotalSize {
			return nil, "", errors.New("contents exceed the size limit")
		}
		contents[f.Name] = data
		fmt.Fprintf(h, "%x  %s\n", sha256.Sum256(data), f.Name)
	}
	return contents, "h1:" + base64.StdEncoding.EncodeToString(h.Sum(nil)), nil
}

func slicesSortedByName(files []*zip.File) []*zip.File {
	out := append([]*zip.File(nil), files...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func readZipFile(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxFileSize {
		return nil, fmt.Errorf("%s is larger than %d bytes", f.Name, maxFileSize)
	}
	r, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Name, err)
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Name, err)
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("%s is larger than %d bytes", f.Name, maxFileSize)
	}
	return data, nil
}

// openModule verifies the zip against the manifest's hash and returns its
// files keyed by their slash path relative to the module root.
func openModule(m *Manifest, data []byte) (map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("module zip: %w", err)
	}
	contents, sum, err := readZip(z)
	if err != nil {
		return nil, fmt.Errorf("module zip: %w", err)
	}
	if sum != m.Sum {
		return nil, fmt.Errorf("module zip of %s@%s has hash %s, manifest pins %s", m.Module, m.Version, sum, m.Sum)
	}
	prefix := m.Module + "@" + m.Version + "/"
	files := map[string][]byte{}
	for _, f := range z.File {
		name, ok := strings.CutPrefix(f.Name, prefix)
		if !ok {
			return nil, fmt.Errorf("module zip: %s is outside %s", f.Name, prefix)
		}
		if strings.HasSuffix(name, "/") {
			continue
		}
		if !validRel(name) || path.Clean(name) != name {
			return nil, fmt.Errorf("module zip: invalid file name %q", f.Name)
		}
		if !f.Mode().IsRegular() {
			return nil, fmt.Errorf("module zip: %s is not a regular file", f.Name)
		}
		files[name] = contents[f.Name]
	}
	return files, nil
}
