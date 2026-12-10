package svg

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/units"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

func TestIntrinsicSize(t *testing.T) {
	auto := units.MaybeFloat{Auto: true}
	for _, tt := range []struct {
		attrs        string
		w, h, ratio  units.MaybeFloat
		failsToParse bool
	}{
		{`width="10" height="20"`, units.F(10), units.F(20), units.F(0.5), false},
		{`width="10" height="0"`, units.F(10), units.F(0), units.F(1), false},
		{`viewBox="0 0 2 1"`, auto, auto, units.F(2), false},
		{`width="10" viewBox="0 0 2 1"`, units.F(10), units.F(5), units.F(2), false},
		{`height="10" viewBox="0 0 2 1"`, units.F(20), units.F(10), units.F(2), false},
		{`width="50%" height="10" viewBox="0 0 2 1"`, units.F(20), units.F(10), units.F(2), false},
		{`width="10" viewBox="0 0 0 1"`, units.F(10), auto, auto, false},
		{`width="10"`, units.F(10), auto, auto, false},
		// Invalid values make the size unknown.
		{`viewBox="0 0 1"`, auto, auto, auto, false},
		{`width="1em" height="x"`, units.F(16), units.F(0), units.F(1), false},
	} {
		img, err := NewImage([]byte(`<svg xmlns="http://www.w3.org/2000/svg" `+tt.attrs+`/>`), "", Env{Logger: quietLogger})
		if err != nil {
			t.Fatalf("%s: %v", tt.attrs, err)
		}
		w, h, ratio := img.IntrinsicSize(1, 16)
		if w != tt.w || h != tt.h || ratio != tt.ratio {
			t.Errorf("%s: size %v %v %v, want %v %v %v", tt.attrs, w, h, ratio, tt.w, tt.h, tt.ratio)
		}
	}
}

// fakeImage is an image of a given intrinsic size that records the size
// it is drawn at.
type fakeImage struct {
	w, h, ratio units.MaybeFloat
	drawn       [2]float64
}

func (f *fakeImage) IntrinsicSize(_, _ float64) (w, h, ratio units.MaybeFloat) {
	return f.w, f.h, f.ratio
}

func (f *fakeImage) Draw(_ *stream.Stream, w, h float64, _ string) { f.drawn = [2]float64{w, h} }

