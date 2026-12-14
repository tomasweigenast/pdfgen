package fonts

import (
	"encoding/binary"
	"runtime"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

var (
	vorgTag = opentype.MustNewTag("VORG")
	vheaTag = opentype.MustNewTag("vhea")
	vmtxTag = opentype.MustNewTag("vmtx")
	glyfTag = opentype.MustNewTag("glyf")
)

// VerticalOrigin returns the vertical origin of glyph gid, in font units:
// the point of the glyph, relative to its horizontal origin, that sits on
// the pen when the glyph is set upright in a vertical line. x is half the
// horizontal advance, which centers the glyph on the line. y is, in order:
//
//   - for CFF and CFF2 outlines, the VORG table;
//   - for TrueType outlines with vertical metrics, the top of the glyph
//     plus its top side bearing (the top phantom point);
//   - the ascender, which hangs the em box of the glyph from the pen like
//     the lines of horizontal text hang from their top.
//
// The shaper consults VORG for every font, as HarfBuzz does, although
// OpenType defines it for CFF outlines only; a TrueType font that has one
// does not get it here. Without vertical metrics, the shaper centers each
// glyph by its own extents, which makes the glyphs of a line jump; the
// ascender keeps their baselines aligned.
func (f *Face) VerticalOrigin(gid uint16) (x, y float32) {
	defer runtime.KeepAlive(f)
	g := f.GoText
	x = g.HorizontalAdvance(font.GID(gid)) / 2
	hasVORG := f.loader.HasTable(vorgTag)
	switch {
	case f.IsCFF && hasVORG:
		_, y = g.GlyphVOrigin(font.GID(gid))
		return x, y
	case !f.IsCFF && g.HasVerticalMetrics() && f.loader.HasTable(glyfTag):
		if !hasVORG {
			_, y = g.GlyphVOrigin(font.GID(gid))
			return x, y
		}
		if top, ok := f.phantomTop(gid); ok {
			return x, top
		}
	}
	ext, _ := g.FontHExtents()
	return x, ext.Ascender
}

// phantomTop returns the top of a TrueType glyph plus its top side bearing,
// read from the tables: the shaper hides it behind a VORG table. Variations
// are left out.
func (f *Face) phantomTop(gid uint16) (float32, bool) {
	ext, ok := f.GoText.GlyphExtents(font.GID(gid))
	if !ok {
		return 0, false
	}
	vhea, err1 := f.loader.RawTable(vheaTag)
	vmtx, err2 := f.loader.RawTable(vmtxTag)
	if err1 != nil || err2 != nil || len(vhea) < 36 {
		return 0, false
	}
	long := int(binary.BigEndian.Uint16(vhea[34:]))
	var at int
	if int(gid) < long {
		at = 4*int(gid) + 2
	} else {
		at = 4*long + 2*(int(gid)-long)
	}
	if long == 0 || at+2 > len(vmtx) {
		return 0, false
	}
	tsb := int16(binary.BigEndian.Uint16(vmtx[at:]))
	return ext.YBearing + float32(tsb), true
}
