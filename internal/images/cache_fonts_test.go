package images

import (
	"context"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// fakeSVG stands for an SVG image.
type fakeSVG struct{ Image }

func TestCacheSharesSVGImagesOnlyWithTheSameFonts(t *testing.T) {
	decode := decodeSVG
	t.Cleanup(func() { decodeSVG = decode })
	decodeSVG = func([]byte, string, SVGEnv) (Image, error) { return &fakeSVG{}, nil }

	f := &fakeFetcher{resources: map[string]fakeResource{
		"a.svg": {"image/svg+xml", []byte("<svg/>"), nil},
		"a.png": {"image/png", readResource(t, "pattern.png"), nil},
	}}
	cache := NewCache()
	one, other := fonts.NewFontConfiguration(), fonts.NewFontConfiguration()
	getter := func(fc *fonts.FontConfiguration) Getter {
		return NewGetter(context.Background(), f, cache, Options{FontConfig: fc})
	}
	get := func(g Getter, url string) Image {
		t.Helper()
		img, err := g(url, "", OrientationFromImage)
		if err != nil || img == nil {
			t.Fatalf("get(%s) = %v, %v", url, img, err)
		}
		return img
	}

	svg := get(getter(one), "a.svg")
	if get(getter(one), "a.svg") != svg {
		t.Error("an SVG image is not shared by renderings with the same fonts")
	}
	if get(getter(other), "a.svg") == svg {
		t.Error("an SVG image is shared by renderings with other fonts")
	}
	if get(getter(one), "a.png") != get(getter(other), "a.png") {
		t.Error("a raster image is not shared by renderings with other fonts")
	}
}

// boundSVG is an SVG image that is told apart from its copies.
type boundSVG struct {
	Image
	bound bool
}

func (b *boundSVG) WithEnv(SVGEnv) Image { return &boundSVG{bound: true} }

// Renderings without a font configuration share the cached SVG image and
// draw their own copy of it, also when the image was parsed by another one.
func TestGetterBindsCachedSVGImagesWithoutFontConfiguration(t *testing.T) {
	decode := decodeSVG
	t.Cleanup(func() { decodeSVG = decode })
	decodeSVG = func([]byte, string, SVGEnv) (Image, error) { return &boundSVG{}, nil }

	f := &fakeFetcher{resources: map[string]fakeResource{
		"a.svg": {"image/svg+xml", []byte("<svg/>"), nil},
	}}
	cache := NewCache()
	var got []*boundSVG
	for range 3 {
		g := NewGetter(context.Background(), f, cache, Options{})
		img, err := g("a.svg", "", OrientationFromImage)
		if err != nil {
			t.Fatal(err)
		}
		b, ok := img.(*boundSVG)
		if !ok || !b.bound {
			t.Fatalf("render %d got %#v, not a copy bound to the rendering", len(got), img)
		}
		got = append(got, b)
	}
	if got[0] == got[1] || got[1] == got[2] {
		t.Error("renderings share the copy of an SVG image")
	}
}
