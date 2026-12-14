// Command vendorharfbuzz generates the pinned HarfBuzz source tree. The file
// list is the amalgamation's compiler dependency list, plus license files.
// Generation requires a tar implementation with XZ support.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

const (
	version     = "15.2.0"
	archiveHash = "e2ec49090744383cdbe7df808c1cedaafba06a97be8dc4211fe546ba585f12cb"
	archiveName = "harfbuzz-" + version
	releaseURL  = "https://github.com/harfbuzz/harfbuzz/releases/download/" + version + "/" + archiveName + ".tar.xz"
)

//go:embed files.txt
var fileList string

type manifest struct {
	Version       string            `json:"version"`
	ArchiveSHA256 string            `json:"archive_sha256"`
	Files         map[string]string `json:"files"`
}

func main() {
	dir := flag.String("dir", ".", "HarfBuzz package directory")
	archive := flag.String("archive", "", "read the pinned release archive from disk")
	check := flag.Bool("check", false, "verify the installed files offline")
	flag.Parse()
	var err error
	switch {
	case flag.NArg() != 0 || (*check && *archive != ""):
		err = errors.New("unexpected arguments")
	case *check:
		err = verify(*dir)
	default:
		err = generate(*dir, *archive)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "vendorharfbuzz:", err)
		os.Exit(1)
	}
}

