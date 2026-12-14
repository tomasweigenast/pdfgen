package shape

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
	"weak"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
	"github.com/tomasweigenast/pdfgen/internal/gotext/language"

	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// hbTestdata is the directory of the fonts and reference data of the
// internal/harfbuzz package.
func hbTestdata(t testing.TB, name string) string {
	t.Helper()
	return filepath.Join(testutil.ModuleRoot(t), "internal", "harfbuzz", "testdata", name)
}

func needHarfBuzz(t testing.TB) {
	t.Helper()
	if !harfbuzz.Available() {
		t.Skip("HarfBuzz needs cgo")
	}
}

type referenceRun struct {
	Name, Font, SHA256, Text, Script, Direction, Language string
	Offset, Length                                        int
	Scale                                                 int32
	Flags                                                 int
	Coords                                                []int32
	Features                                              []struct {
		Tag   string
		Value int
	}
	Glyphs [][6]int
}

// TestHarfBuzzMatchesReferenceCorpus shapes the hb-shape 15.2.0 reference
// corpus of internal/harfbuzz through fonts.Face and Run, and expects the
// same glyphs, with clusters relative to the shaped part of the text.
//
// The corpus flags every run but one as the beginning and end of the text,
// as Run does; that one and the top-to-bottom cases, whose offsets the
// shaper turns into the frame of the line (see the upright tests), are left
// out.
func TestHarfBuzzMatchesReferenceCorpus(t *testing.T) {
	needHarfBuzz(t)
	data, err := os.ReadFile(hbTestdata(t, "shape.json"))
	if err != nil {
		t.Fatal(err)
	}
	var corpus []referenceRun
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	h := NewHarfBuzz(HarfBuzzLimits{})
	compared := 0
	for _, tc := range corpus {
		t.Run(tc.Name, func(t *testing.T) {
			if tc.Flags != 3 || tc.Direction == "ttb" || tc.Direction == "btt" {
				t.Skip("not a Run configuration")
			}
			path := tc.Font
			if !filepath.IsAbs(path) {
				path = filepath.Join(testutil.ModuleRoot(t), "internal", "harfbuzz", filepath.FromSlash(path))
			}
			raw, err := os.ReadFile(path)
			if tc.SHA256 != "" && os.IsNotExist(err) {
				t.Skipf("system font unavailable: %s", tc.Font)
			}
			if err != nil {
				t.Fatal(err)
			}
			if sum := sha256.Sum256(raw); tc.SHA256 != "" && hex.EncodeToString(sum[:]) != tc.SHA256 {
				t.Skipf("system font revision differs: %s", tc.Font)
			}
			face, err := fonts.NewFace(raw, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(tc.Coords) > 0 {
				face = withCoords(face, tc.Coords)
			}
			runes := []rune(tc.Text)
			start := utf8.RuneCountInString(tc.Text[:tc.Offset])
			end := start + utf8.RuneCountInString(tc.Text[tc.Offset:tc.Offset+tc.Length])
			run := Run{
				Text: runes, Start: start, End: end, Face: face, Size: float64(tc.Scale) / fonts.UnitsPerPx,
				Script: language.Script(harfbuzz.Tag(tc.Script)), RTL: tc.Direction == "rtl",
			}
			if tc.Language != "und" {
				run.Lang = language.NewLanguage(tc.Language)
			}
			for _, f := range tc.Features {
				run.Features = append(run.Features, fonts.Feature{Tag: f.Tag, Value: f.Value})
			}
			want := make([]Glyph, len(tc.Glyphs))
			for i, g := range tc.Glyphs {
				want[i] = Glyph{
					ID: uint32(g[0]), Cluster: g[1] - tc.Offset,
					XAdvance: int32(g[2]), YAdvance: int32(g[3]), XOffset: int32(g[4]), YOffset: int32(g[5]),
				}
			}
			got := h.Shape(run)
			if !slices.Equal(got, want) {
				t.Errorf("glyphs differ\n got %v\nwant %v", got, want)
			}
			compared++
		})
	}
	if compared < 30 {
		t.Errorf("compared %d reference runs, want most of the corpus", compared)
	}
}

// withCoords returns face at normalized coordinates, as Instance would give
// it for the matching design coordinates.
func withCoords(face *fonts.Face, coords []int32) *fonts.Face {
	inst := *face
	inst.GoText = font.NewFace(face.GoText.Font)
	c := make([]tables.Coord, len(coords))
	for i, v := range coords {
		c[i] = tables.Coord(v)
	}
	inst.GoText.SetCoords(c)
	inst.ID = face.ID + "@test"
	return &inst
}

// TestHarfBuzzMatchesGoText compares the shapers run by run over Latin and
// Arabic text with context, hyphens, features, sizes and directions, where
// both implement the same reference.
func TestHarfBuzzMatchesGoText(t *testing.T) {
	needHarfBuzz(t)
	h := NewHarfBuzz(HarfBuzzLimits{})
	for i, r := range cacheRuns(t) {
		got, want := h.Shape(r), GoText{}.Shape(r)
		if !slices.Equal(got, want) {
			t.Errorf("run %d (%q %d:%d rtl=%v hyphen=%v size=%v features=%v): got %v, want %v",
				i, string(r.Text), r.Start, r.End, r.RTL, r.Hyphen, r.Size, r.Features, got, want)
		}
	}
}

// Variations given with the run shape like the instance of the face at
// those coordinates, with the coordinates the fonts package gives go-text.
func TestHarfBuzzVariations(t *testing.T) {
	needHarfBuzz(t)
	face := loadFace(t, hbTestdata(t, "inter.ttf"))
	if !face.IsVariable() {
		t.Fatal("inter.ttf is not variable")
	}
	h := NewHarfBuzz(HarfBuzzLimits{})
	runes := []rune("Hello fi ffi AVATAR")
	for _, weight := range []float32{100, 350, 400, 700, 900} {
		vars := []font.Variation{{Tag: opentype.MustNewTag("wght"), Value: weight}}
		withRun := h.Shape(Run{Text: runes, End: len(runes), Face: face, Size: 16, Variations: vars})
		instance := h.Shape(Run{Text: runes, End: len(runes), Face: face.Instance(vars), Size: 16})
		if !slices.Equal(withRun, instance) {
			t.Errorf("wght %v: run variations give %v, the instance %v", weight, withRun, instance)
		}
		goText := GoText{}.Shape(Run{Text: runes, End: len(runes), Face: face, Size: 16, Variations: vars})
		if !slices.Equal(withRun, goText) {
			t.Errorf("wght %v: HarfBuzz gives %v, go-text %v", weight, withRun, goText)
		}
	}
	regular := h.Shape(Run{Text: runes, End: len(runes), Face: face, Size: 16})
	bold := h.Shape(Run{Text: runes, End: len(runes), Face: face, Size: 16,
		Variations: []font.Variation{{Tag: opentype.MustNewTag("wght"), Value: 900}}})
	if slices.Equal(advances(regular), advances(bold)) {
		t.Error("wght 900 has the advances of the default instance")
	}
}

// A run of size zero has no advances, like with go-text, although HarfBuzz
// scales a font of scale zero to its units per em.
func TestHarfBuzzSizeZero(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := testFace(t)
		for _, o := range []Orientation{Horizontal, Upright} {
			runes := []rune("ab")
			for _, g := range s.Shape(Run{Text: runes, End: 2, Face: face, Orientation: o}) {
				if g.XAdvance != 0 || g.YAdvance != 0 || g.XOffset != 0 || g.YOffset != 0 {
					t.Errorf("orientation %d: glyph %+v at size 0", o, g)
				}
			}
		}
	})
}

