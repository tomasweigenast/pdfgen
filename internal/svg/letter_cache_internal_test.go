package svg

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

// A drawing keeps the shapes of at most maxCachedLetters letters, however
// many sizes its text has, and no shape once it is drawn.
func TestLetterShapesAreBoundedAndScopedToTheDrawing(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`)
	for i := range 3000 {
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="%.8f"><tspan>Distinct %d</tspan></text>`, i%90, i%90, 5+float64(i)/1024, i)
	}
	b.WriteString(`</svg>`)
	img, err := NewImage([]byte(b.String()), "", Env{Logger: quietLogger})
	if err != nil {
		t.Fatal(err)
	}
	most := 0
	img.svg.beforeDrawNode = func(*Node) { most = max(most, len(img.svg.letters)) }
	img.Draw(newTestStream(), 100, 100, "")
	if most != maxCachedLetters {
		t.Errorf("%d letter shapes kept, want %d", most, maxCachedLetters)
	}
	if img.svg.letters != nil {
		t.Error("the letter shapes are kept once the image is drawn")
	}
}

// Letters keep a shape for each style they are drawn in, and share it
// between the ways of writing the same style.
func TestLetterShapesFollowTheStyle(t *testing.T) {
	keys := map[letterStyle]bool{}
	for _, attrs := range []string{
		``, `font-weight="400"`, `font-weight="normal"`, `direction="inherit"`,
		`font-weight="bold"`, `font-weight="700"`,
		`font-style="italic"`, `font-family="serif"`, `direction="rtl"`,
	} {
		doc, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><text `+attrs+`>a</text></svg>`), "", Env{})
		if err != nil {
			t.Fatal(err)
		}
		node := doc.tree.Children()[0]
		style, key := textStyleKey(node, 12)
		if attrs == "" {
			if _, other := textStyleKey(node, 13); other == key {
				t.Error("the size is not part of the style")
			}
		}
		if style.Font.Weight != key.weight || style.Direction != key.direction || style.Font.Size != key.size {
			t.Errorf("%s: key %+v does not match the style", attrs, key)
		}
		keys[key] = true
	}
	if len(keys) != 5 {
		t.Errorf("%d distinct styles, want 5", len(keys))
	}
}

// Letters laid out again once the shapes are full allocate no more than
// letters laid out without keeping shapes, and kept letters nothing.
func TestLetterShapesAllocateOnlyWhenKept(t *testing.T) {
	doc, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><text>a</text></svg>`), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	style, styleKey := textStyleKey(doc.tree.Children()[0], 12)
	key := letterKey{styleKey, "a"}
	doc.textLine("a", style)

	doc.letters = map[letterKey]linebreak.SplitResult{}
	for i := range maxCachedLetters {
		doc.letters[letterKey{letter: fmt.Sprint(i)}] = linebreak.SplitResult{}
	}
	plain := testing.AllocsPerRun(50, func() { doc.textLine("a", style) })
	full := testing.AllocsPerRun(50, func() { doc.letterLine(key, style) })
	if _, ok := doc.letters[key]; ok {
		t.Fatal("a shape is kept beyond the limit")
	}
	if full > plain {
		t.Errorf("%v allocations for a letter that is not kept, %v without shapes", full, plain)
	}

	doc.letters = nil
	if doc.letterLine(key, style); len(doc.letters) != 1 {
		t.Fatal("the shape of the letter is not kept")
	}
	if hit := testing.AllocsPerRun(50, func() { doc.letterLine(key, style) }); hit != 0 {
		t.Errorf("%v allocations for a kept letter", hit)
	}
}

