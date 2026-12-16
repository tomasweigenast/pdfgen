package fontscan

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
)

// defines the routines to serialize a font set to
// the disk

// assume len(dst) >= 4
func serializeFloat(f float32, dst []byte) {
	binary.BigEndian.PutUint32(dst, math.Float32bits(f))
}

// assume len(src) >= 4
func deserializeFloat(src []byte) float32 {
	return math.Float32frombits(binary.BigEndian.Uint32(src))
}

func serializeString(s string) []byte {
	// truncate to the uint16 length prefix; paths and family names never get this long
	L := min(len(s), math.MaxUint16)
	buffer := make([]byte, 2+L) // len as uint16 + data
	binary.BigEndian.PutUint16(buffer, uint16(L))
	copy(buffer[2:], s)
	return buffer
}

func deserializeString(s *string, data []byte) (int, error) {
	if len(data) < 2 {
		return 0, errors.New("invalid string (EOF)")
	}
	L := int(binary.BigEndian.Uint16(data))
	if len(data) < 2+L {
		return 0, errors.New("invalid string length (EOF)")
	}
	*s = string(data[2 : 2+L])
	return 2 + L, nil
}

const aspectSize = 1 + 4 + 4

// serializeTo serialize the Aspect in binary format
func serializeAspect(as font.Aspect) []byte {
	var buffer [aspectSize]byte
	buffer[0] = byte(as.Style)
	serializeFloat(float32(as.Weight), buffer[1:])
	serializeFloat(float32(as.Stretch), buffer[5:])
	return buffer[:]
}

// deserializeFrom reads the binary format produced by serializeTo
// it returns the number of bytes read from `data`
func deserializeAspectFrom(data []byte, as *font.Aspect) (int, error) {
	if len(data) < aspectSize {
		return 0, errors.New("invalid Aspect (EOF)")
	}
	as.Style = font.Style(data[0])
	as.Weight = font.Weight(deserializeFloat(data[1:]))
	as.Stretch = font.Stretch(deserializeFloat(data[5:]))
	return aspectSize, nil
}

// serializeTo serialize the Footprint in binary format,
// by appending to `dst` and returning the slice
func (fp Footprint) serializeTo(dst []byte) []byte {
	dst = append(dst, serializeString(fp.Location.File)...)

	var buffer [4]byte
	binary.BigEndian.PutUint16(buffer[:], fp.Location.Index)
	binary.BigEndian.PutUint16(buffer[2:], fp.Location.Instance)
	dst = append(dst, buffer[:]...)

	dst = append(dst, serializeString(fp.Family)...)
	dst = append(dst, fp.Runes.serialize()...)
	dst = append(dst, fp.Scripts.serialize()...)
	dst = append(dst, fp.Langs.serialize()...)
	dst = append(dst, serializeAspect(fp.Aspect)...)

	return dst
}

// deserializeFrom reads the binary format produced by serializeTo
// it returns the number of bytes read from `data`
func (fp *Footprint) deserializeFrom(data []byte) (int, error) {
	n, err := deserializeString(&fp.Location.File, data)
	if err != nil {
		return 0, err
	}
	if len(data) < n+4 {
		return 0, errors.New("invalid Location (EOF)")
	}
	fp.Location.Index = binary.BigEndian.Uint16(data[n:])
	fp.Location.Instance = binary.BigEndian.Uint16(data[n+2:])
	n += 4

	read, err := deserializeString(&fp.Family, data[n:])
	if err != nil {
		return 0, err
	}
	n += read
	read, err = fp.Runes.deserializeFrom(data[n:])
	if err != nil {
		return 0, err
	}
	n += read
	read, err = fp.Scripts.deserializeFrom(data[n:])
	if err != nil {
		return 0, err
	}
	n += read
	read, err = fp.Langs.deserializeFrom(data[n:])
	if err != nil {
		return 0, err
	}
	n += read
	read, err = deserializeAspectFrom(data[n:], &fp.Aspect)
	if err != nil {
		return 0, err
	}
	n += read

	return n, nil
}

