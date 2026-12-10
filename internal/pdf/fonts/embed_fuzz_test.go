package fonts

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// baseFontName is what BaseFont and FontName may be: a subset tag and a
// family made of characters that need no escaping in a PDF name (ISO
// 32000-1 sections 7.3.5 and 9.6.4).
var baseFontName = regexp.MustCompile(`^[A-Z]{6}\+[A-Za-z0-9-]+$`)

var discardLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

var toUnicodeEntry = regexp.MustCompile(`^<([0-9a-f]{4})> <([0-9a-f]*)>$`)

// embedFuzzFonts are the seeds of FuzzEmbedFont: CFF, CID-keyed CFF, bitmap,
// color and variable fonts.
var embedFuzzFonts = []string{
	"../../../testdata/resources/testfont.otf",
	"../../../testdata/resources/testfont.otb",
	"../../../testdata/resources/testemoji-colr.ttf",
	"subset/testdata/cid.otf",
	"subset/testdata/variable.ttf",
	"subset/testdata/variable.otf",
}

// embedFont draws the glyphs given by pairs of bytes of glyphs, with the
// runes of text as their text, and some runes as missing characters, then
// writes the fonts.
func embedFont(t *testing.T, face *textfonts.Face, full bool, glyphs []byte, text string) (*Font, []byte) {
	r := NewRegistry(full)
	r.Logger = discardLogger
	f := r.Add(face)
	runes := []rune(text)
	for i := 0; i+1 < len(glyphs); i += 2 {
		gid := binary.BigEndian.Uint16(glyphs[i:])
		if f.glyphCount > 0 {
			gid %= uint16(min(f.glyphCount, 0xFFFF))
		}
		cid := f.CID(gid)
		if len(runes) > 0 {
			r := runes[(i/2)%len(runes)]
			if i%6 == 4 {
				f.MissingCID(r, 600)
				continue
			}
			f.SetText(cid, string(r)+string(runes[:min(len(runes), i%3)]))
		}
		f.LogicalWidth(cid, 16)
	}
	pdf := writer.New()
	dict, err := r.Build(pdf, BuildOptions{Compress: false, PDFVersion: "1.4"})
	if err != nil {
		return f, nil
	}
	pdf.AddPage(writer.NewDict("Type", writer.Name("Page"), "Resources", writer.NewDict("Font", dict)))
	var out bytes.Buffer
	if err := pdf.Write(&out, writer.WriteOptions{}); err != nil {
		t.Fatalf("writing the PDF: %v", err)
	}
	return f, out.Bytes()
}

func FuzzEmbedFont(f *testing.F) {
	for _, name := range embedFuzzFonts {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data, []byte{0, 1, 0, 2, 0, 3, 0, 1, 0, 9}, "fí\U0001F600", false)
		f.Add(data, []byte{0, 4, 0, 0, 0, 7}, "x", true)
	}
	f.Fuzz(func(t *testing.T, data, glyphs []byte, text string, full bool) {
		if len(data) > 1<<20 || len(glyphs) > 512 {
			t.Skip()
		}
		face, err := textfonts.NewFace(data, 0)
		if err != nil {
			return
		}
		font, pdf := embedFont(t, face, full, glyphs, text)
		if !baseFontName.MatchString(font.BaseFont()) {
			t.Fatalf("BaseFont %q needs escaping", font.BaseFont())
		}
		if pdf == nil {
			return
		}
		if !bytes.Contains(pdf, []byte("/BaseFont /"+font.BaseFont())) {
			t.Fatalf("BaseFont %q missing from the PDF", font.BaseFont())
		}
		if _, again := embedFont(t, face, full, glyphs, text); !bytes.Equal(pdf, again) {
			t.Fatal("embedding the same glyphs twice gives different files")
		}

		widths, texts := font.tables(full)
		checkWidthsArray(t, widthsArray(widths), widths)
		checkToUnicode(t, toUnicodeCMap(texts), texts)
	})
}

// checkWidthsArray checks that w, a /W array, gives exactly widths.
func checkWidthsArray(t *testing.T, w writer.Array, widths map[uint16]float64) {
	t.Helper()
	got := map[uint16]float64{}
	if len(w)%2 != 0 {
		t.Fatalf("/W of %d items", len(w))
	}
	for i := 0; i < len(w); i += 2 {
		first, ok1 := w[i].(writer.Int)
		run, ok2 := w[i+1].(writer.Array)
		if !ok1 || !ok2 || len(run) == 0 {
			t.Fatalf("/W item %d is not a code and a list of widths", i)
		}
		for j, v := range run {
			cid := int(first) + j
			if cid > maxCID {
				t.Fatalf("/W code %d", cid)
			}
			if _, dup := got[uint16(cid)]; dup {
				t.Fatalf("/W gives code %d twice", cid)
			}
			got[uint16(cid)] = float64(v.(writer.Real))
		}
	}
	if len(got) != len(widths) {
		t.Fatalf("/W gives %d codes, want %d", len(got), len(widths))
	}
	for cid, v := range widths {
		if g, ok := got[cid]; !ok || g != v {
			t.Fatalf("/W width of %d = %v, want %v", cid, g, v)
		}
	}
}

// checkToUnicode checks that cmap maps exactly the codes of texts to their
// text in UTF-16BE.
func checkToUnicode(t *testing.T, cmap []byte, texts map[uint16]string) {
	t.Helper()
	got := map[uint16]string{}
	inChars := false
	for _, line := range strings.Split(string(cmap), "\n") {
		switch {
		case strings.HasSuffix(line, " beginbfchar"):
			inChars = true
			continue
		case line == "endbfchar":
			inChars = false
			continue
		case !inChars:
			continue
		}
		m := toUnicodeEntry.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("ToUnicode entry %q", line)
		}
		cid, _ := strconv.ParseUint(m[1], 16, 16)
		raw, err := hex.DecodeString(m[2])
		if err != nil || len(raw)%2 != 0 {
			t.Fatalf("ToUnicode entry %q", line)
		}
		units := make([]uint16, len(raw)/2)
		for i := range units {
			units[i] = binary.BigEndian.Uint16(raw[2*i:])
		}
		if _, dup := got[uint16(cid)]; dup {
			t.Fatalf("ToUnicode maps code %d twice", cid)
		}
		got[uint16(cid)] = string(utf16.Decode(units))
	}
	if len(got) != len(texts) {
		t.Fatalf("ToUnicode maps %d codes, want %d", len(got), len(texts))
	}
	for cid, s := range texts {
		// Invalid UTF-8 is copied as U+FFFD.
		if want := string([]rune(s)); got[cid] != want {
			t.Fatalf("ToUnicode text of %d = %q, want %q", cid, got[cid], want)
		}
	}
}
