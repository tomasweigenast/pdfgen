package fonts

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

// ColorTables are the kinds of color glyph data a face carries.
type ColorTables struct {
	// PNG is set for faces with PNG bitmaps: CBDT with CBLC, or sbix.
	PNG bool
	// SVG is set for faces with an SVG table.
	SVG bool
	// COLR is set for faces with a COLR table.
	COLR bool
}

// Any reports whether the face has color glyph data of any kind.
func (c ColorTables) Any() bool { return c.PNG || c.SVG || c.COLR }

// Color returns the color glyph tables of the face. Such faces are drawn from
// their images, so their outlines are not used.
func (f *Face) Color() ColorTables { return f.color }

func colorTables(ld *opentype.Loader) ColorTables {
	has := ld.HasTable
	tag := opentype.MustNewTag
	return ColorTables{
		PNG:  (has(tag("CBDT")) && has(tag("CBLC"))) || has(tag("sbix")),
		SVG:  has(tag("SVG ")),
		COLR: colrData(ld),
	}
}

var colrTag = opentype.MustNewTag("COLR")

// colrData reports whether the face has a COLR table with color glyphs,
// within the limits checked by colrSane.
func colrData(ld *opentype.Loader) bool {
	raw, err := ld.RawTable(colrTag)
	return err == nil && hasCOLRData(raw) && colrSane(raw)
}

// GlyphPNG returns the PNG image of glyph gid from the largest bitmap strike
// of the face, with its size in pixels.
func (f *Face) GlyphPNG(gid uint16) (data []byte, width, height int, ok bool) {
	if !f.color.PNG {
		return nil, 0, 0, false
	}
	bitmap, ok := f.GoText.GlyphDataBitmap(font.GID(gid))
	// GlyphDataBitmap copies the payload before returning it.
	runtime.KeepAlive(f)
	if !ok || bitmap.Format != font.PNG || len(bitmap.Data) == 0 {
		return nil, 0, 0, false
	}
	return bitmap.Data, bitmap.Width, bitmap.Height, true
}

// GlyphSVG returns the SVG document of glyph gid as a standalone image. The
// document is the one of the font, made to draw just that glyph: when its
// root is not the glyph, the content is moved to a defs element and the
// glyph is used from there, and a document without a viewBox gets the em
// square, which starts at the origin of the glyph and goes down and to the
// right.
func (f *Face) GlyphSVG(gid uint16) ([]byte, bool) {
	if !f.color.SVG {
		return nil, false
	}
	g, ok := f.GoText.GlyphDataSVG(font.GID(gid))
	if !ok || len(g.Source) == 0 {
		return nil, false
	}
	return glyphDocument(g.Source, gid, f.GoText.Upem())
}

// glyphDocument rewrites src as described by [Face.GlyphSVG].
func glyphDocument(src []byte, gid uint16, upem uint16) ([]byte, bool) {
	dec := xml.NewDecoder(bytes.NewReader(src))
	var (
		depth                   int
		startEnd, endBegin      int64
		startBegin              int64
		hasViewBox, rootIsGlyph bool
		rootClosed              bool
	)
	glyphID := "glyph" + strconv.Itoa(int(gid))
	for !rootClosed {
		before := dec.InputOffset()
		tok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				startBegin, startEnd = before, dec.InputOffset()
				for _, a := range t.Attr {
					switch {
					case a.Name.Space == "" && a.Name.Local == "viewBox":
						hasViewBox = true
					case a.Name.Space == "" && a.Name.Local == "id":
						rootIsGlyph = a.Value == glyphID
					}
				}
			}
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				endBegin = before
				rootClosed = true
			}
		}
	}
	open := string(src[startBegin:startEnd])
	selfClosing := strings.HasSuffix(open, "/>")
	name := open[1:]
	if i := strings.IndexAny(name, " \t\r\n/>"); i >= 0 {
		name = name[:i]
	}
	prefix := ""
	if i := strings.IndexByte(name, ':'); i >= 0 {
		prefix = name[:i+1]
	}
	open = strings.TrimSuffix(strings.TrimSuffix(open, ">"), "/")
	if !hasViewBox {
		open += fmt.Sprintf(` viewBox="0 0 %d %d"`, upem, upem)
	}
	open += ">"

	var inner string
	if !selfClosing {
		inner = string(src[startEnd:endBegin])
	}
	if !rootIsGlyph {
		inner = "<" + prefix + "defs>" + inner + "</" + prefix + "defs><" + prefix + `use href="#` + glyphID + `"/>`
	}
	return []byte(open + inner + "</" + name + ">"), true
}
