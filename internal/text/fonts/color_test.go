package fonts

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func TestColorTables(t *testing.T) {
	for _, tc := range []struct {
		file string
		want ColorTables
	}{
		{"testfont.otf", ColorTables{}},
		{"testemoji-sbix.ttf", ColorTables{PNG: true}},
		{"testemoji-cbdt.ttf", ColorTables{PNG: true}},
		{"testemoji-svg.ttf", ColorTables{SVG: true}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			face, err := NewFace(readResource(t, tc.file), 0)
			if err != nil {
				t.Fatal(err)
			}
			if got := face.Color(); got != tc.want {
				t.Errorf("Color() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestGlyphPNGUsesTheLargestStrike(t *testing.T) {
	// Glyph 3 is E and glyph 4 is F. The strikes are 20 and 64 px for sbix,
	// 16 and 32 for CBDT, and the images of F are twice as wide.
	for _, tc := range []struct {
		file         string
		size         int
		wide, narrow int
	}{
		{"testemoji-sbix.ttf", 64, 128, 64},
		{"testemoji-cbdt.ttf", 32, 64, 32},
	} {
		t.Run(tc.file, func(t *testing.T) {
			face, err := NewFace(readResource(t, tc.file), 0)
			if err != nil {
				t.Fatal(err)
			}
			for gid, width := range map[uint16]int{3: tc.narrow, 4: tc.wide} {
				data, w, h, ok := face.GlyphPNG(gid)
				if !ok {
					t.Fatalf("no image for glyph %d", gid)
				}
				if w != width || h != tc.size {
					t.Errorf("glyph %d is %dx%d, want %dx%d", gid, w, h, width, tc.size)
				}
				cfg, err := png.DecodeConfig(bytes.NewReader(data))
				if err != nil || cfg.Width != w || cfg.Height != h {
					t.Errorf("glyph %d data decodes to %+v (%v)", gid, cfg, err)
				}
			}
			for _, gid := range []uint16{0, 1, 2} {
				if _, _, _, ok := face.GlyphPNG(gid); ok {
					t.Errorf("glyph %d has an image", gid)
				}
			}
		})
	}
}

func TestGlyphSVG(t *testing.T) {
	face, err := NewFace(readResource(t, "testemoji-svg.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	doc, ok := face.GlyphSVG(3)
	if !ok {
		t.Fatal("no document for glyph 3")
	}
	// The root is not the glyph: its content is used from a defs element.
	for _, want := range []string{`viewBox="0 0 10 10"`, `<defs><g id="glyph3">`, `</g></defs><use href="#glyph3"/></svg>`} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("document %s lacks %q", doc, want)
		}
	}
	doc, ok = face.GlyphSVG(4)
	if !ok {
		t.Fatal("no document for glyph 4")
	}
	// The root is the glyph, and the em square is the viewBox.
	if want := `viewBox="0 0 1024 1024"`; !strings.Contains(string(doc), want) {
		t.Errorf("document %s lacks %q", doc, want)
	}
	if strings.Contains(string(doc), "<defs>") {
		t.Errorf("document %s has a defs element", doc)
	}
	if _, ok := face.GlyphSVG(1); ok {
		t.Error("glyph 1 has a document")
	}
}

func TestGlyphDocument(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
	}{
		{
			"prefixed root",
			`<?xml version="1.0"?><s:svg xmlns:s="http://www.w3.org/2000/svg"><s:g id="glyph7"/></s:svg>`,
			`<s:svg xmlns:s="http://www.w3.org/2000/svg" viewBox="0 0 1000 1000"><s:defs><s:g id="glyph7"/></s:defs><s:use href="#glyph7"/></s:svg>`,
		},
		{
			"empty root",
			`<svg xmlns="http://www.w3.org/2000/svg" viewBox="1 2 3 4"/>`,
			`<svg xmlns="http://www.w3.org/2000/svg" viewBox="1 2 3 4"><defs></defs><use href="#glyph7"/></svg>`,
		},
		{
			"root is the glyph",
			`<svg xmlns="http://www.w3.org/2000/svg" id="glyph7"><path d="M0 0"/></svg>`,
			`<svg xmlns="http://www.w3.org/2000/svg" id="glyph7" viewBox="0 0 1000 1000"><path d="M0 0"/></svg>`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := glyphDocument([]byte(tc.src), 7, 1000)
			if !ok || string(got) != tc.want {
				t.Errorf("glyphDocument() = %s, %v\nwant %s", got, ok, tc.want)
			}
		})
	}
	if _, ok := glyphDocument([]byte(`<svg>`), 7, 1000); ok {
		t.Error("glyphDocument() accepted an unclosed document")
	}
}
