package svg

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

func TestExternalEntitiesAreNotResolved(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secret, []byte("top secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`<text>&xxe;</text>`,
		`<rect id="&xxe;" width="1" height="1"/>`,
	} {
		data := fmt.Sprintf(`<?xml version="1.0"?>
<!DOCTYPE svg [<!ENTITY xxe SYSTEM "file://%s">]>
<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1">%s</svg>`, filepath.ToSlash(secret), body)
		doc, err := Parse([]byte(data), "", Env{})
		if err == nil {
			doc.tree.el.iter(func(el *element) bool {
				for _, a := range el.attrs {
					if strings.Contains(a.value, "top secret") {
						t.Errorf("entity resolved in attribute %s", a.key)
					}
				}
				if strings.Contains(el.Text, "top secret") {
					t.Errorf("entity resolved in text of %s", el.Local)
				}
				return true
			})
		}
	}
}

func TestParseKeepsNamespacedAttributes(t *testing.T) {
	doc, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg"
		xmlns:xlink="http://www.w3.org/1999/xlink"><use xlink:href="#a" xml:space="preserve"/></svg>`), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	use := doc.tree.Children()[0]
	if got := use.Get(xlinkHref, ""); got != "#a" {
		t.Errorf("xlink:href = %q", got)
	}
	if got := use.Get(xmlSpace, ""); got != "preserve" {
		t.Errorf("xml:space = %q", got)
	}
	if use.Has("xmlns") || use.FullTag() != "{"+svgNamespace+"}use" {
		t.Errorf("unexpected attributes or tag: %v %s", use.Attrib, use.FullTag())
	}
}

func TestCascade(t *testing.T) {
	doc, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg" fill="red" opacity=".5" color="lime">
		<style>rect { stroke: blue } #b { stroke: green !important }</style>
		<g><rect id="b" style="stroke: yellow" stroke="black" x="1"/>
		<rect fill="currentColor" font="12px serif" stroke="inherit"/></g></svg>`), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	g := doc.tree.Children()[1]
	first, second := g.Children()[0], g.Children()[1]
	if first.Get("fill", "") != "red" || first.Has("opacity") {
		t.Errorf("inheritance: %v", first.Attrib)
	}
	if first.Get("stroke", "") != "green" {
		t.Errorf("stroke = %q", first.Get("stroke", ""))
	}
	if second.Get("fill", "") != "lime" || second.Get("font-size", "") != "12px" ||
		second.Get("font-family", "") != "serif" || second.Has("font") {
		t.Errorf("second: %v", second.Attrib)
	}
	if second.Get("stroke", "") != "blue" {
		t.Errorf("stroke from sheet = %q", second.Get("stroke", ""))
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"1,2 3":       "1 2 3",
		"1-2":         "1 -2",
		"1E-2+3":      "1e-2 +3",
		".5.5":        ".5 .5",
		"  10\n\t20 ": "10 20",
		"0.5.5.5":     "0.5 .5 .5",
	} {
		if got := normalize(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNumbersWithDecimalDigitsOfAnyScript(t *testing.T) {
	for in, want := range map[string]float64{
		"١٢":   12,
		"𝟏𝟐":   12,
		"١.٥":  1.5,
		"١e٢":  100,
		"-٣":   -3,
		"12":   12,
		"1_0":  10,
		"१०px": 10,
	} {
		if got := size(in, none, none); got != want {
			t.Errorf("size(%q) = %v, want %v", in, got, want)
		}
	}
	if _, ok := parseFloat("٣x"); ok {
		t.Error("parsed a number followed by a letter")
	}
}

func TestImportRuleFailsTheDocument(t *testing.T) {
	_, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><style>@import "x.css"; rect{fill:red}</style><rect/></svg>`), "", Env{})
	if err == nil {
		t.Fatal("document with @import loaded")
	}
}

func TestImportRuleAfterAnInvalidSelectorIsNotRead(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	_, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><style>a:foo(){x:y}
@import "x.css";</style><rect/></svg>`), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	if len(logs.Messages()) != 1 {
		t.Errorf("logs = %q", logs.Messages())
	}
}

func TestDocumentWithByteOrderMark(t *testing.T) {
	doc, err := Parse([]byte("\xef\xbb\xbf<?xml version=\"1.0\"?><svg xmlns=\"http://www.w3.org/2000/svg\" fill=\"red\"/>"), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.tree.Get("fill", ""); got != "red" {
		t.Errorf("fill = %q", got)
	}
}

func TestDocumentEncodings(t *testing.T) {
	utf16 := func(s string, order func(uint16) []byte) []byte {
		out := order(0xfeff)
		for _, r := range s {
			out = append(out, order(uint16(r))...)
		}
		return out
	}
	big := func(u uint16) []byte { return []byte{byte(u >> 8), byte(u)} }
	little := func(u uint16) []byte { return []byte{byte(u), byte(u >> 8)} }
	const body = `<?xml version="1.0" encoding="UTF-16"?><svg xmlns="http://www.w3.org/2000/svg" id="café"/>`
	for name, data := range map[string][]byte{
		"ISO-8859-1":   []byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><svg xmlns=\"http://www.w3.org/2000/svg\" id=\"caf\xe9\"/>"),
		"windows-1252": []byte("<?xml version=\"1.0\" encoding=\"windows-1252\"?><svg xmlns=\"http://www.w3.org/2000/svg\" id=\"caf\xe9\"/>"),
		"UTF-16BE":     utf16(body, big),
		"UTF-16LE":     utf16(body, little),
	} {
		t.Run(name, func(t *testing.T) {
			doc, err := Parse(data, "", Env{})
			if err != nil {
				t.Fatal(err)
			}
			if got := doc.tree.Get("id", ""); got != "café" {
				t.Errorf("id = %q", got)
			}
		})
	}
}

func TestUnusableEncodingsFail(t *testing.T) {
	for name, doc := range map[string]string{
		"unknown":         `<?xml version="1.0" encoding="no-such-encoding"?><svg xmlns="http://www.w3.org/2000/svg"/>`,
		"UTF-16 as UTF-8": `<?xml version="1.0" encoding="UTF-16"?><svg xmlns="http://www.w3.org/2000/svg"/>`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(doc), "", Env{}); err == nil {
				t.Fatal("document loaded")
			}
		})
	}
}