// Characters that are not valid Unicode are shaped as U+FFFD, and clusters
// index the UTF-8 encoding of the text, which has three bytes for each.
func TestHarfBuzzInvalidCharacters(t *testing.T) {
	needHarfBuzz(t)
	face := testFace(t)
	text := []rune{'a', 0xd800, 'b', 0x110000, 'c'}
	got := (HarfBuzz{}).Shape(Run{Text: text, End: len(text), Face: face, Size: 16})
	var clusters []int
	for _, g := range got {
		clusters = append(clusters, g.Cluster)
	}
	if want := []int{0, 1, 4, 5, 8}; !slices.Equal(clusters, want) {
		t.Errorf("clusters = %v, want %v", clusters, want)
	}
	if len(string(text)) != 9 {
		t.Fatalf("UTF-8 of the text has %d bytes", len(string(text)))
	}
}

// Runs that cannot be shaped give no glyphs, as with go-text.
func TestHarfBuzzEmptyRuns(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := testFace(t)
		text := []rune("abc")
		for _, r := range []Run{
			{Text: text, End: 3, Size: 16},
			{Text: text, Start: 2, End: 2, Face: face, Size: 16},
			{Text: text, Start: 2, End: 1, Face: face, Size: 16},
			{Text: text, End: 4, Face: face, Size: 16},
		} {
			if got := s.Shape(r); got != nil {
				t.Errorf("Shape(%d:%d, face %v) = %v, want nil", r.Start, r.End, r.Face != nil, got)
			}
		}
	})
}

