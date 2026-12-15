package stream_test

import (
	"os"
	"strings"
	"testing"
	"unsafe"

	pdffonts "github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

// The image of a PNG color glyph is read from the font once per document:
// a line of thousands of the same glyph held a copy of it for each, so a
// line of a few hundred kilobytes of emoji held gigabytes.
func TestPNGGlyphsAreSharedAcrossOccurrences(t *testing.T) {
	for _, font := range []string{"testemoji-sbix.ttf", "testemoji-cbdt.ttf"} {
		t.Run(font, func(t *testing.T) {
			fc := fonts.NewFontConfiguration(fonts.WithoutSystemFonts())
			rule := fonts.FontFaceRule{Family: "emoji", Src: []fonts.Source{{Value: font}}}
			fetch := func(name string) ([]byte, error) { return os.ReadFile(testutil.ResourcePath(t, name)) }
			if err := fc.AddFontFace(rule, fetch); err != nil {
				t.Fatal(err)
			}
			text := strings.Repeat("E", 50)
			lay := linebreak.NewLayout(linebreak.NewContextShaper(fc, shape.GoText{}), text, linebreak.NewStyle(4, "emoji"), nil, 0)
			res := stream.NewResources(nil)
			res.Fonts = pdffonts.NewRegistry(false)
			s := stream.New(res, stream.Options{})
			// Two pages of the document share the images.
			other := stream.New(res, stream.Options{})
			var emojis []stream.Emoji
			for _, page := range []*stream.Stream{s, other} {
				page.BeginText()
				page.ShowLine(lay.FirstLine(), lay.Text)
				page.EndText()
				emojis = append(emojis, page.TakeEmojis()...)
			}
			if len(emojis) != 100 {
				t.Fatalf("%d color glyphs, want 100", len(emojis))
			}
			first := unsafe.SliceData(emojis[0].PNG)
			for i, e := range emojis {
				if len(e.PNG) == 0 || unsafe.SliceData(e.PNG) != first {
					t.Fatalf("glyph %d has its own copy of the image", i)
				}
			}
		})
	}
}
