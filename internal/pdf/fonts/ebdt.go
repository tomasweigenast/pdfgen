package fonts

import (
	"bytes"
	"encoding/binary"
	"log/slog"
	"math/bits"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"

	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// Limits on what is read from the bitmap tables of a font. The tables are
// untrusted: their counts and offsets say how much work there is to do, and
// a few bytes may claim millions of glyphs.
const (
	// maxBitmapEntries is the number of glyph locations read from the index
	// subtables of the strike. Glyph indices have 16 bits and every glyph has
	// one location, so a font that needs more than twice that repeats glyphs
	// over several ranges.
	maxBitmapEntries = 1 << 17
	// bitmapHeaderSize is the size of the header of EBLC, where the records
	// of the strikes start.
	bitmapHeaderSize = 8
	// maxComponents is the number of components drawn for a composite
	// glyph.
	maxComponents = 255
	// composeBudget is the number of pixels that the components of all the
	// composite glyphs of a font may visit. A font gets a fraction of a
	// second of work out of hostile tables.
	composeBudget = 1 << 26
	// maxBitmapWarnings is the number of warnings of each kind given for the
	// glyphs of a font before the rest are counted.
	maxBitmapWarnings = 8
)

// bitmapGlyph is a glyph of the first bitmap strike of a font, with the
// metrics its data or its index subtable gives. The pixels are decoded when
// the glyph is written.
type bitmapGlyph struct {
	// format is the image format (EBDT, "Glyph bitmap formats").
	format int
	// width, height and advance are in pixels, and x and y are the position
	// of the lower left corner of the image relative to the origin.
	width, height, advance int
	x, y                   int
	// stride is the number of bytes of a row of the written image.
	stride int
	// data is the image data without the metrics.
	data []byte
}

// bitmapStrike is the first strike of the bitmap tables of a font.
type bitmapStrike struct {
	// order lists the glyph indices in the order the strike declares them.
	order  []uint16
	glyphs map[uint16]*bitmapGlyph
	// log receives the warnings about the strike; nil means
	// logging.Logger.
	log *slog.Logger

	// spent is the number of pixels visited by composite glyphs so far.
	spent int
}

// indexRange is the glyph range of an index subtable and the metrics it
// gives to all of them, which only some formats have.
type indexRange struct {
	first, last uint16
	metrics     *glyphMetrics
}

type glyphMetrics struct {
	height, width, advance int
	bearingX, bearingY     int
}

// hasBitmapOnly reports whether the font has bitmap glyphs and no outlines:
// EBDT and EBLC tables, and no glyf table or an empty one.
func hasBitmapOnly(raw []byte, index int) bool {
	ld, err := tableLoader(raw, index)
	if err != nil {
		return false
	}
	if !ld.HasTable(tagEBDT) || !ld.HasTable(tagEBLC) {
		return false
	}
	if !ld.HasTable(tagGlyf) {
		return true
	}
	glyf, err := ld.RawTable(tagGlyf)
	return err == nil && len(glyf) == 0
}

var (
	tagEBDT = opentype.MustNewTag("EBDT")
	tagEBLC = opentype.MustNewTag("EBLC")
	tagGlyf = opentype.MustNewTag("glyf")
	tagCFF2 = opentype.MustNewTag("CFF2")
)

func tableLoader(raw []byte, index int) (*opentype.Loader, error) {
	loaders, err := opentype.NewLoaders(bytes.NewReader(raw))
	if err != nil || index < 0 || index >= len(loaders) {
		return nil, errNoBitmaps
	}
	return loaders[index], nil
}

type bitmapError string

func (e bitmapError) Error() string { return string(e) }

const errNoBitmaps = bitmapError("no bitmap tables")

func u16(b []byte, off int) (int, bool) {
	if off < 0 || off+2 > len(b) {
		return 0, false
	}
	return int(binary.BigEndian.Uint16(b[off:])), true
}

func u32(b []byte, off int) (int, bool) {
	if off < 0 || off+4 > len(b) {
		return 0, false
	}
	v := binary.BigEndian.Uint32(b[off:])
	if bits.UintSize == 32 && v > 1<<31-1 {
		return 0, false
	}
	return int(v), true
}

// readBitmapStrike reads the glyphs of the first strike of the bitmap tables
// of the font. family names the font in warnings. Glyphs whose metrics
// cannot be found are warned about and left out, as are glyphs with no data.
func readBitmapStrike(logger *slog.Logger, raw []byte, index int, family string) (*bitmapStrike, error) {
	ld, err := tableLoader(raw, index)
	if err != nil {
		return nil, err
	}
	eblc, err := ld.RawTable(tagEBLC)
	if err != nil {
		return nil, err
	}
	ebdt, err := ld.RawTable(tagEBDT)
	if err != nil {
		return nil, err
	}
	return parseBitmapStrike(logger, eblc, ebdt, family)
}

// parseBitmapStrike reads the first strike of the EBLC and EBDT tables.
func parseBitmapStrike(logger *slog.Logger, eblc, ebdt []byte, family string) (*bitmapStrike, error) {
	locs, ranges, err := readLocations(eblc)
	if err != nil {
		return nil, err
	}

	strike := &bitmapStrike{glyphs: map[uint16]*bitmapGlyph{}, log: logger}
	var unknown, unsupported int
	defer func() {
		if n := unknown - maxBitmapWarnings; n > 0 {
			logging.Warnf(logger, "Unknown bitmap metrics in %q for %d more glyphs", family, n)
		}
		if n := unsupported - maxBitmapWarnings; n > 0 {
			logging.Warnf(logger, "Unsupported bitmap glyph format in %q for %d more glyphs", family, n)
		}
	}()
	for _, loc := range locs {
		if loc.start >= int64(len(ebdt)) || loc.end <= loc.start {
			// A glyph without data is not drawn.
			continue
		}
		g := &bitmapGlyph{format: loc.format}
		data := ebdt[loc.start:min(loc.end, int64(len(ebdt)))]
		if !g.setMetrics(data, int(loc.gid), ranges) {
			if unknown++; unknown <= maxBitmapWarnings {
				logging.Warnf(logger, "Unknown bitmap metrics in %q for glyph: %d", family, loc.gid)
			}
			continue
		}
		if !decodable(g.format) {
			if unsupported++; unsupported <= maxBitmapWarnings {
				logging.Warnf(logger, "Unsupported bitmap glyph format in %q: %d", family, g.format)
			}
		}
		// A glyph that several subtables give keeps its place and takes
		// the data of the last.
		if _, seen := strike.glyphs[loc.gid]; !seen {
			strike.order = append(strike.order, loc.gid)
		}
		strike.glyphs[loc.gid] = g
	}
	return strike, nil
}

// setMetrics reads the metrics of the glyph from its data, or from the
// index subtable for the formats that have none, and keeps the image data.
func (g *bitmapGlyph) setMetrics(data []byte, gid int, ranges []indexRange) bool {
	switch g.format {
	case 5:
		g.data = data
		for _, r := range ranges {
			if int(r.first) <= gid && gid <= int(r.last) {
				if r.metrics == nil {
					continue
				}
				g.height, g.width = r.metrics.height, r.metrics.width
				g.advance = r.metrics.width
				g.x, g.y = r.metrics.bearingX, r.metrics.bearingY-r.metrics.height
				g.stride = (g.width + 7) / 8
				return true
			}
		}
		return false
	default:
		start := 8
		if g.format == 1 || g.format == 2 || g.format == 8 {
			start = 5
		}
		if len(data) < 5 {
			return false
		}
		g.height, g.width = int(data[0]), int(data[1])
		g.x = int(int8(data[2]))
		g.y = int(int8(data[3])) - g.height
		g.advance = int(data[4])
		g.stride = (g.width + 7) / 8
		if start > len(data) {
			start = len(data)
		}
		g.data = data[start:]
		return true
	}
}

// location is where the data of a glyph is in EBDT.
type location struct {
	gid        uint16
	format     int
	start, end int64
}

// readLocations returns the data location of every glyph of the first strike
// of EBLC, in the order of its index subtables, and the glyph ranges of those
// subtables.
func readLocations(eblc []byte) ([]location, []indexRange, error) {
	numSizes, ok := u32(eblc, 4)
	if !ok || numSizes < 1 {
		return nil, nil, errNoBitmaps
	}
	// The BitmapSize record of the first strike.
	arrayOffset, ok1 := u32(eblc, bitmapHeaderSize)
	count, ok2 := u32(eblc, bitmapHeaderSize+8)
	if !ok1 || !ok2 {
		return nil, nil, errNoBitmaps
	}
	// Each entry of the subtable array takes 8 bytes.
	count = min(count, max(len(eblc)-arrayOffset, 0)/8)

	var locs []location
	var ranges []indexRange
	for i := 0; i < count && len(locs) < maxBitmapEntries; i++ {
		entry := arrayOffset + i*8
		first, _ := u16(eblc, entry)
		last, _ := u16(eblc, entry+2)
		offset, _ := u32(eblc, entry+4)
		if first > last {
			continue
		}
		table := arrayOffset + offset
		subLocs, metrics, ok := readIndexSubtable(eblc, table, first, last, maxBitmapEntries-len(locs))
		if !ok {
			continue
		}
		ranges = append(ranges, indexRange{first: uint16(first), last: uint16(last), metrics: metrics})
		locs = append(locs, subLocs...)
	}
	return locs, ranges, nil
}

// readIndexSubtable reads the glyph locations of the index subtable at table
// (EBLC, "Index subtables"). budget is how many locations may be returned.
func readIndexSubtable(eblc []byte, table, first, last, budget int) (out []location, metrics *glyphMetrics, ok bool) {
	format, ok1 := u16(eblc, table)
	imageFormat, ok2 := u16(eblc, table+2)
	base, ok3 := u32(eblc, table+4)
	if !ok1 || !ok2 || !ok3 {
		return nil, nil, false
	}
	body := table + 8
	n := last - first + 1
	add := func(gid int, start, end int64) {
		if len(out) < budget {
			out = append(out, location{gid: uint16(gid), format: imageFormat, start: start, end: end})
		}
	}

	switch format {
	case 1, 3:
		size := 4
		if format == 3 {
			size = 2
		}
		if (len(eblc)-body)/size < n+1 {
			return nil, nil, false
		}
		read := func(i int) int {
			if size == 4 {
				v, _ := u32(eblc, body+i*4)
				return v
			}
			v, _ := u16(eblc, body+i*2)
			return v
		}
		for i := 0; i < n && len(out) < budget; i++ {
			add(first+i, int64(base)+int64(read(i)), int64(base)+int64(read(i+1)))
		}
	case 2:
		imageSize, ok := u32(eblc, body)
		m, ok2 := readBigMetrics(eblc, body+4)
		if !ok || !ok2 {
			return nil, nil, false
		}
		metrics = m
		for i := 0; i < n && len(out) < budget; i++ {
			add(first+i, int64(base)+int64(imageSize)*int64(i), int64(base)+int64(imageSize)*int64(i+1))
		}
	case 4:
		num, ok := u32(eblc, body)
		if !ok || num < 0 || (len(eblc)-body-4)/4 < num+1 {
			return nil, nil, false
		}
		for i := 0; i < num && len(out) < budget; i++ {
			gid, _ := u16(eblc, body+4+i*4)
			start, _ := u16(eblc, body+4+i*4+2)
			end, _ := u16(eblc, body+4+(i+1)*4+2)
			add(gid, int64(base)+int64(start), int64(base)+int64(end))
		}
	case 5:
		imageSize, ok := u32(eblc, body)
		m, ok2 := readBigMetrics(eblc, body+4)
		num, ok3 := u32(eblc, body+12)
		if !ok || !ok2 || !ok3 || (len(eblc)-body-16)/2 < num {
			return nil, nil, false
		}
		metrics = m
		for i := 0; i < num && len(out) < budget; i++ {
			gid, _ := u16(eblc, body+16+i*2)
			add(gid, int64(base)+int64(imageSize)*int64(i), int64(base)+int64(imageSize)*int64(i+1))
		}
	default:
		return nil, nil, false
	}
	return out, metrics, true
}

func readBigMetrics(b []byte, off int) (*glyphMetrics, bool) {
	if off < 0 || off+8 > len(b) {
		return nil, false
	}
	return &glyphMetrics{
		height:   int(b[off]),
		width:    int(b[off+1]),
		bearingX: int(int8(b[off+2])),
		bearingY: int(int8(b[off+3])),
		advance:  int(b[off+4]),
	}, true
}

// decodable reports whether the pixels of glyphs of an image format can be
// read: the monochrome formats and the composite ones.
func decodable(format int) bool {
	switch format {
	case 1, 2, 5, 6, 7, 8, 9:
		return true
	}
	return false
}

// bitmap returns the image of the glyph, height rows of stride bytes with
// the most significant bit of a byte first. It returns nil for a composite
// glyph, which has no image of its own, and an empty image for a glyph
// without pixels. Glyphs of formats that cannot be read are blank.
func (g *bitmapGlyph) bitmap() []byte {
	switch {
	case g.width == 0 || g.height == 0 || len(g.data) == 0:
		return []byte{}
	case g.format == 1 || g.format == 6:
		return fitRows(g.data, g.height*g.stride)
	case g.format == 2 || g.format == 5 || g.format == 7:
		// Rows follow each other without padding: pad them to whole bytes.
		out := make([]byte, g.height*g.stride)
		for row := 0; row < g.height; row++ {
			for col := 0; col < g.width; col++ {
				bit := row*g.width + col
				if bit/8 >= len(g.data) {
					return out
				}
				if g.data[bit/8]&(0x80>>(bit%8)) != 0 {
					out[row*g.stride+col/8] |= 0x80 >> (col % 8)
				}
			}
		}
		return out
	case g.format == 8 || g.format == 9:
		return nil
	}
	return make([]byte, g.height*g.stride)
}

// fitRows returns b cut or padded with zeros to n bytes.
func fitRows(b []byte, n int) []byte {
	if len(b) >= n {
		return b[:n]
	}
	return append(append(make([]byte, 0, n), b...), make([]byte, n-len(b))...)
}

// component is a part of a composite glyph.
type component struct {
	gid  uint16
	x, y int
}

// components returns the parts of a composite glyph. The count is limited to
// what the data holds.
func (g *bitmapGlyph) components() []component {
	i := 1
	if g.format == 9 {
		i = 0
	}
	n, ok := u16(g.data, i)
	if !ok {
		return nil
	}
	n = min(n, max(len(g.data)-(i+2), 0)/4)
	out := make([]component, n)
	for j := range out {
		at := i + 2 + j*4
		gid, _ := u16(g.data, at)
		out[j] = component{gid: uint16(gid), x: int(int8(g.data[at+2])), y: int(int8(g.data[at+3]))}
	}
	return out
}

// compose draws the components of a composite glyph, that are not composite
// themselves, on a blank image of the glyph. A component is placed with its
// top left corner x pixels to the right and y rows below the top left corner
// of the image, and cut where it falls outside. Components that cannot be
// drawn are warned about with the name of the family.
func (s *bitmapStrike) compose(g *bitmapGlyph, family string) []byte {
	out := make([]byte, g.height*g.stride)
	if s.spent >= composeBudget {
		return out
	}
	decoded := map[uint16][]byte{}
	warned := map[uint16]bool{}
	components := g.components()
	for _, c := range components[:min(len(components), maxComponents)] {
		sub, ok := s.glyphs[c.gid]
		if !ok {
			if !warned[c.gid] {
				warned[c.gid] = true
				logging.Warnf(s.log, "Unknown subglyph in %q: %d", family, c.gid)
			}
			continue
		}
		pixels, ok := decoded[c.gid]
		if !ok {
			pixels = sub.bitmap()
			decoded[c.gid] = pixels
		}
		if pixels == nil {
			if !warned[c.gid] {
				warned[c.gid] = true
				logging.Warnf(s.log, "Unsupported subglyph in subglyph in %q: %d", family, c.gid)
			}
			continue
		}
		for row := 0; row < sub.height; row++ {
			y := c.y + row
			if y < 0 || y >= g.height {
				continue
			}
			if s.spent+sub.stride*8 > composeBudget {
				if s.spent < composeBudget {
					logging.Warnf(s.log, "Too many components in composite glyphs of %q, the rest are not drawn", family)
				}
				s.spent = composeBudget
				return out
			}
			s.spent += sub.stride * 8
			for col := 0; col < sub.stride*8; col++ {
				at := row*sub.stride + col/8
				if at >= len(pixels) || pixels[at]&(0x80>>(col%8)) == 0 {
					continue
				}
				x := c.x + col
				if x < 0 || x >= g.stride*8 {
					continue
				}
				out[y*g.stride+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	return out
}
