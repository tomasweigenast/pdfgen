package fonts

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"reflect"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

// numGlyphs returns the glyph count of the maxp table of a face.
func numGlyphs(t testing.TB, f *Face) int {
	t.Helper()
	maxp, err := f.loader.RawTable(opentype.MustNewTag("maxp"))
	if err != nil || len(maxp) < 6 {
		t.Fatalf("maxp: %v", err)
	}
	return int(binary.BigEndian.Uint16(maxp[4:]))
}

// outlineDigest hashes the outline and the extents of the n glyphs of a face,
// and of one glyph past the last.
func outlineDigest(f *font.Face, n int) string {
	h := sha256.New()
	put := func(v ...any) {
		for _, x := range v {
			switch x := x.(type) {
			case float32:
				_ = binary.Write(h, binary.BigEndian, math.Float32bits(x))
			default:
				_ = binary.Write(h, binary.BigEndian, x)
			}
		}
	}
	for gid := 0; gid <= n; gid++ {
		outline, ok := f.GlyphDataOutline(font.GID(gid))
		put(ok, int32(len(outline.Segments)))
		for _, s := range outline.Segments {
			put(uint8(s.Op))
			for _, p := range s.Args {
				put(p.X, p.Y)
			}
		}
		ext, ok := f.GlyphExtents(font.GID(gid))
		put(ok, ext.XBearing, ext.YBearing, ext.Width, ext.Height)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// truncatedGlyf returns data with its glyf table shortened to half.
func truncatedGlyf(t *testing.T, data []byte) []byte {
	t.Helper()
	out := bytes.Clone(data)
	for i := 0; i < int(binary.BigEndian.Uint16(out[4:])); i++ {
		rec := out[12+16*i:]
		if string(rec[:4]) == "glyf" {
			binary.BigEndian.PutUint32(rec[12:], binary.BigEndian.Uint32(rec[12:])/2)
			return out
		}
	}
	t.Fatal("no glyf table")
	return nil
}

// The TrueType outlines and extents of simple, composite and variable glyphs
// do not change, nor do they when the glyf table is invalid.
func TestGlyfOutlinesAreStable(t *testing.T) {
	caps := readResource(t, "caps/testcaps.ttf")
	slnt := mustRead(t, "var-slnt.ttf")
	for _, tc := range []struct {
		name string
		data []byte
		vars []font.Variation
		want string
	}{
		{"simple", caps, nil, "44da000b21cee41829e6372248cd58064b1127084aa8fd703b53898f6e5da585"},
		{"color", readResource(t, "testemoji-colr.ttf"), nil, "dd316abaa4ec75d0306825bf429fed962f98105c8fa65d104d5d26f21e0cdc46"},
		{"composite", compositeFont([][]uint16{nil, {2, 3}, {3}, nil, {1}}), nil, "4497e19aa0596b7719e1d1befa49e50c4bfe01d12af8ad396bf95e335466c4e2"},
		{"variable", slnt, nil, "936b249afbdc0d1d8581f8e410a1df12eba08db3029c27b9ce4ed96888e8a519"},
		{"variable instance", slnt, []font.Variation{{Tag: opentype.MustNewTag("slnt"), Value: -10}}, "17bea73ea20623d92a263378b48759effecd8a8dce54305a139660c6e90ed244"},
		{"truncated glyf", truncatedGlyf(t, caps), nil, "d6adee5297740696cddfab4ecb8fa53a1960b50629e2c8b38730891cc93cf60c"},
	} {
		face, err := NewFace(tc.data, 0)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if tc.vars != nil {
			face = face.Instance(tc.vars)
		}
		if got := outlineDigest(face.GoText, numGlyphs(t, face)); got != tc.want {
			t.Errorf("%s: outline digest %s, want %s", tc.name, got, tc.want)
		}
	}
}

// Instances of a variable face share its font, and with it the decoded
// glyphs: shaping and outline queries on instances used by several
// goroutines see the same results as alone. Run with -race.
func TestGlyfOutlinesConcurrent(t *testing.T) {
	data := mustRead(t, "var-slnt.ttf")
	varSets := [][]font.Variation{nil, {{Tag: opentype.MustNewTag("slnt"), Value: -10}}}
	const text = "Concurrent glyphs"
	alone, err := NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	n := numGlyphs(t, alone)
	var wantDigests, wantAdvances []string
	for _, vars := range varSets {
		inst := alone.Instance(vars)
		wantDigests = append(wantDigests, outlineDigest(inst.GoText, n))
		wantAdvances = append(wantAdvances, fmt.Sprint(glyphAdvances(inst, 16, text)))
	}

	shared, err := NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		inst := shared.Instance(varSets[w%len(varSets)])
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := fmt.Sprint(glyphAdvances(inst, 16, text)); got != wantAdvances[w%len(varSets)] {
				t.Errorf("advances %s, want %s", got, wantAdvances[w%len(varSets)])
			}
			if got := outlineDigest(inst.GoText, n); got != wantDigests[w%len(varSets)] {
				t.Errorf("outline digest %s, want %s", got, wantDigests[w%len(varSets)])
			}
		}()
	}
	wg.Wait()
}

// A glyph whose variation data is malformed keeps its default outline, and
// the other glyphs of the font still vary.
func TestGvarMalformedGlyphOnlyLosesItsVariations(t *testing.T) {
	data := mustRead(t, "var-slnt.ttf")
	vars := []font.Variation{{Tag: opentype.MustNewTag("slnt"), Value: -10}}
	outline := func(data []byte, vars []font.Variation, gid int) []font.Segment {
		face, err := NewFace(data, 0)
		if err != nil {
			t.Fatal(err)
		}
		if vars != nil {
			face = face.Instance(vars)
		}
		o, _ := face.GoText.GlyphDataOutline(font.GID(gid))
		return o.Segments
	}

	start, length := sfntTableRange(t, data, "gvar")
	gvar := data[start : start+length]
	count := int(binary.BigEndian.Uint16(gvar[12:]))
	long := binary.BigEndian.Uint16(gvar[14:])&1 != 0
	array := int(binary.BigEndian.Uint32(gvar[16:]))
	offset := func(g int) int {
		if long {
			return array + int(binary.BigEndian.Uint32(gvar[20+4*g:]))
		}
		return array + 2*int(binary.BigEndian.Uint16(gvar[20+2*g:]))
	}
	var varied []int
	for g := 0; g < count; g++ {
		if offset(g+1)-offset(g) > 8 && !reflect.DeepEqual(outline(data, vars, g), outline(data, nil, g)) {
			varied = append(varied, g)
		}
	}
	if len(varied) < 2 {
		t.Fatalf("glyphs with variations: %v", varied)
	}
	target, other := varied[0], varied[1]

	broken := bytes.Clone(data)
	serialized := offset(target) + int(binary.BigEndian.Uint16(gvar[offset(target)+2:]))
	for i := serialized; i < offset(target+1) && i < serialized+4; i++ {
		broken[start+i] = 0xFF
	}
	if _, err := NewFace(broken, 0); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(outline(broken, vars, target), outline(data, nil, target)) {
		t.Errorf("glyph %d with malformed variations differs from its default outline", target)
	}
	if !reflect.DeepEqual(outline(broken, vars, other), outline(data, vars, other)) {
		t.Errorf("glyph %d lost its variations", other)
	}
}
