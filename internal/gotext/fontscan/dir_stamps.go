package fontscan

import (
	"encoding/binary"
	"math"
	"os"
	"slices"
	"time"
)

// A dirStamp is the modification time of a directory that a scan walked.
type dirStamp struct {
	path    string
	modTime timeStamp
	root    bool // one of the directories given to the scan
}

// dirStamps records the directories that a scan walked: the font directories
// and every directory below them, with the modification time each had before
// the scan listed it. The records follow the order of the walk.
//
// Adding, removing or renaming a file changes the modification time of its
// directory, so an index whose directories have not changed lists the same
// files as the file system, and a refresh can trust it without a stat per
// font file: see [indexStamp]. A refresh that finds a directory changed
// walks all of them as usual, reusing the footprints of the files that did
// not change.
//
// Limits of the check, which only trusts the directories:
//
//   - A font file rewritten in place, keeping its name, changes its own
//     modification time but not the one of its directory on most file
//     systems, and goes unnoticed. Installers replace files (create and
//     rename, or remove and create), which the check sees. Touching the
//     directory, or removing the index, makes the next refresh look at every
//     file.
//   - A file system whose directory times are coarse, or are not updated
//     when entries change, may hide a change made within the same tick of
//     the scan. The stamps are not kept when a directory changed less than
//     dirStampSettle before the scan started.
//   - A symbolic link to a directory is not walked: only the link, which
//     lives in a walked directory, is tracked.
//
// The stamps are kept in the gzip header, next to the stamp of the build:
// they are nil when the scan did not see every directory, when they were too
// recent, or when there are too many of them to fit.
type dirStamps []dirStamp

// dirStampSettle is how old the modification time of a directory must be,
// at the start of a scan, for the directory to be trusted afterwards.
const dirStampSettle = 2 * time.Second

// dirStampID is the subfield ID of the directory stamps in the extra field
// of the gzip header.
var dirStampID = [2]byte{'F', 'D'}

// maxExtraSize is the size limit of the extra field of a gzip header.
const maxExtraSize = math.MaxUint16

// settled returns the stamps if every directory last changed before the scan
// started at start by at least dirStampSettle, and nil otherwise.
func (ds dirStamps) settled(start time.Time) dirStamps {
	limit := start.Add(-dirStampSettle).UnixNano()
	for _, d := range ds {
		if int64(d.modTime) > limit {
			return nil
		}
	}
	return ds
}

// unchanged reports whether ds was recorded for these font directories and
// no directory has changed since.
func (ds dirStamps) unchanged(roots []string) bool {
	if len(ds) == 0 {
		return false
	}
	i := 0
	for _, d := range ds {
		if !d.root {
			continue
		}
		if i == len(roots) || roots[i] != d.path {
			return false
		}
		i++
	}
	if i != len(roots) {
		return false
	}
	for _, d := range ds {
		info, err := os.Stat(d.path)
		if err != nil || !info.IsDir() || newTimeStamp(info) != d.modTime {
			return false
		}
	}
	return true
}

func (ds dirStamps) equal(other dirStamps) bool {
	return slices.Equal(ds, other)
}

// dirsExtra returns the extra field of a gzip header holding ds, or nil if
// it takes more than limit bytes.
func dirsExtra(ds dirStamps, limit int) []byte {
	size := 2
	for _, d := range ds {
		size += 1 + 8 + 2 + len(d.path)
	}
	if len(ds) > math.MaxUint16 || size > math.MaxUint16 || 4+size > limit {
		return nil
	}
	for _, d := range ds {
		if len(d.path) > math.MaxUint16 {
			return nil
		}
	}
	out := make([]byte, 4, 4+size)
	copy(out, dirStampID[:])
	binary.LittleEndian.PutUint16(out[2:], uint16(size))
	out = binary.BigEndian.AppendUint16(out, uint16(len(ds)))
	for _, d := range ds {
		flags := byte(0)
		if d.root {
			flags = 1
		}
		out = append(out, flags)
		out = binary.BigEndian.AppendUint64(out, uint64(d.modTime))
		out = binary.BigEndian.AppendUint16(out, uint16(len(d.path)))
		out = append(out, d.path...)
	}
	return out
}

// extraDirs returns the directory stamps held in the extra field of a gzip
// header, or nil. A malformed field holds none.
func extraDirs(extra []byte) dirStamps {
	data := extraField(extra, dirStampID)
	if len(data) < 2 {
		return nil
	}
	n := int(binary.BigEndian.Uint16(data))
	data = data[2:]
	out := make(dirStamps, 0, n)
	for range n {
		if len(data) < 1+8+2 {
			return nil
		}
		root := data[0] == 1
		modTime := timeStamp(binary.BigEndian.Uint64(data[1:]))
		size := int(binary.BigEndian.Uint16(data[9:]))
		data = data[11:]
		if len(data) < size {
			return nil
		}
		out = append(out, dirStamp{path: string(data[:size]), modTime: modTime, root: root})
		data = data[size:]
	}
	if len(data) != 0 {
		return nil
	}
	return out
}