func TestDuplicateAttributesFail(t *testing.T) {
	for name, doc := range map[string]string{
		"same name":                `<svg xmlns="http://www.w3.org/2000/svg" width="1" width="2"/>`,
		"same namespace":           `<svg xmlns="http://www.w3.org/2000/svg" xmlns:p="u" xmlns:q="u" p:a="1" q:a="2"/>`,
		"namespace declared twice": `<svg xmlns="http://www.w3.org/2000/svg" xmlns="http://www.w3.org/2000/svg"/>`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(doc), "", Env{}); err == nil {
				t.Fatal("document loaded")
			}
		})
	}
	if _, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:p="u" p:a="1" a="2"/>`), "", Env{}); err != nil {
		t.Errorf("attributes in different namespaces: %v", err)
	}
}

func entityDocument(valueLength, references int) []byte {
	return []byte(`<!DOCTYPE svg [<!ENTITY a "` + strings.Repeat("a", valueLength) + `">]>` +
		`<svg xmlns="http://www.w3.org/2000/svg"><desc>` + strings.Repeat("&a;", references) + `</desc></svg>`)
}

func TestEntityAmplificationIsLimited(t *testing.T) {
	if _, err := Parse(entityDocument(1000, 9000), "", Env{}); err == nil {
		t.Error("9 MB of entities from 28 kB loaded")
	}
	if _, err := Parse(entityDocument(100_000, 100), "", Env{}); err == nil {
		t.Error("an amplification factor of 100 loaded")
	}
	if _, err := Parse(entityDocument(1000, 8000), "", Env{}); err != nil {
		t.Errorf("8 MB of entities: %v", err)
	}
	if _, err := Parse(entityDocument(100_000, 90), "", Env{}); err != nil {
		t.Errorf("an amplification factor of 90: %v", err)
	}
}

// Looking an id up takes a time proportional to the size of the document,
// even when the element is deeply nested.
func TestDeeplyNestedIDLookupIsLinear(t *testing.T) {
	const depth = 30000
	data := `<svg xmlns="http://www.w3.org/2000/svg">` + strings.Repeat("<g>", depth) +
		`<rect id="r"/>` + strings.Repeat("</g>", depth) + `</svg>`
	start := time.Now()
	doc, err := Parse([]byte(data), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	parsing := time.Since(start)
	start = time.Now()
	if node := doc.tree.Child("r"); node == nil || node.Tag() != "rect" {
		t.Fatalf("found %v", node)
	}
	if doc.tree.Child("missing") != nil {
		t.Fatal("found a missing id")
	}
	// The parsing is linear: a quadratic lookup takes hundreds of times
	// longer at this depth.
	if lookup := time.Since(start); lookup > 20*parsing+100*time.Millisecond {
		t.Errorf("lookup took %v, parsing %v", lookup, parsing)
	}
}

func TestInternalEntitiesAreExpanded(t *testing.T) {
	doc, err := Parse([]byte(`<!DOCTYPE svg [<!ENTITY e "red">]><svg xmlns="http://www.w3.org/2000/svg" fill="&e;"/>`), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.tree.Get("fill", ""); got != "red" {
		t.Errorf("fill = %q", got)
	}
}

func TestFontFaceRulesAddTheirFontsToTheConfiguration(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "resources"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(dir, "testfont.otf"))
	if err != nil {
		t.Fatal(err)
	}
	config := fonts.NewFontConfiguration()
	env := Env{Context: context.Background(), Fetcher: urls.NewDefaultFetcher(), FontConfig: config}
	_, err = Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><style>
		@font-face { font-family: "SVGFont"; src: url(testfont.otf) }
	</style></svg>`), urls.PathToURL(filepath.Join(dir, "font.svg")), env)
	if err != nil {
		t.Fatal(err)
	}
	face := config.Query(fonts.Description{Families: []string{"SVGFont"}}, "", 'A')
	if face == nil || !bytes.Equal(face.Raw, want) {
		t.Error("the font of the @font-face rule is not used for its family")
	}
}