func generate(dir, archive string) (err error) {
	scratch, err := os.MkdirTemp("", "vendorharfbuzz-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(scratch)) }()

	// Verify the exact archive that the extractor will read.
	var src io.ReadCloser
	if archive == "" {
		client := http.Client{Timeout: 2 * time.Minute}
		response, err := client.Get(releaseURL)
		if err != nil {
			return err
		}
		if response.StatusCode != http.StatusOK {
			return errors.Join(fmt.Errorf("download: %s", response.Status), response.Body.Close())
		}
		src = response.Body
	} else {
		src, err = os.Open(archive)
		if err != nil {
			return err
		}
	}
	defer func() { err = errors.Join(err, src.Close()) }()
	tarball := filepath.Join(scratch, archiveName+".tar.xz")
	out, err := os.Create(tarball)
	if err != nil {
		return err
	}
	sum := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, sum), io.LimitReader(src, 32<<20))
	if err := errors.Join(copyErr, out.Close()); err != nil {
		return err
	}
	if got := fmt.Sprintf("%x", sum.Sum(nil)); got != archiveHash || n == 32<<20 {
		return fmt.Errorf("archive SHA-256 = %s, want %s", got, archiveHash)
	}

	files := strings.Fields(fileList)
	args := []string{"-xf", tarball}
	for _, name := range files {
		args = append(args, archiveName+"/"+name)
	}
	cmd := exec.Command("tar", args...)
	cmd.Dir = scratch
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("extract release: %w\n%s", err, output)
	}

	build, err := os.MkdirTemp(dir, ".vendorharfbuzz-*")
	if err != nil {
		return err
	}
	discardBuild := true
	defer func() {
		if discardBuild {
			err = errors.Join(err, os.RemoveAll(build))
		}
	}()
	tree := filepath.Join(build, "hb")
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(scratch, archiveName, name))
		if err != nil {
			return err
		}
		data = adaptComments(name, data)
		if name == "src/harfbuzz-subset.cc" {
			data, err = trimAmalgamation(data)
			if err != nil {
				return err
			}
		}
		dst := filepath.Join(tree, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}

	m, err := scan(tree)
	if err != nil {
		return err
	}
	record, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	record = append(record, '\n')
	if err := os.WriteFile(filepath.Join(build, "manifest.json"), record, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(build, "source_stamp.h"), stamp(record), 0o644); err != nil {
		return err
	}

	installed := filepath.Join(dir, "hb")
	backup := filepath.Join(build, "old")
	if err := os.Rename(installed, backup); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(tree, installed); err != nil {
		if _, statErr := os.Stat(backup); statErr == nil {
			if restoreErr := os.Rename(backup, installed); restoreErr != nil {
				discardBuild = false
				return errors.Join(err, fmt.Errorf("restore %s: %w", backup, restoreErr))
			}
		}
		return err
	}
	for _, name := range []string{"manifest.json", "source_stamp.h"} {
		if err := os.Rename(filepath.Join(build, name), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return verify(dir)
}

// adaptComments follows the repository's wording convention while preserving
// the original source attribution and license notices.
func adaptComments(name string, data []byte) []byte {
	switch name {
	case "src/hb-subset-cff2.cc":
		return rewriteComment(data, "fontTools' instantiateCFF2", " * Based on ")
	case "src/hb-subset-instancer-iup.cc", "src/hb-subset-instancer-solver.cc":
		return rewriteComment(data, "the following:", "/* Based on ")
	case "src/hb-ot-var-common.hh":
		return rewriteComment(data, "fonttools algorithm.", "\t  // Based on the ")
	case "src/hb-ot-shape.h":
		return rewriteComment(data, "to shape-plan / set.", "/* TODO migrate ")
	default:
		return data
	}
}

func rewriteComment(data []byte, suffix, prefix string) []byte {
	end := bytes.Index(data, []byte(suffix))
	if end < 0 {
		return data
	}
	start := bytes.LastIndexByte(data[:end], '\n') + 1
	out := make([]byte, 0, len(data)-(end-start)+len(prefix))
	out = append(out, data[:start]...)
	out = append(out, prefix...)
	return append(out, data[end:]...)
}

// trimAmalgamation removes the units compiled out by config.h and the
// optional subset dependency API.
func trimAmalgamation(data []byte) ([]byte, error) {
	omit := map[string]bool{
		"hb-buffer-serialize.cc": true,
		"hb-buffer-verify.cc":    true,
		"hb-depend.cc":           true,
		"hb-draw.cc":             true,
		"hb-ot-fetch.cc":         true,
		"hb-outline.cc":          true,
		"hb-paint-bounded.cc":    true,
		"hb-paint-extents.cc":    true,
		"hb-paint.cc":            true,
		"hb-style.cc":            true,
	}
	var out bytes.Buffer
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		line := s.Text()
		if name, ok := strings.CutPrefix(line, "#include \""); ok {
			name = strings.TrimSuffix(name, "\"")
			if omit[name] {
				delete(omit, name)
				continue
			}
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	if len(omit) != 0 {
		return nil, fmt.Errorf("amalgamation missing entries for %v", omit)
	}
	return out.Bytes(), s.Err()
}

func scan(root string) (manifest, error) {
	m := manifest{Version: version, ArchiveSHA256: archiveHash, Files: make(map[string]string)}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		m.Files[filepath.ToSlash(rel)] = fmt.Sprintf("%x", sha256.Sum256(data))
		return nil
	})
	return m, err
}

func verify(dir string) error {
	record, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return err
	}
	var want manifest
	if err := json.Unmarshal(record, &want); err != nil {
		return err
	}
	for _, name := range strings.Fields(fileList) {
		if _, ok := want.Files[name]; !ok {
			return fmt.Errorf("manifest missing %s", name)
		}
	}
	if len(want.Files) != len(strings.Fields(fileList)) {
		return errors.New("manifest contains unexpected files")
	}
	have, err := scan(filepath.Join(dir, "hb"))
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(want, have) {
		return errors.New("installed HarfBuzz differs from its manifest")
	}
	got, err := os.ReadFile(filepath.Join(dir, "source_stamp.h"))
	if err != nil {
		return err
	}
	if !bytes.Equal(got, stamp(record)) {
		return errors.New("source_stamp.h differs from the manifest")
	}
	fmt.Printf("verified HarfBuzz %s (%d files)\n", version, len(have.Files))
	return nil
}

func stamp(record []byte) []byte {
	// cgo tracks files in the package directory, so changes to nested
	// sources also need to update a package-local build input.
	return fmt.Appendf(nil, "// Generated by vendorharfbuzz. DO NOT EDIT.\n// Source manifest SHA-256: %x\n", sha256.Sum256(record))
}