func TestImageElementSizes(t *testing.T) {
	auto := units.MaybeFloat{Auto: true}
	for _, tt := range []struct {
		name        string
		attrs       string
		w, h, ratio units.MaybeFloat
		// drawn is the size the image is drawn at, clip the viewport.
		drawn, clip [2]float64
		fails       bool
	}{
		{"no size", ``, auto, auto, auto, [2]float64{300, 150}, [2]float64{300, 150}, false},
		{"ratio and width", `width="40"`, auto, auto, units.F(2), [2]float64{40, 20}, [2]float64{40, 20}, false},
		{"ratio and height", `height="10"`, auto, auto, units.F(2), [2]float64{20, 10}, [2]float64{20, 10}, false},
		{"intrinsic height", ``, auto, units.F(10), units.F(2), [2]float64{20, 10}, [2]float64{20, 10}, false},
		{"intrinsic width", ``, units.F(10), auto, units.F(2), [2]float64{10, 5}, [2]float64{10, 5}, false},
		{"intrinsic size", `width="20" height="30"`, units.F(10), units.F(10), units.F(1), [2]float64{10, 10}, [2]float64{20, 30}, false},
		{"intrinsic height without ratio", ``, auto, units.F(10), auto, [2]float64{}, [2]float64{}, true},
		{"intrinsic width without ratio", ``, units.F(10), auto, auto, [2]float64{}, [2]float64{}, true},
		{"width without ratio", `width="10"`, units.F(10), units.F(10), auto, [2]float64{}, [2]float64{}, true},
		{"height without ratio", `height="10"`, units.F(10), units.F(10), auto, [2]float64{}, [2]float64{}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeImage{w: tt.w, h: tt.h, ratio: tt.ratio}
			var requested string
			env := Env{Logger: quietLogger, GetImage: func(url, _ string, _ images.Orientation) (images.Image, error) {
				requested = url
				return fake, nil
			}}
			img, err := NewImage([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="500" height="500">`+
				`<image href="a.png" preserveAspectRatio="none" `+tt.attrs+`/></svg>`), "http://example.test/i.svg", env)
			if err != nil {
				t.Fatal(err)
			}
			s := newTestStream()
			img.Draw(s, 500, 500, "")
			if requested != "http://example.test/a.png" {
				t.Errorf("requested %q", requested)
			}
			if tt.fails {
				if fake.drawn != [2]float64{} {
					t.Errorf("drawn at %v", fake.drawn)
				}
				return
			}
			if fake.drawn != tt.drawn {
				t.Errorf("drawn at %v, want %v", fake.drawn, tt.drawn)
			}
			clip := formatFloat(tt.clip[0]) + " " + formatFloat(tt.clip[1]) + " re\nW"
			if !strings.Contains(string(s.Bytes()), "0 0 "+clip) {
				t.Errorf("no %q clip in\n%s", clip, s.Bytes())
			}
		})
	}
}

func TestImageElementWithoutImage(t *testing.T) {
	doc := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><image href="a.png" width="5" height="5"/><rect width="1" height="1"/></svg>`)
	fatal := &urls.FatalError{URL: "a.png", Err: errors.New("refused")}
	for name, getter := range map[string]images.Getter{
		"no getter":      nil,
		"missing image":  func(string, string, images.Orientation) (images.Image, error) { return nil, nil },
		"fetching error": func(string, string, images.Orientation) (images.Image, error) { return nil, fatal },
	} {
		t.Run(name, func(t *testing.T) {
			img, err := NewImage(doc, "", Env{Logger: quietLogger, GetImage: getter})
			if err != nil {
				t.Fatal(err)
			}
			s := newTestStream()
			img.Draw(s, 10, 10, "")
			content := string(s.Bytes())
			if strings.Contains(content, "0 0 5 5 re") {
				t.Errorf("image viewport drawn:\n%s", content)
			}
			// A fetching error stops the drawing of the document.
			if drawn := strings.Contains(content, "0 0 1 1 re"); drawn == (name == "fetching error") {
				t.Errorf("rectangle drawn: %v\n%s", drawn, content)
			}
		})
	}
}

// failingFetcher fails to fetch anything.
type failingFetcher struct{}

func (failingFetcher) Fetch(context.Context, string, http.Header) (*urls.Response, error) {
	return nil, errors.New("refused")
}

func TestFontFaceRulesThatCannotBeUsed(t *testing.T) {
	for _, tt := range []struct {
		rule, log string
	}{
		{`@font-face { font-family: f }`, "Missing src descriptor"},
		{`@font-face { src: url(f.otf) }`, "Missing font-family descriptor"},
		{`@font-face { font-family: f; src: url(f.otf) }`, "Font-face 'f' cannot be loaded"},
	} {
		logs := testutil.CaptureLogs(t)
		env := Env{Fetcher: failingFetcher{}, FontConfig: fonts.NewFontConfiguration()}
		if _, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><style>`+tt.rule+`</style></svg>`), "http://example.test/", env); err != nil {
			t.Fatal(err)
		}
		if messages := strings.Join(logs.Messages(), "\n"); !strings.Contains(messages, tt.log) {
			t.Errorf("%s: logs %q, want %q", tt.rule, messages, tt.log)
		}
		logs.Close()
	}
	// Without a font configuration or a fetcher, the rules are ignored.
	logs := testutil.CaptureLogs(t)
	for _, env := range []Env{{Fetcher: failingFetcher{}}, {FontConfig: fonts.NewFontConfiguration()}} {
		if _, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><style>@font-face { font-family: f }</style></svg>`), "", env); err != nil {
			t.Fatal(err)
		}
	}
	if len(logs.Messages()) > 0 {
		t.Errorf("logs %q", logs.Messages())
	}
}

func TestElementsAsSelectorElements(t *testing.T) {
	root, err := parseXML([]byte(`<svg xmlns="http://www.w3.org/2000/svg" class="a  b"><g/>text<rect/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	g, rect := root.children[0], root.children[1]
	if got := root.Classes(); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("classes %q", got)
	}
	if root.Parent() != nil || g.Parent() != root || root.PreviousSibling() != nil {
		t.Error("wrong parent")
	}
	if g.NextSibling() != rect || rect.PreviousSibling() != g || rect.NextSibling() != nil || g.PreviousSibling() != nil {
		t.Error("wrong siblings")
	}
	if root.FirstChild() != g || g.FirstChild() != nil || rect.Index() != 1 {
		t.Error("wrong children")
	}
	if !g.IsEmpty() || root.IsEmpty() || root.InHTMLDocument() || root.Lang() != "" {
		t.Error("wrong emptiness, document or language")
	}
	if g.Tail != "text" {
		t.Errorf("tail %q", g.Tail)
	}
}
