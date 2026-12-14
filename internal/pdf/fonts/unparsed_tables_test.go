package fonts_test

import (
	"encoding/binary"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

const wholeFontWarning = "embedding the whole font"

// editTables returns the standalone sfnt data with its tables changed by
// edit. Table checksums are left at zero: no reader checks them.
func editTables(t *testing.T, data []byte, edit func(tables map[string][]byte)) []byte {
	t.Helper()
	n := int(binary.BigEndian.Uint16(data[4:]))
	tables := map[string][]byte{}
	for i := 0; i < n; i++ {
		rec := data[12+16*i:]
		off, length := binary.BigEndian.Uint32(rec[8:]), binary.BigEndian.Uint32(rec[12:])
		tables[string(rec[:4])] = data[off : off+length]
	}
	edit(tables)
	tags := make([]string, 0, len(tables))
	for tag := range tables {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	out := make([]byte, 12+16*len(tags))
	copy(out, data[:4])
	binary.BigEndian.PutUint16(out[4:], uint16(len(tags)))
	for i, tag := range tags {
		rec := out[12+16*i:]
		copy(rec, tag)
		binary.BigEndian.PutUint32(rec[8:], uint32(len(out)))
		binary.BigEndian.PutUint32(rec[12:], uint32(len(tables[tag])))
		out = append(out, tables[tag]...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	return out
}

func be16(v ...uint16) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint16(b, x)
	}
	return b
}

// brokenCapsFonts are testcaps.ttf with a cmap subtable of format 2 or a kern
// subtable whose length does not cover its pairs, tables the font parser
// rejects. The kern pairs do not compress, so a PDF that embeds the whole
// font is large.
func brokenCapsFonts(t *testing.T) map[string][]byte {
	t.Helper()
	data, err := os.ReadFile(testutil.ResourcePath(t, "caps/testcaps.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{
		"cmap format 2": editTables(t, data, func(tables map[string][]byte) {
			// A Korean Mac (1, 3) high-byte mapping subtable before the
			// existing Windows Unicode one, which is kept.
			cmap := tables["cmap"]
			var format4 []byte
			for i := 0; i < int(binary.BigEndian.Uint16(cmap[2:])); i++ {
				rec := cmap[4+8*i:]
				if binary.BigEndian.Uint16(rec) == 3 {
					off := binary.BigEndian.Uint32(rec[4:])
					format4 = cmap[off : off+uint32(binary.BigEndian.Uint16(cmap[off+2:]))]
				}
			}
			format2 := be16(2, 6+512+8+512, 0)
			format2 = append(format2, make([]byte, 512)...)
			format2 = append(format2, be16(0, 256, 0, 2)...)
			format2 = append(format2, make([]byte, 512)...)
			c := be16(0, 2, 1, 3, 0, 20, 3, 1)
			c = binary.BigEndian.AppendUint32(c, uint32(20+len(format2)))
			c = append(c, format2...)
			tables["cmap"] = append(c, format4...)
			tables["junk"] = noise(16 << 10)
		}),
		"kern bad length": editTables(t, data, func(tables map[string][]byte) {
			const pairs = 4000
			kern := be16(0, 1, 0, 14, 0x0001, pairs, 0, 0, 0)
			tables["kern"] = append(kern, noise(6*pairs)...)
		}),
	}
}

// noise returns n bytes that do not compress.
func noise(n int) []byte {
	b := make([]byte, n)
	x := uint32(2463534242)
	for i := range b {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		b[i] = byte(x)
	}
	return b
}

func TestFontsWithTablesTheParserRejectsAreSubset(t *testing.T) {
	testutil.RequireGhostscript(t)
	for name, data := range brokenCapsFonts(t) {
		t.Run(name, func(t *testing.T) {
			logs := testutil.CaptureLogs(t)
			face, err := textfonts.NewFace(data, 0)
			if err != nil {
				t.Fatal(err)
			}
			pdf := buildPDF(t, 10, 8, fonts.BuildOptions{}, fonts.NewRegistry(false), func(s *stream.Stream) {
				drawText(s, face, 10, 0, 8, "Pp")
			})
			for _, line := range logs.Lines() {
				if strings.Contains(line, wholeFontWarning) {
					t.Errorf("logged %q", line)
				}
			}
			if len(pdf) > 8<<10 {
				t.Errorf("the PDF is %d bytes, want at most 8 KiB", len(pdf))
			}
			testutil.AssertPixelsPDF(t, `
				_KKK______
				_KKK______
				_KKK______
				_KKK______
				_KKK__KKK_
				_KKK__KKK_
				_KKK__KKK_
				_KKK__KKK_
			`, pdf)
			validate(t, pdf)
		})
	}
}

func TestMacFontsWithTablesTheParserRejectsAreSubset(t *testing.T) {
	for _, mf := range []struct {
		path  string
		index int
		text  string
	}{
		{"/System/Library/Fonts/Supplemental/AppleMyungjo.ttf", 0, "한국어 텍스트"},
		{"/System/Library/Fonts/Helvetica.ttc", 0, "Hello, World"},
		{"/System/Library/Fonts/Supplemental/GillSans.ttc", 0, "Hello, World"},
	} {
		t.Run(mf.path, func(t *testing.T) {
			data, err := os.ReadFile(mf.path)
			if err != nil {
				t.Skip(err)
			}
			logs := testutil.CaptureLogs(t)
			face, err := textfonts.NewFace(data, mf.index)
			if err != nil {
				t.Fatal(err)
			}
			pdf := buildPDF(t, 200, 40, fonts.BuildOptions{}, fonts.NewRegistry(false), func(s *stream.Stream) {
				drawText(s, face, 16, 0, 30, mf.text)
			})
			for _, line := range logs.Lines() {
				if strings.Contains(line, wholeFontWarning) {
					t.Errorf("logged %q", line)
				}
			}
			if len(pdf) > 64<<10 {
				t.Errorf("the PDF is %d bytes, want at most 64 KiB", len(pdf))
			}
		})
	}
}
