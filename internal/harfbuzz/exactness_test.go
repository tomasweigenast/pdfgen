//go:build cgo

package harfbuzz

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

type goldenRun struct {
	Name, Font, SHA256, Text, Script, Direction, Language string
	Offset, Length                                        int
	Scale                                                 int32
	Flags                                                 BufferFlags
	Coords                                                []int32
	Features                                              []goldenFeature
	Glyphs                                                [][6]int
}

type goldenFeature struct {
	Tag   string
	Value uint32
}

// The expectations were generated with hb-shape 15.2.0, selecting its ot
// shaper, UTF-8 clusters, cluster level 1, and the recorded scale and features.
// The spike corpus's fonts are represented by small fixture subsets where
// possible. System font expectations are tied to the recorded font revision.
func TestShapeExactness(t *testing.T) {
	var corpus []goldenRun
	if err := json.Unmarshal(readFixture(t, "testdata/shape.json"), &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus) == 0 {
		t.Fatal("empty corpus")
	}
	shaper := openTestShaper(t)
	directions := map[string]Direction{"ltr": LTR, "rtl": RTL, "ttb": TTB, "btt": BTT}
	for _, tc := range corpus {
		t.Run(tc.Name, func(t *testing.T) {
			data, err := os.ReadFile(tc.Font)
			if tc.SHA256 != "" && os.IsNotExist(err) {
				t.Skipf("system font unavailable: %s", tc.Font)
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.SHA256 != "" && fmt.Sprintf("%x", sha256.Sum256(data)) != tc.SHA256 {
				t.Skipf("system font revision differs: %s", tc.Font)
			}
			face := openTestFace(t, data, 0)
			font, err := NewFont(face, tc.Scale, tc.Scale, tc.Coords)
			if err != nil {
				t.Fatal(err)
			}
			defer font.Close()
			features := make([]Feature, len(tc.Features))
			for i, feature := range tc.Features {
				features[i] = Feature{Tag: Tag(feature.Tag), Value: feature.Value, End: GlobalEnd}
			}
			want := make([]Glyph, len(tc.Glyphs))
			for i, v := range tc.Glyphs {
				want[i] = Glyph{uint32(v[0]), uint32(v[1]), int32(v[2]), int32(v[3]), int32(v[4]), int32(v[5]), 0}
			}
			run := Run{
				Text: tc.Text, Offset: tc.Offset, Length: tc.Length, Direction: directions[tc.Direction],
				Script: Tag(tc.Script), Language: tc.Language, Features: features,
				Flags: tc.Flags, ClusterLevel: MonotoneCharacters,
			}
			dst := make([]Glyph, len(want))
			var counts [1]int
			if n, err := shaper.Shape(font, []Run{run}, dst, counts[:]); err != nil || n != len(want) || counts[0] != n {
				t.Fatalf("Shape = (%d, %v), count %d, want %d glyphs", n, err, counts[0], len(want))
			}
			for i := range dst {
				dst[i].Flags = 0 // the flags are checked in internal/text/shape
			}
			if !slices.Equal(dst, want) {
				for i := range want {
					if dst[i] != want[i] {
						t.Errorf("glyph %d = %+v, want %+v", i, dst[i], want[i])
					}
				}
			}
		})
	}
}