// Only the five characters around a run are context, as for HarfBuzz
// itself, so a long paragraph shapes like its neighborhood.
func TestHarfBuzzContextIsTheNeighborhood(t *testing.T) {
	needHarfBuzz(t)
	face := testFace(t)
	long := []rune(strings.Repeat("x", 1000) + "kk liga kk" + strings.Repeat("y", 1000))
	short := []rune("xxxxxkk liga kkyyyyy")
	a := (HarfBuzz{}).Shape(Run{Text: long, Start: 1003, End: 1007, Face: face, Size: 16})
	b := (HarfBuzz{}).Shape(Run{Text: short, Start: 8, End: 12, Face: face, Size: 16})
	if !slices.Equal(a, b) {
		t.Errorf("long paragraph gives %v, its neighborhood %v", a, b)
	}
}

// Upright runs are converted to the frame of the line with the vertical
// origins of HarfBuzz itself, which agree with those go-text computes for
// the vertical test fonts at sizes that round differently.
func TestHarfBuzzUprightMatchesGoText(t *testing.T) {
	needHarfBuzz(t)
	for _, name := range []string{"verttt.ttf", "vertcff.otf", "vorgtt.ttf", "novert.ttf"} {
		face := verticalFace(t, name)
		for _, size := range []float64{1, 7.3, 10, 13.333, 16, 99.9} {
			for _, features := range [][]fonts.Feature{nil, rotatedForms} {
				runes := []rune("あ、。「」ーA B")
				r := Run{Text: runes, End: len(runes), Face: face, Size: size, Features: features, Orientation: Upright}
				if got, want := (HarfBuzz{}).Shape(r), (GoText{}).Shape(r); !slices.Equal(got, want) {
					t.Errorf("%s at %v %v: got %v, want %v", name, size, features, got, want)
				}
			}
		}
	}
}

// Shaping from several goroutines with shared faces gives the glyphs of
// shaping one run at a time. Run with -race.
func TestHarfBuzzConcurrentShaping(t *testing.T) {
	needHarfBuzz(t)
	runs := cacheRuns(t)
	for _, name := range []string{"verttt.ttf", "vertcff.otf"} {
		text := []rune("あ、。「」ーAB")
		runs = append(runs, Run{Text: text, End: len(text), Face: verticalFace(t, name), Size: 10, Orientation: Upright})
	}
	// Small limits make the goroutines evict fonts and faces others use.
	for _, limits := range []HarfBuzzLimits{{}, {Faces: 1, Fonts: 2}} {
		h := NewHarfBuzz(limits)
		want := make([][]Glyph, len(runs))
		for i, r := range runs {
			want[i] = h.Shape(r)
		}
		var wg sync.WaitGroup
		errs := make(chan string, 8)
		for w := range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for round := range 3 {
					for k := range runs {
						i := (k + w*31 + round*7) % len(runs)
						if got := h.Shape(runs[i]); !slices.Equal(got, want[i]) {
							select {
							case errs <- "run " + string(runs[i].Text[runs[i].Start:runs[i].End]):
							default:
							}
							return
						}
					}
				}
			}()
		}
		wg.Wait()
		close(errs)
		for e := range errs {
			t.Errorf("limits %+v: %s differs from serial shaping", limits, e)
		}
		h.cache.check(t)
	}
}

