package shape

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/language"
)

// khmerSangam is a Khmer font with a morx table whose state machine deletes
// glyphs after inserting others, so the glyph buffer grows during
// substitution and then shrinks again.
const khmerSangam = "/System/Library/Fonts/Supplemental/Khmer Sangam MN.ttf"

// khmerSangamSHA256 fingerprints the build of the font the expected glyph
// identifiers below were taken from. Other builds renumber glyphs, so the
// test skips on them instead of failing.
const khmerSangamSHA256 = "6f569e63e469f45100b7de715d749753586a2401d79c3f1ae85048ac9b52a008"

// requireKhmerSangamBuild skips unless the installed font is the build the
// expected glyphs belong to.
func requireKhmerSangamBuild(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile(khmerSangam)
	if err != nil {
		t.Skipf("%s is not readable: %v", khmerSangam, err)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != khmerSangamSHA256 {
		t.Skipf("%s is another build (SHA-256 %s); the expected glyph IDs belong to %s", khmerSangam, got, khmerSangamSHA256)
	}
}

type idCluster struct {
	ID      uint32
	Cluster int
}

// TestKhmerMorxDeletedGlyphs checks that a morx font that inserts and then
// deletes glyphs shapes without crashing and gives the glyphs and clusters
// of HarfBuzz (hb-shape --script=khmr --language=km --utf8-clusters
// --cluster-level=1 --font-size=16384 --bot --eot).
func TestKhmerMorxDeletedGlyphs(t *testing.T) {
	requireKhmerSangamBuild(t)
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := systemFace(t, khmerSangam)
		cases := []struct {
			text string
			want []idCluster
		}{
			{
				text: "ពិភពលោក",
				want: []idCluster{{136, 0}, {169, 3}, {137, 6}, {136, 9}, {367, 12}, {307, 12}, {114, 18}},
			},
			{
				text: "សួស្តី\u200bពិភពលោក ក្រុង",
				want: []idCluster{
					{145, 0}, {175, 3}, {145, 6}, {243, 9}, {170, 15}, {2, 18},
					{136, 21}, {169, 24}, {137, 27}, {136, 30}, {367, 33}, {307, 33}, {114, 39},
					{2, 42}, {254, 43}, {114, 43}, {173, 52}, {118, 55},
				},
			},
		}
		for _, c := range cases {
			t.Run(c.text, func(t *testing.T) {
				runes := []rune(c.text)
				glyphs := s.Shape(Run{
					Text: runes, End: len(runes), Face: face, Size: 16,
					Lang: language.NewLanguage("km"), Script: language.Khmer,
				})
				got := make([]idCluster, len(glyphs))
				for i, g := range glyphs {
					got[i] = idCluster{g.ID, int(g.Cluster)}
				}
				if !slices.Equal(got, c.want) {
					t.Errorf("glyphs differ\n got %v\nwant %v", got, c.want)
				}
			})
		}
	})
}
