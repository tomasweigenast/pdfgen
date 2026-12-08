package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// writeOutput streams what write produces to the file at path.
//
// A regular file, or a path that names none yet, is written to a temporary
// file in the same directory that replaces the target only when the whole
// document has been written, so a failed conversion leaves no partial file
// and keeps the file that was there. The permissions of an existing file are
// kept; a new file gets what the umask allows, like any file the command
// creates. A symbolic link is followed, so the link stays a link.
//
// Anything else that already exists, such as /dev/stdout, a pipe or a
// device, cannot be replaced and is written directly.
func writeOutput(path string, write func(io.Writer) error) error {
	target, perm, replaceable := outputTarget(path)
	if !replaceable {
		return writeDirect(path, write)
	}

	f, tmp, err := createSibling(target)
	if err != nil {
		return fmt.Errorf("create PDF file: %w", named(path, err))
	}
	// The temporary file must not outlive an interruption either.
	forget := cleanups.add(func() { _ = os.Remove(tmp) })
	defer forget()

	out := bufio.NewWriter(f)
	err = write(out)
	if err == nil {
		err = out.Flush()
	}
	if cerr := f.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("close PDF file: %w", cerr)
	}
	if err == nil && perm != 0 {
		err = os.Chmod(tmp, perm)
	}
	if err == nil {
		if err = os.Rename(tmp, target); err != nil {
			err = fmt.Errorf("create PDF file: %w", named(path, err))
		}
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// outputTarget resolves the path to write: the file behind a symbolic link,
// the permissions of a file that exists, and whether the target may be
// replaced by renaming a temporary file onto it.
func outputTarget(path string) (target string, perm fs.FileMode, replaceable bool) {
	fi, err := os.Stat(path)
	switch {
	case err == nil && fi.Mode().IsRegular():
		target, err = filepath.EvalSymlinks(path)
		if err != nil {
			return path, 0, false
		}
		return target, fi.Mode().Perm(), true
	case err == nil:
		return path, 0, false
	case errors.Is(err, fs.ErrNotExist):
		// A dangling link is created through, which only the direct write does.
		if _, lerr := os.Lstat(path); lerr == nil {
			return path, 0, false
		}
		return path, 0, true
	}
	return path, 0, false
}

// writeDirect writes to the path itself, which a failure may leave partial.
func writeDirect(path string, write func(io.Writer) error) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return fmt.Errorf("create PDF file: %w", err)
	}
	out := bufio.NewWriter(f)
	err = write(out)
	if err == nil {
		err = out.Flush()
	}
	if cerr := f.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("close PDF file: %w", cerr)
	}
	return err
}

// createSibling creates a new file next to target, with a name nobody else
// uses, and the permissions of a file created by the command.
func createSibling(target string) (*os.File, string, error) {
	dir, base := filepath.Split(target)
	var lastErr error
	for range 16 {
		var id [6]byte
		if _, err := rand.Read(id[:]); err != nil {
			return nil, "", err
		}
		name := filepath.Join(dir, "."+base+"."+hex.EncodeToString(id[:])+".tmp")
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
		if err == nil {
			return f, name, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, "", err
		}
		lastErr = err
	}
	return nil, "", lastErr
}

// named reports err as a failure to open the path the person gave, not the
// temporary file next to it.
func named(path string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return &fs.PathError{Op: "open", Path: path, Err: pe.Err}
	}
	return err
}
