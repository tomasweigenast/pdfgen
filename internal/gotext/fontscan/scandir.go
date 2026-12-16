package fontscan

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// recursively walk through the given directory, scanning font files and calling dst.consume
// for each valid file found. visited is keyed by walk path, without resolving symbolic links.
func (dst *footprintScanner) scanDirectory(logger Logger, dir string, visited map[string]bool) error {
	walkFn := func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			logger.Printf("error walking font directory %q: %v", path, err)
			dst.dirsPartial = true
			return filepath.SkipDir
		}

		if d.IsDir() { // keep going
			if path != dir {
				// The time is read before the directory is listed, so a
				// change made while it is listed shows up later.
				info, err := d.Info()
				if err != nil {
					dst.dirsPartial = true
					return nil
				}
				dst.dirs = append(dst.dirs, dirStamp{path: path, modTime: newTimeStamp(info)})
			}
			return nil
		}

		if visited[path] {
			return nil // skip the path
		}
		visited[path] = true

		// load the information, following potential symoblic links
		info, err := os.Stat(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				logger.Printf("skipping dead link or missing file: %q", path)
				return nil
			}
			return fmt.Errorf("failed to stat %q: %w", path, err)
		}

		// always ignore files which should never be font files
		if ignoreFontFile(info.Name()) {
			return nil
		}

		err = dst.consume(path, info)

		return err
	}

	if info, err := os.Stat(dir); err == nil {
		dst.dirs = append(dst.dirs, dirStamp{path: dir, modTime: newTimeStamp(info), root: true})
	} else {
		dst.dirsPartial = true
	}

	err := filepath.WalkDir(dir, walkFn)

	return err
}

type dirEntry = fs.DirEntry

func readDir(name string) ([]dirEntry, error) {
	return os.ReadDir(name)
}