// serialize into binary format, appending to `dst` and returning
// the updated slice
func serializeFootprintsTo(footprints []Footprint, dst []byte) []byte {
	for _, fp := range footprints {
		dst = fp.serializeTo(dst)
	}
	return dst
}

// parses the format written by `serializeFootprints`
func deserializeFootprints(src []byte) (out []Footprint, err error) {
	for totalRead := 0; totalRead < len(src); {
		var fp Footprint
		read, err := fp.deserializeFrom(src[totalRead:])
		if err != nil {
			return nil, fmt.Errorf("invalid footprints: %s", err)
		}
		totalRead += read

		out = append(out, fp)
	}

	return out, nil
}

func (ff fileFootprints) serializeTo(dst []byte) []byte {
	dst = append(dst, serializeString(ff.path)...)
	dst = append(dst, ff.modTime.serialize()...)
	// end by the variable length footprint list
	dst = serializeFootprintsTo(ff.footprints, dst)
	return dst
}

func (ff *fileFootprints) deserializeFrom(src []byte) error {
	n, err := deserializeString(&ff.path, src)
	if err != nil {
		return err
	}
	if len(src) < n+8 {
		return errors.New("invalid fileFootprints (EOF)")
	}
	ff.modTime.deserialize(src[n:])
	n += 8
	ff.footprints, err = deserializeFootprints(src[n:])
	if err != nil {
		return err
	}
	return nil
}

// Version 8 excludes code points mapped to glyph 0 from rune coverage.
// Version 9 drops faces whose long metric counts contradict maxp.
const cacheFormatVersion = 9

// serializeTo serializes the index into binary format, in a gzip container,
// with this build's stamp in the gzip header (see indexStamp).
//
//lint:ignore U1000 used by the tests
func (index systemFontsIndex) serializeTo(w io.Writer) error {
	return index.serializeWith(w, indexStamp(), nil)
}

// serializeStampedTo writes the index with the given stamp, which is
// either nil or indexStampSize bytes.
//
//lint:ignore U1000 used by the tests
func (index systemFontsIndex) serializeStampedTo(w io.Writer, stamp []byte) error {
	return index.serializeWith(w, stamp, nil)
}

// serializeWith writes the index in binary format, in a gzip container, with
// the given stamp (nil, or indexStampSize bytes) and directory stamps (see
// dirStamps) in the gzip header.
//
// The records are stored, not deflated: the index is read by every process
// that renders text, and inflating it costs more than reading it. Readers of
// the format do not care how the container compresses.
func (index systemFontsIndex) serializeWith(w io.Writer, stamp []byte, dirs dirStamps) error {
	// version as uint16 + len as uint32 + somewhat the minimum size for a footprint
	buffer := make([]byte, 6, max(6, 4+len(index)*(aspectSize+1+2)))
	binary.BigEndian.PutUint16(buffer[:], cacheFormatVersion)
	binary.BigEndian.PutUint32(buffer[2:], uint32(len(index)))

	for _, ff := range index {
		// add buffer to store the length of the encoded fileFootprints,
		// needed when decoding from a stream
		n := len(buffer)
		buffer = append(buffer, make([]byte, 4)...)

		buffer = ff.serializeTo(buffer)

		size := len(buffer) - n - 4
		binary.BigEndian.PutUint32(buffer[n:], uint32(size))
	}
	wr, err := gzip.NewWriterLevel(w, gzip.NoCompression)
	if err != nil {
		return fmt.Errorf("serializing font footprints: %s", err)
	}
	var extra []byte
	if stamp != nil {
		extra = stampExtra(stamp)
	}
	if dirs != nil {
		extra = append(extra, dirsExtra(dirs, maxExtraSize-len(extra))...)
	}
	wr.Header.Extra = extra
	_, err = wr.Write(buffer)
	if err != nil {
		return fmt.Errorf("serializing font footprints: %s", err)
	}
	err = wr.Close()
	if err != nil {
		return fmt.Errorf("compressing serialized font footprints: %s", err)
	}
	return nil
}

