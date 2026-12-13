package draw_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"sort"
	"testing"
)

// emphasisFontCSS declares the font "emph": a 1000-unit em with an ascent of
// 800 and a descent of 200, in which every letter is a square filling the em
// box and each emphasis mark has a shape of its own, so pixel tests do not
// depend on the fonts of the system.
func emphasisFontCSS(t testing.TB) string {
	t.Helper()
	return "@font-face { font-family: emph; src: url(\"data:font/ttf;base64," +
		base64.StdEncoding.EncodeToString(emphasisFont()) + "\") }"
}

type point struct{ x, y int16 }

// rect is a rectangle contour, clockwise like the outer contours of
// TrueType, or counter-clockwise for holes.
func rect(x0, y0, x1, y1 int16, hole bool) []point {
	if hole {
		return []point{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
	}
	return []point{{x0, y0}, {x0, y1}, {x1, y1}, {x1, y0}}
}

type testGlyph struct {
	r        rune
	advance  uint16
	contours [][]point
}

func emphasisGlyphs() []testGlyph {
	square := [][]point{rect(0, -200, 1000, 800, false)}
	mark := func(r rune, c ...[]point) testGlyph { return testGlyph{r, 1000, c} }
	tri := func(hole bool, a, b, c point) []point {
		if hole {
			return []point{a, c, b}
		}
		return []point{a, b, c}
	}
	g := []testGlyph{{0, 1000, nil}}
	for _, r := range "abcdefghijklmnopqrstuvwxyz.,!#%&@§¶" {
		g = append(g, testGlyph{r, 1000, square})
	}
	g = append(g,
		testGlyph{' ', 1000, nil},
		testGlyph{' ', 1000, nil},
		testGlyph{'中', 1000, square}, testGlyph{'文', 1000, square},
		testGlyph{'א', 1000, square}, testGlyph{'ב', 1000, square},
		// The ellipsis: three small squares on the baseline, so it never
		// depends on a fallback font.
		testGlyph{'…', 1000, [][]point{
			rect(100, 0, 300, 200, false), rect(400, 0, 600, 200, false), rect(700, 0, 900, 200, false)}},
		// A combining acute accent: a small square over the base, with no
		// advance.
		testGlyph{'́', 0, [][]point{rect(300, 850, 700, 950, false)}},
		// dot
		mark('•', rect(300, 100, 700, 500, false)),
		mark('◦', rect(300, 100, 700, 500, false), rect(400, 200, 600, 400, true)),
		// circle
		mark('●', rect(100, -100, 900, 700, false)),
		mark('○', rect(100, -100, 900, 700, false), rect(300, 100, 700, 500, true)),
		// double circle
		mark('◉', rect(100, -100, 900, 700, false), rect(200, 0, 800, 600, true), rect(300, 100, 700, 500, false)),
		mark('◎', rect(100, -100, 900, 700, false), rect(200, 0, 800, 600, true),
			rect(300, 100, 700, 500, false), rect(400, 200, 600, 400, true)),
		// triangle
		mark('▲', tri(false, point{100, -100}, point{500, 700}, point{900, -100})),
		mark('△', tri(false, point{100, -100}, point{500, 700}, point{900, -100}),
			tri(true, point{300, 0}, point{500, 400}, point{700, 0})),
		// sesame
		mark('﹅', rect(400, -100, 600, 700, false)),
		mark('﹆', rect(400, -100, 600, 700, false), rect(450, 0, 550, 600, true)),
	)
	return g
}

// emphasisFont builds the TrueType font of emphasisFontCSS.
func emphasisFont() []byte {
	glyphs := emphasisGlyphs()
	be := binary.BigEndian
	put := func(b *bytes.Buffer, v ...any) {
		for _, x := range v {
			_ = binary.Write(b, be, x)
		}
	}
	pad := func(b *bytes.Buffer) {
		for b.Len()%4 != 0 {
			b.WriteByte(0)
		}
	}

	var glyf, loca, hmtx bytes.Buffer
	maxPoints, maxContours := 0, 0
	for _, g := range glyphs {
		put(&loca, uint32(glyf.Len()))
		if len(g.contours) == 0 {
			put(&hmtx, g.advance, int16(0))
			continue
		}
		minX, minY, maxX, maxY := int16(32767), int16(32767), int16(-32768), int16(-32768)
		var ends []uint16
		var pts []point
		for _, c := range g.contours {
			pts = append(pts, c...)
			ends = append(ends, uint16(len(pts)-1))
			for _, p := range c {
				minX, minY = min(minX, p.x), min(minY, p.y)
				maxX, maxY = max(maxX, p.x), max(maxY, p.y)
			}
		}
		// The left side bearing is the left edge of the outline, or the
		// rasterizer moves the glyph.
		put(&hmtx, g.advance, minX)
		maxPoints, maxContours = max(maxPoints, len(pts)), max(maxContours, len(ends))
		put(&glyf, int16(len(ends)), minX, minY, maxX, maxY)
		put(&glyf, ends)
		put(&glyf, uint16(0))
		for range pts {
			glyf.WriteByte(1) // on curve, 16-bit deltas
		}
		var px, py int16
		for _, p := range pts {
			put(&glyf, p.x-px)
			px = p.x
		}
		for _, p := range pts {
			put(&glyf, p.y-py)
			py = p.y
		}
		pad(&glyf)
	}
	put(&loca, uint32(glyf.Len()))

	// cmap, format 4: one segment per character.
	type seg struct{ code, gid uint16 }
	var segs []seg
	for i, g := range glyphs {
		if g.r != 0 {
			segs = append(segs, seg{uint16(g.r), uint16(i)})
		}
	}
	sort.Slice(segs, func(i, j int) bool { return segs[i].code < segs[j].code })
	segs = append(segs, seg{0xFFFF, 0})
	n := uint16(len(segs))
	var sub bytes.Buffer
	put(&sub, uint16(4), uint16(16+8*n), uint16(0), n*2, uint16(0), uint16(0), uint16(0))
	for _, s := range segs {
		put(&sub, s.code)
	}
	put(&sub, uint16(0))
	for _, s := range segs {
		put(&sub, s.code)
	}
	for _, s := range segs {
		if s.code == 0xFFFF {
			put(&sub, uint16(1))
		} else {
			put(&sub, s.gid-s.code)
		}
	}
	for range segs {
		put(&sub, uint16(0))
	}
	var cmap bytes.Buffer
	put(&cmap, uint16(0), uint16(1), uint16(3), uint16(1), uint32(12))
	cmap.Write(sub.Bytes())

	var head, hhea, maxp, post bytes.Buffer
	put(&head, uint32(0x00010000), uint32(0x00010000), uint32(0), uint32(0x5F0F3CF5), uint16(0), uint16(1000),
		uint64(0), uint64(0), int16(0), int16(-200), int16(1000), int16(950),
		uint16(0), uint16(8), int16(2), int16(1), int16(0))
	put(&hhea, uint32(0x00010000), int16(800), int16(-200), int16(0), uint16(1000), int16(0), int16(0), int16(1000),
		int16(1), int16(0), int16(0), [4]int16{}, int16(0), uint16(len(glyphs)))
	put(&maxp, uint32(0x00010000), uint16(len(glyphs)), uint16(maxPoints), uint16(maxContours),
		uint16(0), uint16(0), uint16(2), uint16(0), uint16(0), uint16(0), uint16(0), uint16(0), uint16(0), uint16(0), uint16(0))
	put(&post, uint32(0x00030000), uint32(0), int16(-100), int16(50), uint32(0), uint32(0), uint32(0), uint32(0), uint32(0))

	var name bytes.Buffer
	names := []struct {
		id  uint16
		str string
	}{{1, "emph"}, {2, "Regular"}, {4, "emph"}, {6, "emph"}}
	var strs bytes.Buffer
	put(&name, uint16(0), uint16(len(names)), uint16(6+12*len(names)))
	for _, nm := range names {
		units := make([]byte, 0, 2*len(nm.str))
		for _, r := range nm.str {
			units = append(units, byte(r>>8), byte(r))
		}
		put(&name, uint16(3), uint16(1), uint16(0x409), nm.id, uint16(len(units)), uint16(strs.Len()))
		strs.Write(units)
	}
	name.Write(strs.Bytes())

	tables := []struct {
		tag  string
		data []byte
	}{
		{"cmap", cmap.Bytes()}, {"glyf", glyf.Bytes()}, {"head", head.Bytes()}, {"hhea", hhea.Bytes()},
		{"hmtx", hmtx.Bytes()}, {"loca", loca.Bytes()}, {"maxp", maxp.Bytes()}, {"name", name.Bytes()}, {"post", post.Bytes()},
	}
	var out bytes.Buffer
	put(&out, uint32(0x00010000), uint16(len(tables)), uint16(64), uint16(2), uint16(len(tables)*16-64))
	offset := 12 + 16*len(tables)
	var body bytes.Buffer
	for _, tb := range tables {
		put(&out, []byte(tb.tag), uint32(0), uint32(offset+body.Len()), uint32(len(tb.data)))
		body.Write(tb.data)
		pad(&body)
	}
	out.Write(body.Bytes())
	return out.Bytes()
}
