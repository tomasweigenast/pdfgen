package fontscan

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
)

// indexStampMagic starts a stamp, which is the magic and a SHA-256.
const indexStampMagic = "FSSTAMP1"

// indexStampSize is the size of a stamp.
const indexStampSize = len(indexStampMagic) + sha256.Size

// indexStampID is the subfield ID of the stamp in the extra field of the
// gzip header (RFC 1952, section 2.3.1.1).
var indexStampID = [2]byte{'F', 'S'}

// indexStamp identifies the program that wrote an index: the index format,
// the digest of this copy of the package sources (copyDigest, which changes
// with any source or patch change) and the build of the main module, from
// its embedded build information (module versions and sums, VCS revision,
// build settings and toolchain).
//
// The stamp is kept in the extra field of the gzip header, which readers of
// the index that do not know it skip: the records, the format version and
// the cache file name are unchanged.
//
// A refresh that finds its own stamp on an index whose files all match the
// file system (same paths, same order, same modification times) trusts the
// index without loading a face from it: the same code produced the
// footprints, and the files have not changed since. Any other index (no
// stamp, a stamp from another build, another version of the package or any
// other program sharing the cache directory) is validated as before, and
// written again with this build's stamp once validated. When only the stamp
// is missing and the index cannot be written, the validated index is used
// anyway.
//
// The stamp records provenance, not authenticity: it is a public function
// of the build, so whoever can write to the cache directory can forge it,
// as they could already replace the index or the fonts it points to. The
// cache directory is expected to be private to the user.
//
// Reuse of footprints is unchanged: it relies on the path and the
// modification time. A font replaced by another file with the same
// modification time keeps its old footprint, as before; with a trusted
// index, such a file that cannot be loaded any more is only detected when a
// face is loaded from it, not during the refresh.
//
// Concurrent processes may refresh the same index: each reads a complete
// file (files are replaced by rename) and either trusts it, or validates and
// replaces it with an equivalent one. The last writer wins.
//
// It is nil, and no index is trusted or stamped, when the build does not
// identify its sources: see computeIndexStamp.
var indexStamp = sync.OnceValue(func() []byte {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil
	}
	return computeIndexStamp(info)
})

// computeIndexStamp returns the stamp of the build described by info, or
// nil when two different builds could share the same description: a main
// module built without a clean VCS revision (local changes, -buildvcs=false,
// a source tree outside version control) and without a released module
// version, or any module replaced by a directory, whose contents are not
// recorded.
func computeIndexStamp(info *debug.BuildInfo) []byte {
	if !identifiedBuild(info) {
		return nil
	}
	h := sha256.New()
	field := func(s string) {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(s)))
		h.Write(n[:])
		io.WriteString(h, s)
	}
	field("fontscan index")
	field(fmt.Sprint(cacheFormatVersion))
	field(copyDigest)
	field(runtime.GOOS)
	field(runtime.GOARCH)
	field(info.GoVersion)
	field(info.Path)
	module := func(m *debug.Module) {
		for kind := "module"; m != nil; kind = "replaced by" {
			field(kind)
			field(m.Path)
			field(m.Version)
			field(m.Sum)
			m = m.Replace
		}
	}
	module(&info.Main)
	for _, dep := range info.Deps {
		module(dep)
	}
	for _, setting := range info.Settings {
		field("setting")
		field(setting.Key)
		field(setting.Value)
	}
	return append([]byte(indexStampMagic), h.Sum(nil)...)
}

func identifiedBuild(info *debug.BuildInfo) bool {
	if info.Main.Replace != nil {
		return false
	}
	for _, dep := range info.Deps {
		if dep.Replace != nil && dep.Replace.Version == "" {
			return false
		}
	}
	var revision, modified string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value
		}
	}
	if revision != "" {
		return modified == "false"
	}
	// Without VCS information, only a module version from a proxy or a
	// module cache (with its checksum) names the sources.
	version := info.Main.Version
	return version != "" && version != "(devel)" && info.Main.Sum != "" &&
		!strings.Contains(version, "+dirty")
}

// stampExtra returns the extra field of a gzip header holding stamp.
func stampExtra(stamp []byte) []byte {
	out := make([]byte, 4, 4+len(stamp))
	copy(out, indexStampID[:])
	binary.LittleEndian.PutUint16(out[2:], uint16(len(stamp)))
	return append(out, stamp...)
}

// extraField returns the data of the subfield id in the extra field of a
// gzip header, or nil. Other subfields are ignored, and a malformed field
// holds no data.
func extraField(extra []byte, id [2]byte) []byte {
	for len(extra) >= 4 {
		size := int(binary.LittleEndian.Uint16(extra[2:]))
		if len(extra) < 4+size {
			return nil
		}
		if [2]byte(extra[:2]) == id {
			return extra[4 : 4+size]
		}
		extra = extra[4+size:]
	}
	return nil
}

// extraStamp returns the stamp held in the extra field of a gzip header, or
// nil. Other subfields are ignored, and a malformed field holds no stamp.
func extraStamp(extra []byte) []byte {
	data := extraField(extra, indexStampID)
	if len(data) != indexStampSize || !strings.HasPrefix(string(data), indexStampMagic) {
		return nil
	}
	return data
}