// maxIndexSize bounds the memory taken by a decoded index file.
const maxIndexSize = 1 << 30

// deserializeIndex parses the format written by serializeTo, returning the
// stamp of the index, or nil when it has none.
//
//lint:ignore U1000 used by the tests
func deserializeIndex(src io.Reader) (systemFontsIndex, []byte, error) {
	index, stamp, _, err := deserializeIndexWithDirs(src, 0)
	return index, stamp, err
}

// deserializeIndexWithDirs parses the format written by serializeWith,
// returning the stamp of the index, or nil when it has none, and its
// directory stamps, or nil. sizeHint is the expected size of the records,
// or zero.
func deserializeIndexWithDirs(src io.Reader, sizeHint int) (systemFontsIndex, []byte, dirStamps, error) {
	r, err := gzip.NewReader(src)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("invalid compressed index file: %s", err)
	}
	defer r.Close()

	// The records are read whole: this is a single copy of the data, and a
	// read to EOF also verifies the gzip checksum.
	var buffer bytes.Buffer
	buffer.Grow(max(0, min(sizeHint, maxIndexSize)) + bytes.MinRead)
	if _, err := io.Copy(&buffer, io.LimitReader(r, maxIndexSize+1)); err != nil {
		return nil, nil, nil, fmt.Errorf("invalid index: %s", err)
	}
	data := buffer.Bytes()
	if len(data) > maxIndexSize {
		return nil, nil, nil, errors.New("font index too large")
	}

	// read the expected length
	if len(data) < 6 {
		return nil, nil, nil, errors.New("invalid index format: unexpected EOF")
	}
	version := binary.BigEndian.Uint16(data)
	if version != cacheFormatVersion {
		return nil, nil, nil, fmt.Errorf("different index version format: found %d", version)
	}
	L := binary.BigEndian.Uint32(data[2:])
	data = data[6:]
	const minRecord = 4 + 2 + 8 // size, path length, modification time
	if uint64(L)*minRecord > uint64(len(data)) {
		return nil, nil, nil, errors.New("invalid index: unexpected EOF")
	}
	out := make(systemFontsIndex, 0, L)
	for i := uint32(0); i < L; i++ {
		// size of the encoded footprint
		if len(data) < 4 {
			return nil, nil, nil, errors.New("invalid index: unexpected EOF")
		}
		size := uint64(binary.BigEndian.Uint32(data))
		data = data[4:]
		if size > uint64(len(data)) {
			return nil, nil, nil, errors.New("invalid index: unexpected EOF")
		}

		var fp fileFootprints
		err = fp.deserializeFrom(data[:size])
		if err != nil {
			return nil, nil, nil, fmt.Errorf("invalid index: %s", err)
		}
		data = data[size:]

		out = append(out, fp)
	}
	if len(data) != 0 {
		return nil, nil, nil, errors.New("unexpected data after font index")
	}

	return out, extraStamp(r.Header.Extra), extraDirs(r.Header.Extra), nil
}

// readIndexData reads f whole, in one allocation when its size is known.
func readIndexData(f *os.File) ([]byte, error) {
	info, err := f.Stat()
	if err != nil || info.Size() <= 0 || info.Size() > maxIndexSize {
		return io.ReadAll(io.LimitReader(f, maxIndexSize))
	}
	// One byte more than the size shows whether the file grew.
	data := make([]byte, info.Size()+1)
	n, err := io.ReadFull(f, data)
	if err == io.ErrUnexpectedEOF || err == io.EOF {
		return data[:n], nil
	}
	if err != nil {
		return nil, err
	}
	rest, err := io.ReadAll(io.LimitReader(f, maxIndexSize))
	return append(data, rest...), err
}

