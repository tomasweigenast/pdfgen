package shape

import (
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

// TestGPOSFeatureVariations covers the GPOS half of the shared FeatureVariations
// selector, next to the GSUB half of TestFeatureVariations.
//
// testdata/gpos-featurevar.ttf is the Roboto Flex subset with a GPOS 1.1
// table whose FeatureVariations substitute lookups of the kern feature:
// wght >= 700 adds a single adjustment that moves and widens A and V, and
// opsz >= 79 adds one that narrows A. The first matching record wins, so
// wght decides when both match. testdata/build_gpos_featurevar.py builds it
// with fontTools.
//
// The glyphs are what HarfBuzz 15.2 gives (the HarfBuzz shaper of a cgo
// build), at a size of 16 px.
func TestGPOSFeatureVariations(t *testing.T) {
	const text = "AVATAR"
	g := func(id uint32, cluster int32, advance, xOffset int32) Glyph {
		return Glyph{ID: id, Cluster: cluster, XAdvance: advance, XOffset: xOffset}
	}
	cases := []struct {
		name       string
		opsz, wght float32
		want       []Glyph
	}{
		{
			name: "default: the kern lookup only", opsz: 14, wght: 400,
			want: []Glyph{g(3, 0, 9544, 0), g(6, 1, 9480, 0), g(3, 2, 9208, 0), g(5, 3, 8776, 0), g(3, 4, 10240, 0), g(4, 5, 10000, 0)},
		},
		{
			name: "wght at the start of its region", opsz: 14, wght: 700,
			want: []Glyph{g(3, 0, 14724, 1600), g(6, 1, 8140, -800), g(3, 2, 14076, 1600), g(5, 3, 9136, 0), g(3, 4, 15072, 1600), g(4, 5, 10480, 0)},
		},
		{
			name: "opsz region", opsz: 100, wght: 400,
			want: []Glyph{g(3, 0, 4633, 0), g(6, 1, 7749, 0), g(3, 2, 4382, 0), g(5, 3, 7205, 0), g(3, 4, 4968, 0), g(4, 5, 7728, 0)},
		},
		{
			name: "both regions: the first record wins", opsz: 144, wght: 700,
			want: []Glyph{g(3, 0, 13480, 1600), g(6, 1, 6648, -800), g(3, 2, 13292, 1600), g(5, 3, 8264, 0), g(3, 4, 14120, 1600), g(4, 5, 9384, 0)},
		},
	}
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := loadFace(t, "testdata/gpos-featurevar.ttf")
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				instance := face.Instance([]font.Variation{
					{Tag: opentype.MustNewTag("opsz"), Value: tc.opsz},
					{Tag: opentype.MustNewTag("wght"), Value: tc.wght},
				})
				if got := shapeText(s, instance, 16, text); !slices.Equal(got, tc.want) {
					t.Errorf("shaping %q\n got %v\nwant %v", text, got, tc.want)
				}
			})
		}
	})
}
