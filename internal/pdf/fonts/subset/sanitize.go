package subset

import (
	"encoding/binary"
	"strings"

	tdfont "github.com/tdewolff/font"
)

// droppedTables are tables a subset never embeds. The font parser reads some
// of them, and rejects forms they take in real fonts (kern subtables whose
// length does not cover their pairs, for example), which would otherwise
// make the whole font embedded.
var droppedTables = [...]string{
	"kern", "morx", "kerx", "feat", "bdat", "bloc", "hdmx", "Zapf", "prop", "meta",
}

// Stand-ins for the tables the font parser requires but a subset does not
// embed, used when the font's own cannot be read.
var (
	// emptyName is a name table of format 0 without records.
	emptyName = []byte{0, 0, 0, 0, 0, 6}
	// emptyPost is a post table of version 3.0: no glyph names.
	emptyPost = append([]byte{0, 3, 0, 0}, make([]byte, 28)...)
)

// sanitizeTables prepares the tables of a face for the font parser: it drops
// the tables a subset does not need and keeps the cmap subtables of the
// formats the parser reads.
func sanitizeTables(tables map[string][]byte) {
	for _, tag := range droppedTables {
		delete(tables, tag)
	}
	if cmap, ok := tables["cmap"]; ok {
		tables["cmap"] = sanitizeCmap(cmap)
	} else {
		tables["cmap"] = emptyCmap
	}
}

// parseSanitized parses tables as a standalone sfnt. When the parser rejects
// a table a subset does not embed, the table is replaced by a stand-in, or
// dropped, and the font parsed again. tables is updated to what was parsed.
// The error is that of the first parse.
func parseSanitized(version uint32, tables map[string][]byte) (*tdfont.SFNT, error) {
	sanitizeTables(tables)
	sf, first := parseSFNT(writeSFNT(version, tables))
	if first == nil {
		return sf, nil
	}
	err := first
	// Each table is replaced at most once, then the cmap is tried with its
	// Unicode subtables alone and then empty.
	replaced := map[string]bool{}
	for range 8 {
		tag, _, ok := strings.Cut(err.Error(), ":")
		if !ok || replaced[tag] {
			return nil, first
		}
		switch tag {
		case "cmap":
			unicode := filterCmap(tables["cmap"], isUnicodeRecord)
			if replaced["cmap unicode"] || len(unicode) == len(tables["cmap"]) {
				tables["cmap"] = emptyCmap
				replaced[tag] = true
			} else {
				tables["cmap"] = unicode
				replaced["cmap unicode"] = true
			}
		case "name":
			tables[tag], replaced[tag] = emptyName, true
		case "post":
			tables[tag], replaced[tag] = emptyPost, true
		case "OS/2":
			delete(tables, tag)
			replaced[tag] = true
		case "vhea", "vmtx":
			delete(tables, "vhea")
			delete(tables, "vmtx")
			replaced["vhea"], replaced["vmtx"] = true, true
		default:
			return nil, first
		}
		if sf, err = parseSFNT(writeSFNT(version, tables)); err == nil {
			return sf, nil
		}
	}
	return nil, first
}

// sanitizeCmap returns cmap with only the subtables of formats the font
// parser reads (0, 4, 6 and 12), or the empty cmap when none is left. A cmap
// that already has only such subtables is returned unchanged.
func sanitizeCmap(cmap []byte) []byte {
	return filterCmap(cmap, func(platform, encoding, format uint16) bool {
		return format == 0 || format == 4 || format == 6 || format == 12
	})
}

// isUnicodeRecord reports whether a cmap encoding record maps Unicode code
// points with a subtable the font parser reads.
func isUnicodeRecord(platform, encoding, format uint16) bool {
	unicode := platform == 0 && encoding != 5 || platform == 3 && (encoding == 1 || encoding == 10)
	return unicode && (format == 4 || format == 12)
}

// filterCmap returns cmap with the encoding records that keep accepts and
// whose subtables lie within the table, each kept subtable written once. It
// returns cmap unchanged when every record is kept, and the empty cmap when
// none is or the table cannot be read.
func filterCmap(cmap []byte, keep func(platform, encoding, format uint16) bool) []byte {
	if len(cmap) < 4 || binary.BigEndian.Uint16(cmap) != 0 {
		return emptyCmap
	}
	n := int(binary.BigEndian.Uint16(cmap[2:]))
	if len(cmap) < 4+8*n {
		return emptyCmap
	}
	type record struct {
		platform, encoding uint16
		data               []byte
		offset             uint32
	}
	var kept []record
	for i := 0; i < n; i++ {
		rec := cmap[4+8*i:]
		platform, encoding := binary.BigEndian.Uint16(rec), binary.BigEndian.Uint16(rec[2:])
		offset := binary.BigEndian.Uint32(rec[4:])
		if uint64(offset)+8 > uint64(len(cmap)) {
			continue
		}
		sub := cmap[offset:]
		format := binary.BigEndian.Uint16(sub)
		var length uint64
		switch format {
		case 0, 2, 4, 6:
			length = uint64(binary.BigEndian.Uint16(sub[2:]))
		case 8, 10, 12, 13, 14:
			length = uint64(binary.BigEndian.Uint32(sub[4:]))
			if format == 14 {
				length = uint64(binary.BigEndian.Uint32(sub[2:]))
			}
		default:
			continue
		}
		if length > uint64(len(sub)) || !keep(platform, encoding, format) {
			continue
		}
		kept = append(kept, record{platform, encoding, sub[:length], offset})
	}
	if len(kept) == n {
		return cmap
	}
	if len(kept) == 0 {
		return emptyCmap
	}

	out := make([]byte, 4+8*len(kept), len(cmap))
	binary.BigEndian.PutUint16(out[2:], uint16(len(kept)))
	written := map[uint32]uint32{}
	for i, r := range kept {
		off, ok := written[r.offset]
		if !ok {
			off = uint32(len(out))
			written[r.offset] = off
			out = append(out, r.data...)
		}
		rec := out[4+8*i:]
		binary.BigEndian.PutUint16(rec, r.platform)
		binary.BigEndian.PutUint16(rec[2:], r.encoding)
		binary.BigEndian.PutUint32(rec[4:], off)
	}
	return out
}
