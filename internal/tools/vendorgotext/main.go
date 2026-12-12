// Command vendorgotext generates and verifies internal/gotext, the copy of
// the go-text/typesetting packages pdfgen builds with.
//
// The copy is a function of internal/gotext/manifest.json and the numbered
// patches in internal/gotext/patches: the pinned module is downloaded
// through the go command (honouring GOPROXY and the module cache) and its zip
// is checked against the go.sum hash the manifest pins. The generator copies
// the listed packages' non-test Go files and the license files, rewrites the
// module's import paths, disables imported go:generate directives, formats
// the files, applies the patches in order (failing on any conflict) and
// writes VENDOR.md with the revision, licenses and SHA-256 hashes of the
// patches and files. When the manifest names a digest package, the
// generator also writes copy_digest.go there, declaring the SHA-256 of the
// copy's non-test files after patching. Nothing is written until the whole copy is built, so a
// failure leaves the installed tree as it was.
//
// Usage:
//
//	vendorgotext [-dir internal/gotext] [-zip version.zip] [-check | -tests DIR]
//
// -zip reads the module zip from a file instead, such as one in the module
// cache; the <version>.info file next to it must record the pinned commit.
//
// -check regenerates the copy in memory and fails if the installed tree
// differs in any byte or file. -tests writes, into an empty DIR, a standalone
// module with the copy plus the source's tests, test-only packages and
// fixtures, for running the source's test suite.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "vendorgotext:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("vendorgotext", flag.ContinueOnError)
	dir := fs.String("dir", ".", "directory of the copy, holding "+manifestName)
	checkOnly := fs.Bool("check", false, "verify the installed copy instead of writing it")
	tests := fs.String("tests", "", "write a test module into this empty directory instead")
	zipPath := fs.String("zip", "", "use this module zip, with its .info file alongside, instead of downloading it (both verified)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments %q", fs.Args())
	}
	if *checkOnly && *tests != "" {
		return errors.New("-check and -tests are exclusive")
	}
	m, err := loadManifest(*dir)
	if err != nil {
		return err
	}
	patches, err := loadPatches(*dir, m)
	if err != nil {
		return err
	}
	var data []byte
	if *zipPath != "" {
		data, err = readLocal(m, *zipPath)
	} else {
		data, err = download(m)
	}
	if err != nil {
		return err
	}
	files, err := openModule(m, data)
	if err != nil {
		return err
	}
	b := newBuilder(m, *tests != "")
	if err := b.build(files, patches); err != nil {
		return err
	}

	if *tests != "" {
		root, err := findRoot(*dir)
		if err != nil {
			return err
		}
		if err := writeTests(*tests, root, m, b.tree); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "wrote test module for %s@%s to %s (%d files)\n", m.Module, m.Version, *tests, len(b.tree))
		return nil
	}

	b.tree[vendorName] = renderVendor(m, patches, b.tree)
	if *checkOnly {
		if err := check(*dir, m, b.tree); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "verified %s at %s (%d files)\n", filepath.ToSlash(*dir), m.Commit, len(b.tree))
		return nil
	}
	if err := install(*dir, m, b.tree); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "generated %s at %s (%d files, %d patches)\n", filepath.ToSlash(*dir), m.Commit, len(b.tree), len(patches))
	return nil
}