// deserializeIndexFile reads the index at cachePath, with its stamp.
//
//lint:ignore U1000 used by the tests
func deserializeIndexFile(cachePath string) (systemFontsIndex, []byte, error) {
	index, stamp, _, err := readIndexFile(cachePath)
	return index, stamp, err
}

// readIndexFile reads the index at cachePath, with its stamp and directory
// stamps.
func readIndexFile(cachePath string) (systemFontsIndex, []byte, dirStamps, error) {
	f, err := openIndexFile(cachePath)
	if err != nil {
		return nil, nil, nil, err
	}
	defer f.Close()

	data, err := readIndexData(f)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("reading index file: %s", err)
	}

	// The size of the records is in the last four bytes of the gzip stream.
	hint := 0
	if len(data) >= 4 {
		hint = int(binary.LittleEndian.Uint32(data[len(data)-4:]))
	}
	return deserializeIndexWithDirs(bytes.NewReader(data), hint)
}

// serializeToFile writes the index to cachePath.
//
//lint:ignore U1000 used by the tests
func (index systemFontsIndex) serializeToFile(cachePath string) error {
	return index.writeFile(cachePath, nil)
}

// writeFile writes the index and its directory stamps to cachePath.
func (index systemFontsIndex) writeFile(cachePath string, dirs dirStamps) error {
	dir := filepath.Dir(cachePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("unable to create system font cache dir %q: %w", dir, err)
	}
	cachePath, info, err := indexWriteTarget(cachePath)
	if err != nil {
		return err
	}
	return index.replaceFile(cachePath, info, dirs)
}

func (index systemFontsIndex) replaceFile(cachePath string, info os.FileInfo, dirs dirStamps) error {
	mode := os.FileMode(0o666) // match os.Create, including the caller's umask
	if info != nil {
		mode = 0o600 // apply the existing permissions before publication
	}
	tempPath := filepath.Join(filepath.Dir(cachePath), ".font-index-"+rand.Text())
	f, err := os.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer os.Remove(tempPath)

	writeErr := index.serializeWith(f, indexStamp(), dirs)
	if writeErr == nil && info != nil {
		writeErr = f.Chmod(info.Mode().Perm())
	}
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	if err := os.Rename(tempPath, cachePath); err != nil {
		if indexReplacementBlocked(cachePath, err) {
			return nil
		}
		return err
	}
	return nil
}

// indexWriteTarget follows the final link so that publishing the index
// replaces its target. A dangling link can still point to a new cache file.
func indexWriteTarget(path string) (string, os.FileInfo, error) {
	for range 40 {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return path, nil, nil
		}
		if err != nil {
			return "", nil, err
		}
		if info.Mode().IsRegular() {
			return path, info, nil
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return "", nil, fmt.Errorf("font index %q is not a regular file", path)
		}

		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			path = resolved
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", nil, err
		}
		target, err := os.Readlink(path)
		if err != nil {
			return "", nil, err
		}
		if !filepath.IsAbs(target) {
			if filepath.VolumeName(target) != "" || (len(target) > 0 && os.IsPathSeparator(target[0])) {
				return "", nil, fmt.Errorf("ambiguous font index link target %q", target)
			}
			dir, _ := filepath.Split(path)
			target = dir + target
		}

		// Resolve the parent before cleaning the path. A ".." after a
		// directory link refers to the parent of its resolved target.
		dir, name := filepath.Split(target)
		if name == "" || name == "." || name == ".." {
			return "", nil, fmt.Errorf("invalid font index link target %q", target)
		}
		dir, err = filepath.EvalSymlinks(dir)
		if err != nil {
			return "", nil, err
		}
		path = filepath.Join(dir, name)
	}
	return "", nil, fmt.Errorf("too many symbolic links for font index %q", path)
}
