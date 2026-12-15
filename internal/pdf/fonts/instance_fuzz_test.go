package fonts

import (
	"os"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts/subset"
	"github.com/tomasweigenast/pdfgen/internal/testutil/heapbudget"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// instanceFuzzFonts are the variable fonts of FuzzFaceInstance: TrueType
// outlines with HVAR and MVAR, CFF2 outlines, and a larger family with many
// axes.
var instanceFuzzFonts = []string{
	"subset/testdata/variable.ttf",
	"subset/testdata/variable.otf",
	"../../../testdata/resources/roboto-flex/RobotoFlex-Subset.ttf",
}

// FuzzFaceInstance instantiates variable fonts at arbitrary coordinates,
// including ones outside the axes, not a number and for tags the font does
// not have. The instance must not panic, shape glyphs, and embed as either
// an error or a font program that parses back.
func FuzzFaceInstance(f *testing.F) {
	fonts := make([][]byte, len(instanceFuzzFonts))
	for i, name := range instanceFuzzFonts {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatalf("read font seed %q: %v", name, err)
		}
		fonts[i] = data
		f.Add(byte(i), float32(400), float32(100), float32(0), float32(14), byte(0))
		f.Add(byte(i), float32(700), float32(75), float32(-12), float32(144), byte(1))
		f.Add(byte(i), float32(5000), float32(-3), float32(1e30), float32(0), byte(2))
	}
	f.Fuzz(func(t *testing.T, sel byte, a, b, c, d float32, extra byte) {
		defer heapbudget.Watch(t, heapbudget.FuzzLimit)()
		data := fonts[int(sel)%len(fonts)]
		base, err := textfonts.NewFace(data, 0)
		if err != nil {
			t.Fatalf("seed font does not load: %v", err)
		}
		values := []float32{a, b, c, d}
		var vars []font.Variation
		for i, axis := range base.Axes() {
			vars = append(vars, font.Variation{Tag: axis.Tag, Value: values[i%len(values)]})
		}
		if extra&1 != 0 {
			// A tag the font does not have.
			vars = append(vars, font.Variation{Tag: opentype.MustNewTag("ZZZZ"), Value: a})
		}
		if extra&2 != 0 && len(vars) > 1 {
			vars = vars[:len(vars)-1]
		}
		inst := base.Instance(vars)
		for g := font.GID(0); g < 8; g++ {
			inst.GoText.HorizontalAdvance(g)
			inst.GoText.GlyphExtents(g)
		}
		inst.Metrics(16)

		r := NewRegistry(extra&4 != 0)
		r.Logger = discardLogger
		pf := r.Add(inst)
		for g := uint16(1); g < 6; g++ {
			pf.LogicalWidth(pf.CID(g), 16)
		}
		prog, err := pf.Program(BuildOptions{PDFVersion: "1.7"})
		if err != nil {
			return
		}
		// A program that was written parses back, with glyphs when the
		// source declares them.
		if len(prog) == 0 {
			t.Fatalf("variations %v: empty font program without an error", vars)
		}
		parsed, err := subset.Parse(prog, 0)
		if err != nil {
			t.Fatalf("variations %v: the font program does not parse back: %v", vars, err)
		}
		if pf.glyphCount > 0 && parsed.NumGlyphs() == 0 {
			t.Fatalf("variations %v: the font program has no glyphs, the font declares %d", vars, pf.glyphCount)
		}
	})
}
