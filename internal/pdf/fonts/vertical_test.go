package fonts

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

func verticalRegistry(t *testing.T, full bool) (*Registry, *Font) {
	t.Helper()
	data, err := os.ReadFile(testutil.ResourcePath(t, "vertical/vertcff.otf"))
	if err != nil {
		t.Fatal(err)
	}
	face, err := textfonts.NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRegistry(full)
	return r, r.Add(face)
}

func buildFonts(t *testing.T, r *Registry) string {
	t.Helper()
	pdf := writer.New()
	dict, err := r.Build(pdf, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pdf.Add(dict)
	var out bytes.Buffer
	if err := pdf.Write(&out, writer.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// The metrics of vertical writing are recorded per code: the advance, and
// the position vector of the vertical origin in thousandths of an em.
func TestVerticalAdvanceRecordsMetrics(t *testing.T) {
	_, f := verticalRegistry(t, false)
	// The vertical comma of vertcff.otf: glyph 12, one em high, origin
	// (500, 930) from VORG.
	cid := f.CID(12)
	if got := f.VerticalAdvance(cid, 40); got != 1000 {
		t.Errorf("advance = %v, want 1000", got)
	}
	if vx, vy := f.VerticalOrigin(cid); vx != 500 || vy != 930 {
		t.Errorf("origin = (%v, %v), want (500, 930)", vx, vy)
	}
	// A, 800 units high.
	if got := f.VerticalAdvance(f.CID(2), 40); got != 800 {
		t.Errorf("advance of A = %v, want 800", got)
	}
}

// A font shown in vertical writing gets W2 and DW2 in its CIDFont and a
// second Type0 font with the Identity-V encoding, which shares it.
func TestVerticalFontDictionaries(t *testing.T) {
	r, f := verticalRegistry(t, false)
	horizontal := f.CID(5)
	f.SetText(horizontal, "あ")
	vertical := f.CID(12)
	f.SetText(vertical, "、")
	f.VerticalAdvance(vertical, 40)
	f.VerticalAdvance(f.CID(2), 40)
	got := buildFonts(t, r)
	for _, want := range []string{
		"/" + f.Hash + " ",
		"/" + f.VerticalName() + " ",
		"/Encoding /Identity-H",
		"/Encoding /Identity-V",
		"/DW2 [880 -1000]",
		"/W2 [2 [-1000 500 930 -800 300 880]]",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("fonts lack %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "/Subtype /CIDFontType0"); n != 1 {
		t.Errorf("%d CIDFonts, want one shared by both encodings", n)
	}
}

// Fonts only shown horizontally are written as before.
func TestHorizontalFontHasNoVerticalMetrics(t *testing.T) {
	r, f := verticalRegistry(t, false)
	f.SetText(f.CID(5), "あ")
	got := buildFonts(t, r)
	for _, unwanted := range []string{"/W2", "/DW2", "Identity-V", "/" + f.VerticalName()} {
		if strings.Contains(got, unwanted) {
			t.Errorf("fonts have %q", unwanted)
		}
	}
}

// A whole font with missing characters has an encoding that sends them to
// .notdef; the vertical one has WMode 1.
func TestVerticalNotdefEncoding(t *testing.T) {
	r, f := verticalRegistry(t, true)
	cid := f.CID(12)
	f.SetText(cid, "、")
	stand := f.MissingCID('☃', 1000)
	f.SetText(stand, "☃")
	f.VerticalAdvance(stand, 40)
	got := buildFonts(t, r)
	for _, want := range []string{"/CMapName /Identity-Notdef ", "/CMapName /Identity-Notdef-V", "/WMode 1"} {
		if !strings.Contains(got, want) {
			t.Errorf("fonts lack %q", want)
		}
	}
	cmap := string(f.notdefCMap(true))
	for _, want := range []string{"/CMapName /Identity-Notdef-V def", "/WMode 1 def", "<" + hex4(stand) + "> 0"} {
		if !strings.Contains(cmap, want) {
			t.Errorf("vertical encoding lacks %q:\n%s", want, cmap)
		}
	}
	if strings.Contains(string(f.notdefCMap(false)), "WMode") {
		t.Error("horizontal encoding has a WMode")
	}
}