// The caches of faces and fonts stay within their limits however many
// fonts and sizes are shaped, and release what they evict.
func TestHarfBuzzCachesAreBounded(t *testing.T) {
	needHarfBuzz(t)
	var faces []*fonts.Face
	for _, name := range []string{"dejavu.ttf", "roboto.ttf", "inter.ttf", "arabic.ttf", "deva.ttf", "serif4.otf"} {
		faces = append(faces, loadFace(t, hbTestdata(t, name)))
	}
	faces = append(faces, testFace(t))
	limits := HarfBuzzLimits{Faces: 3, FaceBytes: 1 << 30, Fonts: 10, FontBytes: 1 << 30}
	h := NewHarfBuzz(limits)
	runes := []rune("Hello world")
	for round := range 3 {
		for _, face := range faces {
			for size := 1; size <= 60; size++ {
				h.Shape(Run{Text: runes, End: len(runes), Face: face, Size: float64(size) + float64(round)/4})
				st := h.cache.stats()
				if st.faces > limits.Faces || st.fonts > limits.Fonts {
					t.Fatalf("%d faces and %d fonts cached, limits %d and %d", st.faces, st.fonts, limits.Faces, limits.Fonts)
				}
				if st.liveFaces != st.faces || st.liveFonts != st.fonts {
					t.Fatalf("%d faces and %d fonts open for %d and %d cached", st.liveFaces, st.liveFonts, st.faces, st.fonts)
				}
			}
		}
	}

	// A byte limit smaller than one face keeps only the face in use.
	h = NewHarfBuzz(HarfBuzzLimits{FaceBytes: 1, FontBytes: 1})
	for _, face := range faces {
		h.Shape(Run{Text: runes, End: len(runes), Face: face, Size: 12})
		if st := h.cache.stats(); st.faces > 1 || st.fonts > 1 || st.liveFonts != st.fonts {
			t.Fatalf("byte limits: %+v", st)
		}
	}
}

// ShapeBatch gives every run the glyphs Shape gives it, for runs with
// different faces, sizes, orientations and hyphens.
func TestHarfBuzzShapeBatch(t *testing.T) {
	needHarfBuzz(t)
	runs := cacheRuns(t)
	for _, name := range []string{"verttt.ttf", "vertcff.otf"} {
		text := []rune("あ、。「」ーAB")
		runs = append(runs, Run{Text: text, End: len(text), Face: verticalFace(t, name), Size: 10, Orientation: Upright})
	}
	text := []rune("abc")
	runs = append(runs, Run{Text: text, Start: 2, End: 2, Face: testFace(t), Size: 16}, Run{Text: text, End: 3, Size: 16})
	h := NewHarfBuzz(HarfBuzzLimits{})
	for _, s := range []Shaper{h, GoText{}, NewCache(GoText{})} {
		out := make([][]Glyph, len(runs))
		ShapeBatch(s, runs, out)
		for i, r := range runs {
			if want := s.Shape(r); !slices.Equal(out[i], want) {
				t.Errorf("%T run %d: batch gives %v, Shape %v", s, i, out[i], want)
			}
		}
	}
	// Appending to the glyphs of a run does not touch the next run.
	out := make([][]Glyph, 2)
	ShapeBatch(h, runs[:2], out)
	next := slices.Clone(out[1])
	_ = append(out[0], Glyph{ID: 99})
	if !slices.Equal(out[1], next) {
		t.Error("appending to a run changed the next one")
	}
}

