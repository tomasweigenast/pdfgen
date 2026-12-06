package svg

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func TestImportRuleFailsTheDocument(t *testing.T) {
	_, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><style>@import "x.css"; rect{fill:red}</style><rect/></svg>`), "", Env{})
	if err == nil {
		t.Fatal("document with @import loaded")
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
