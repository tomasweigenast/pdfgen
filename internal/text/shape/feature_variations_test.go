package shape

import (
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestFeatureVariations(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := loadFace(t, testutil.ResourcePath(t, "roboto-flex/RobotoFlex-Subset.ttf"))
		const text = "AVATAR Wave Toffee"
		const size = 16
		// HarfBuzz 15.2 with --no-glyph-names and --font-size=16384.
		// The ff ligature is shared by all instances. Only the dollar sign
		// has a replacement lookup in this subset's FeatureVariations table.
		glyphIDs := []uint32{3, 6, 3, 5, 3, 4, 1, 7, 8, 12, 9, 1, 5, 11, 13, 9, 9}
		clusters := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 16, 17}
		for _, tc := range []struct {
			name          string
			width, weight float32
			advances      []int32
			dollar        Glyph
		}{
			{
				name: "narrow light", width: 75, weight: 300,
				advances: []int32{9472, 9272, 8749, 8352, 9704, 9416, 4000, 13563, 8336, 7088, 8216, 3701, 8067, 8888, 9160, 8216, 8216},
				dollar:   Glyph{ID: 14, XAdvance: 8440},
			},
			{
				name: "default", width: 100, weight: 400,
				advances: []int32{9544, 9480, 9208, 8776, 10240, 10000, 4000, 14232, 8728, 7432, 8704, 3680, 8208, 9296, 9408, 8704, 8704},
				dollar:   Glyph{ID: 2, XAdvance: 8192},
			},
			{
				name: "wide bold", width: 125, weight: 700,
				advances: []int32{11498, 11346, 10450, 9693, 11528, 11112, 4024, 16012, 10100, 8796, 9960, 3692, 9521, 10632, 11134, 9960, 9960},
				dollar:   Glyph{ID: 14, XAdvance: 9992},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				instance := face.Instance([]font.Variation{
					{Tag: opentype.MustNewTag("wdth"), Value: tc.width},
					{Tag: opentype.MustNewTag("wght"), Value: tc.weight},
				})
				want := make([]Glyph, len(glyphIDs))
				for i, id := range glyphIDs {
					want[i] = Glyph{ID: id, Cluster: int32(clusters[i]), XAdvance: tc.advances[i]}
				}
				if got := shapeText(s, instance, size, text); !slices.Equal(got, want) {
					t.Errorf("shaping %q\n got %v\nwant %v", text, got, want)
				}
				if got := shapeText(s, instance, size, "$"); !slices.Equal(got, []Glyph{tc.dollar}) {
					t.Errorf("shaping dollar sign: got %v, want %v", got, tc.dollar)
				}
			})
		}
	})
}