// Shaping a run costs the allocation of its glyphs once the font is open.
func TestHarfBuzzAllocations(t *testing.T) {
	needHarfBuzz(t)
	if raceEnabled {
		t.Skip("the race detector drops pooled shaping contexts")
	}
	face := testFace(t)
	runes := []rune("Plans are kept, liga")
	h := NewHarfBuzz(HarfBuzzLimits{})
	run := Run{Text: runes, Start: 6, End: 15, Face: face, Size: 16, Hyphen: true,
		Features: []fonts.Feature{{Tag: "kern", Value: 1}}}
	want := h.Shape(run)
	allocs := testing.AllocsPerRun(100, func() {
		if got := h.Shape(run); len(got) != len(want) {
			t.Fatalf("got %d glyphs, want %d", len(got), len(want))
		}
	})
	if allocs > 1 {
		t.Errorf("shaping a run allocates %.1f times, want 1", allocs)
	}
	runs := []Run{run, run, run}
	out := make([][]Glyph, len(runs))
	allocs = testing.AllocsPerRun(100, func() { h.ShapeBatch(runs, out) })
	if allocs > 1 {
		t.Errorf("shaping a batch allocates %.1f times, want 1", allocs)
	}
}

// A font that go-text reads but HarfBuzz cannot open panics with an error,
// which Guard turns into missing glyphs, without crashing.
func TestHarfBuzzUnreadableFontPanicsWithAnError(t *testing.T) {
	needHarfBuzz(t)
	for _, raw := range [][]byte{nil, []byte("not a font"), testFace(t).Raw[:12]} {
		face := *testFace(t)
		face.Raw = raw
		face.ID = "unreadable-" + hex.EncodeToString(raw[:min(len(raw), 4)])
		runes := []rune("ab")
		func() {
			defer func() {
				p := recover()
				if _, ok := p.(error); !ok {
					t.Errorf("Raw %q: recovered %v, want an error", raw, p)
				}
			}()
			(HarfBuzz{}).Shape(Run{Text: runes, End: 2, Face: &face, Size: 16})
		}()
	}
}

// Through Guard, a font HarfBuzz cannot open, or whose tables are cut
// short, gives one glyph per character and at most a warning, never a
// crash: the run is shown as missing glyphs.
func TestHarfBuzzCorruptFontThroughGuard(t *testing.T) {
	needHarfBuzz(t)
	good := testFace(t).Raw
	for _, c := range []struct {
		name    string
		raw     []byte
		missing bool
	}{
		{"empty", nil, true},
		{"not a font", []byte("not a font"), true},
		{"header only", good[:12], true},
		{"cut tables", good[:len(good)/3], false},
		{"zeroed tables", append(slices.Clone(good[:256]), make([]byte, len(good)-256)...), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			logs := logging.StartCapture()
			defer logs.Close()
			face := *testFace(t)
			face.Raw = c.raw
			face.ID = "corrupt-" + c.name
			g := Guard(NewHarfBuzz(HarfBuzzLimits{}))
			text := []rune("aé b")
			for range 3 {
				glyphs := g.Shape(Run{Text: text, End: len(text), Face: &face, Size: 16, Hyphen: true})
				if len(glyphs) != len(text)+1 {
					t.Fatalf("got %d glyphs, want %d", len(glyphs), len(text)+1)
				}
				for i, gl := range glyphs {
					if c.missing && !gl.Missing() {
						t.Errorf("glyph %d = %+v, want .notdef", i, gl)
					}
				}
			}
			if w := logs.Warnings(); c.missing && (len(w) != 1 || !strings.Contains(w[0], "HarfBuzz")) {
				t.Errorf("warnings = %q, want one about HarfBuzz", w)
			}
		})
	}
}