// An image drawn again, with the environment of another rendering or at
// the same time as other images laid out with the same fonts, draws the same
// content.
func TestImageWithLetterShapesDrawsTheSameAgainAndConcurrently(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20">` +
		`<text x="1" y="8" font-size="6">abba abba <tspan font-weight="bold" direction="rtl">שלום שלום</tspan></text>` +
		`<text x="1" y="16" font-size="6" textLength="30">baab baba</text></svg>`
	env := Env{Logger: quietLogger, FontConfig: fonts.NewFontConfiguration()}
	parse := func() *Image {
		img, err := NewImage([]byte(svg), "", env)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	// The text is drawn in groups, written with the resources.
	draw := func(img *Image) []byte {
		res := stream.NewResources(writer.Ref{Num: 1})
		s := stream.New(res, stream.Options{})
		img.Draw(s, 40, 20, "")
		pdf := writer.New()
		if err := res.Embed(pdf, pdf.Reserve()); err != nil {
			t.Error(err)
		}
		var out bytes.Buffer
		if err := pdf.Write(&out, writer.WriteOptions{}); err != nil {
			t.Error(err)
		}
		return append(s.Bytes(), out.Bytes()...)
	}
	img := parse()
	want := draw(img)
	if !bytes.Contains(want, []byte("TJ")) {
		t.Fatal("no text is drawn")
	}
	if got := draw(img); !bytes.Equal(got, want) {
		t.Error("the image is drawn differently the second time")
	}
	other := img.WithEnv(Env{Logger: quietLogger, FontConfig: env.FontConfig.Snapshot()}).(*Image)
	if got := draw(other); !bytes.Equal(got, want) {
		t.Error("the image is drawn differently with another environment")
	}
	if got := draw(img); !bytes.Equal(got, want) {
		t.Error("the image is drawn differently after another environment")
	}

	// Copies made at the same time with their own environment draw the
	// same, each with letters of its own. Draw the copies one after the other.
	copies := make([]*Image, 8)
	var wg sync.WaitGroup
	for i := range copies {
		wg.Go(func() {
			copies[i] = img.WithEnv(Env{Logger: quietLogger, FontConfig: env.FontConfig.Snapshot()}).(*Image)
		})
	}
	wg.Wait()
	for i, c := range copies {
		if c.svg.letters != nil || c.svg.text != nil {
			t.Errorf("copy %d shares the text of the image", i)
		}
		if got := draw(c); !bytes.Equal(got, want) {
			t.Errorf("copy %d made at the same time as the others is drawn differently", i)
		}
	}

	// Images parsed apart are drawn at the same time.
	images := make([]*Image, 8)
	for i := range images {
		images[i] = parse()
	}
	got := make([][]byte, len(images))
	for i, img := range images {
		wg.Go(func() { got[i] = draw(img) })
	}
	wg.Wait()
	for i, g := range got {
		if !bytes.Equal(g, want) {
			t.Errorf("image %d drawn at the same time as the others differs", i)
		}
	}
}

// Renderings that share a parsed image draw their own bound copies of it at
// the same time: text extents, marker vertices, rewritten masks and patterns
// and expanded use elements are written by drawing, and must not be shared.
func TestBoundCopiesOfOneImageDrawConcurrently(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="60" height="40">` +
		`<defs><marker id="m" markerWidth="4" markerHeight="4" refX="2" refY="2"><circle cx="2" cy="2" r="1"/></marker>` +
		`<mask id="k"><rect width="30" height="20" fill="white"/></mask>` +
		`<pattern id="p" width="4" height="4" patternUnits="userSpaceOnUse"><rect width="2" height="2" fill="blue"/></pattern>` +
		`<symbol id="s" viewBox="0 0 4 4"><rect width="4" height="4"/></symbol></defs>` +
		`<text x="1" y="8" font-size="6" fill="url(#p)">abba <tspan dx="2" font-weight="bold">abba</tspan></text>` +
		`<path d="M2 20 L20 20 L20 30" marker-start="url(#m)" marker-mid="url(#m)" marker-end="url(#m)" fill="none" stroke="black"/>` +
		`<rect x="30" y="10" width="20" height="20" mask="url(#k)" fill="url(#p)"/>` +
		`<use xlink:href="#s" x="40" y="30" width="8" height="8"/></svg>`
	img, err := NewImage([]byte(svg), "", Env{Logger: quietLogger, FontConfig: fonts.NewFontConfiguration()})
	if err != nil {
		t.Fatal(err)
	}
	draw := func(c *Image) []byte {
		res := stream.NewResources(writer.Ref{Num: 1})
		s := stream.New(res, stream.Options{})
		c.Draw(s, 60, 40, "")
		pdf := writer.New()
		if err := res.Embed(pdf, pdf.Reserve()); err != nil {
			t.Error(err)
		}
		var out bytes.Buffer
		if err := pdf.Write(&out, writer.WriteOptions{}); err != nil {
			t.Error(err)
		}
		return append(s.Bytes(), out.Bytes()...)
	}
	fc := fonts.NewFontConfiguration()
	want := draw(img.WithEnv(Env{Logger: quietLogger, FontConfig: fc.Snapshot()}).(*Image))
	if !bytes.Contains(want, []byte("TJ")) {
		t.Fatal("no text is drawn")
	}
	got := make([][]byte, 8)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() {
			c := img.WithEnv(Env{Logger: quietLogger, FontConfig: fc.Snapshot()}).(*Image)
			got[i] = draw(c)
			if again := draw(c); !bytes.Equal(again, got[i]) {
				t.Errorf("copy %d draws differently the second time", i)
			}
		})
	}
	wg.Wait()
	for i, g := range got {
		if !bytes.Equal(g, want) {
			t.Errorf("copy %d drawn at the same time as the others differs", i)
		}
	}
}

// One bound image drawn by several goroutines draws the same each time.
func TestOneBoundImageDrawnConcurrently(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20">` +
		`<text x="1" y="8" font-size="6">abba <tspan dx="2">abba</tspan></text>` +
		`<path d="M2 12 L20 12 L20 18" marker-mid="url(#m)" fill="none" stroke="black"/>` +
		`<defs><marker id="m" markerWidth="4" markerHeight="4"><circle cx="2" cy="2" r="1"/></marker></defs></svg>`
	fc := fonts.NewFontConfiguration()
	src, err := NewImage([]byte(svg), "", Env{Logger: quietLogger, FontConfig: fc})
	if err != nil {
		t.Fatal(err)
	}
	img := src.WithEnv(Env{Logger: quietLogger, FontConfig: fc.Snapshot()}).(*Image)
	assertConcurrentImageDraws(t, img)
}

func TestOneUnboundImageDrawnConcurrently(t *testing.T) {
	const source = `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20">
		<text x="1" y="8" font-size="6">abba <tspan dx="2">abba</tspan></text>
	</svg>`
	img, err := NewImage([]byte(source), "", Env{
		Logger: quietLogger, FontConfig: fonts.NewFontConfiguration(),
	})
	if err != nil {
		t.Fatal(err)
	}
	assertConcurrentImageDraws(t, img)
}

func assertConcurrentImageDraws(t *testing.T, img *Image) {
	t.Helper()
	draw := func() []byte {
		res := stream.NewResources(writer.Ref{Num: 1})
		s := stream.New(res, stream.Options{})
		img.Draw(s, 40, 20, "")
		pdf := writer.New()
		if err := res.Embed(pdf, pdf.Reserve()); err != nil {
			t.Error(err)
		}
		var out bytes.Buffer
		if err := pdf.Write(&out, writer.WriteOptions{}); err != nil {
			t.Error(err)
		}
		return append(s.Bytes(), out.Bytes()...)
	}
	want := draw()
	if !bytes.Contains(want, []byte("TJ")) {
		t.Fatal("no text is drawn")
	}
	got := make([][]byte, 8)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() {
			<-start
			got[i] = draw()
		})
	}
	close(start)
	wg.Wait()
	for i, g := range got {
		if !bytes.Equal(g, want) {
			t.Errorf("draw %d at the same time as the others differs", i)
		}
	}
}
