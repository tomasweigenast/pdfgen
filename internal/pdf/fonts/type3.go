package fonts

import (
	"bytes"
	"fmt"
	"runtime"
	"strconv"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// maxBitmapCode is the highest character code of a bitmap font, whose text
// is shown with one byte per glyph.
const maxBitmapCode = 255

// Bitmap reports whether the font has bitmap glyphs only. It is written as a
// Type 3 font whose glyphs are one-bit images, and its text is shown at font
// size 1 with one-byte codes, the glyph indices.
func (f *Font) Bitmap() bool { return f.bitmap }

// bitmapDictionary returns the Type 3 font dictionary of a bitmap font.
// Character codes are glyph indices: those of the glyphs used, or the first
// 256 glyphs of a full font. The pixels are those of the first strike of the
// font, drawn one unit per pixel.
func (f *Font) bitmapDictionary(pdf *writer.PDF, full bool, o BuildOptions) *writer.Dict {
	widths, text := f.tables(full)
	compress := o.Compress

	toUnicode := pdf.Add(&writer.Stream{Data: toUnicodeCMap(text), Compress: &compress})

	var chars [maxBitmapCode + 1]bool
	first, last := 0, maxBitmapCode
	if full {
		for i := range chars {
			chars[i] = true
		}
	} else {
		first, last = -1, 0
		for _, code := range sortedKeys(text) {
			if code > maxBitmapCode {
				continue
			}
			chars[code] = true
			if first < 0 {
				first = int(code)
			}
			last = int(code)
		}
		first = max(first, 0)
	}

	if f.usesCodesAbove(maxBitmapCode) {
		logging.Warnf(f.log, "Too many glyphs used from %q, glyphs beyond the 256th are shown as .notdef", f.Family)
	}

	var differences writer.Array
	for _, code := range sortedKeys(widths) {
		if code > maxBitmapCode {
			break
		}
		if !chars[code] {
			continue
		}
		if code == 0 || !chars[code-1] || !has(widths, code-1) {
			differences = append(differences, writer.Int(code))
		}
		differences = append(differences, writer.Name(strconv.Itoa(int(code))))
	}

	advances := make(writer.Array, last-first+1)
	for i := range advances {
		advances[i] = writer.Int(0)
	}
	charProcs := writer.NewDict()
	face := f.Face
	strike, err := readBitmapStrike(f.log, face.Raw, face.Index, f.Family)
	runtime.KeepAlive(face)
	if err != nil {
		logging.Warnf(f.log, "Unable to read the bitmaps of %q: %v", f.Family, err)
		strike = &bitmapStrike{}
	}
	for _, gid := range strike.order {
		if gid > maxBitmapCode || !chars[gid] {
			continue
		}
		g := strike.glyphs[gid]
		advances[int(gid)-first] = writer.Int(g.advance)

		bitmap := g.bitmap()
		if bitmap == nil {
			bitmap = strike.compose(g, f.Family)
		}
		var proc bytes.Buffer
		fmt.Fprintf(&proc, "0 0 d0\n%d 0 0 %d %d %d cm\nBI\n/IM true\n/W\n%d\n/H\n%d\n/BPC 1\n/D [1 0]\nID\n",
			g.width, g.height, g.x, g.y, g.width, g.height)
		proc.Write(bitmap)
		proc.WriteString("\nEI")
		charProcs.Set(writer.Name(strconv.Itoa(int(gid))), pdf.Add(&writer.Stream{Data: proc.Bytes(), Compress: &compress}))
	}
	charProcsRef := pdf.Add(charProcs)

	return writer.NewDict(
		"Type", writer.Name("Font"),
		"Subtype", writer.Name("Type3"),
		"BaseFont", writer.Name(f.name),
		"ToUnicode", toUnicode,
		"FontBBox", writer.Array{writer.Int(0), writer.Int(0), writer.Int(1), writer.Int(1)},
		"FontMatrix", writer.Array{writer.Int(1), writer.Int(0), writer.Int(0), writer.Int(1), writer.Int(0), writer.Int(0)},
		"FirstChar", first,
		"LastChar", last,
		"Encoding", writer.NewDict(
			"Type", writer.Name("Encoding"),
			"Differences", differences,
		),
		"Widths", advances,
		"CharProcs", charProcsRef,
	)
}

func has(m map[uint16]float64, k uint16) bool {
	_, ok := m[k]
	return ok
}

// usesCodesAbove reports whether text was shown with a code above max.
func (f *Font) usesCodesAbove(max uint16) bool {
	for code := range f.widths {
		if code > max {
			return true
		}
	}
	for code := range f.text {
		if code > max {
			return true
		}
	}
	return false
}