// Without cgo, HarfBuzz shapes with go-text.
func TestHarfBuzzWithoutCgoShapesWithGoText(t *testing.T) {
	if harfbuzz.Available() {
		t.Skip("HarfBuzz is available")
	}
	face := testFace(t)
	runes := []rune("kk liga")
	r := Run{Text: runes, End: len(runes), Face: face, Size: 16}
	if got, want := (HarfBuzz{}).Shape(r), (GoText{}).Shape(r); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

const benchParagraph = "The quick brown fox jumps over the lazy dog. AVATAR Wave Toffee, " +
	"office affine shuffle 0123456789. Typography is the art and technique of arranging type " +
	"to make written language legible, readable and appealing when displayed."

func benchRuns(b *testing.B) (paragraph Run, words []Run) {
	face := loadFace(b, hbTestdata(b, "dejavu.ttf"))
	text := []rune(benchParagraph)
	paragraph = Run{Text: text, End: len(text), Face: face, Size: 16}
	start := 0
	for i, c := range text {
		if c == ' ' {
			words = append(words, Run{Text: text, Start: start, End: i + 1, Face: face, Size: 16})
			start = i + 1
		}
	}
	words = append(words, Run{Text: text, Start: start, End: len(text), Face: face, Size: 16})
	return paragraph, words
}

func BenchmarkShape(b *testing.B) {
	paragraph, words := benchRuns(b)
	for _, c := range testShapers {
		b.Run(c.name+"/paragraph", func(b *testing.B) {
			skipUnavailable(b, c.shaper)
			b.ReportAllocs()
			b.SetBytes(int64(len(benchParagraph)))
			for b.Loop() {
				c.shaper.Shape(paragraph)
			}
		})
		b.Run(c.name+"/words", func(b *testing.B) {
			skipUnavailable(b, c.shaper)
			b.ReportAllocs()
			b.SetBytes(int64(len(benchParagraph)))
			for b.Loop() {
				for _, w := range words {
					c.shaper.Shape(w)
				}
			}
		})
		b.Run(c.name+"/words-batch", func(b *testing.B) {
			skipUnavailable(b, c.shaper)
			b.ReportAllocs()
			b.SetBytes(int64(len(benchParagraph)))
			out := make([][]Glyph, len(words))
			for b.Loop() {
				ShapeBatch(c.shaper, words, out)
			}
		})
	}
}

// check verifies that the cache holds open exactly the faces and fonts it
// keeps, once no shaping is in progress.
func (c *hbCache) check(t testing.TB) {
	t.Helper()
	st := c.stats()
	if st.liveFaces != st.faces || st.liveFonts != st.fonts {
		t.Errorf("%d faces and %d fonts open for %d and %d cached", st.liveFaces, st.liveFonts, st.faces, st.fonts)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	plans, bytes := 0, int64(0)
	for _, e := range c.faces {
		plans += len(e.plans)
		bytes += e.bytes
		if len(e.plans) > hbPlansPerFace {
			t.Errorf("a face keeps %d plans", len(e.plans))
		}
	}
	if plans != c.plans || bytes != c.faceBytes {
		t.Errorf("%d plans and %d bytes counted, %d and %d kept", c.plans, c.faceBytes, plans, bytes)
	}
}

// A batch is shaped with one native call, whatever its fonts and
// orientations.
func TestHarfBuzzShapeBatchIsOneNativeCall(t *testing.T) {
	needHarfBuzz(t)
	runs := cacheRuns(t)
	for _, name := range []string{"verttt.ttf", "vertcff.otf"} {
		text := []rune("あ、。「」ーAB")
		runs = append(runs, Run{Text: text, End: len(text), Face: verticalFace(t, name), Size: 10, Orientation: Upright})
		runs = append(runs, Run{Text: text, End: len(text), Face: verticalFace(t, name), Size: 12})
	}
	runs = append(runs, Run{Text: []rune("abc"), End: 3, Face: testFace(t), Size: 20})
	h := NewHarfBuzz(HarfBuzzLimits{})
	ctx := getHBContext()
	defer putHBContext(ctx)
	out := make([][]Glyph, len(runs))
	ctx.nativeCalls = 0
	h.cache.shape(ctx, runs, out)
	if ctx.nativeCalls != 1 {
		t.Errorf("a batch of %d runs made %d native calls, want 1", len(runs), ctx.nativeCalls)
	}
	for i, r := range runs {
		if want := h.Shape(r); !slices.Equal(out[i], want) {
			t.Errorf("run %d: batch gives %v, Shape %v", i, out[i], want)
		}
	}
}

// The cache keeps a font file mapped while HarfBuzz reads it: the face that
// owns the mapping lives as long as the HarfBuzz face made from it.
func TestHarfBuzzKeepsMappedFontsAlive(t *testing.T) {
	needHarfBuzz(t)
	h := NewHarfBuzz(HarfBuzzLimits{Faces: 1})
	text := []rune("Mapped text")
	weakFace, want := func() (weak.Pointer[fonts.Face], []Glyph) {
		fc := fonts.NewFontConfiguration()
		face := fc.Query(fonts.Description{Families: []string{"sans-serif"}}, "en", 'M')
		if face == nil || !face.RawIsMapped() {
			t.Skip("no mapped system font")
		}
		return weak.Make(face), h.Shape(Run{Text: text, End: len(text), Face: face, Size: 16})
	}()
	for range 5 {
		runtime.GC()
	}
	func() {
		face := weakFace.Value()
		if face == nil {
			t.Fatal("the face that maps the font was collected while HarfBuzz reads it")
		}
		if got := h.Shape(Run{Text: text, End: len(text), Face: face, Size: 16}); !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	}()
	// Evicting the face lets the mapping go.
	h.Shape(Run{Text: text, End: len(text), Face: testFace(t), Size: 16})
	for range 5 {
		runtime.GC()
	}
	if weakFace.Value() != nil {
		t.Error("the face is kept after its HarfBuzz face was evicted")
	}
}

// Choosing the hyphen of a face nobody has shaped with yet is safe from
// several goroutines (run with -race).
func TestHarfBuzzHyphenOnColdFaceConcurrently(t *testing.T) {
	needHarfBuzz(t)
	h := NewHarfBuzz(HarfBuzzLimits{})
	for range 4 {
		face := testFace(t)
		text := []rune("hyphen")
		var wg sync.WaitGroup
		results := make([][]Glyph, 8)
		for i := range results {
			wg.Go(func() {
				results[i] = h.Shape(Run{Text: text, End: 3, Face: face, Size: 16, Hyphen: true})
			})
		}
		wg.Wait()
		for i, got := range results {
			if !slices.Equal(got, results[0]) || len(got) != 4 {
				t.Fatalf("goroutine %d: %v, goroutine 0: %v", i, got, results[0])
			}
		}
	}
}

// HarfBuzz keeps a shaping plan in the face for every language, script,
// direction, feature set and set of coordinates. The cache counts them in
// the bytes of the face and reopens a face that has too many.
func TestHarfBuzzPlansAreBounded(t *testing.T) {
	needHarfBuzz(t)
	face := testFace(t)
	h := NewHarfBuzz(HarfBuzzLimits{})
	text := []rune("plans")
	shapeAll := func() []Glyph {
		var last []Glyph
		for i := range 3 * hbPlansPerFace {
			last = h.Shape(Run{Text: text, End: len(text), Face: face, Size: 16,
				Features: []fonts.Feature{{Tag: "kern", Value: i + 2}}})
		}
		return last
	}
	shapeAll()
	st := h.cache.stats()
	if st.plans == 0 || st.plans > hbPlansPerFace {
		t.Errorf("%d plans counted, want 1 to %d", st.plans, hbPlansPerFace)
	}
	h.cache.mu.Lock()
	want := int64(len(face.Raw)) + int64(st.plans)*hbPlanCost
	got := h.cache.faceBytes
	h.cache.mu.Unlock()
	if got != want {
		t.Errorf("faces take %d bytes, want %d", got, want)
	}
	h.cache.check(t)

	// A tight byte limit leaves room for few plans, and is still enforced.
	small := NewHarfBuzz(HarfBuzzLimits{Faces: 1, FaceBytes: int64(len(face.Raw)) + 4*hbPlanCost})
	for i := range 50 {
		small.Shape(Run{Text: text, End: len(text), Face: face, Size: 16,
			Features: []fonts.Feature{{Tag: "kern", Value: i + 2}}})
		small.cache.mu.Lock()
		over := small.cache.faceBytes > small.cache.limits.FaceBytes
		small.cache.mu.Unlock()
		if over {
			t.Fatalf("faces exceed their byte limit after %d plans", i+1)
		}
	}
	small.cache.check(t)
}
