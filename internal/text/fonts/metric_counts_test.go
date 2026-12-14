package fonts

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

// numLongMetricsOffset is the position of numberOfHMetrics (numOfLongVerMetrics
// for vhea) in the 36-byte hhea and vhea headers.
const numLongMetricsOffset = 34

// rebuildFont rewrites a repo font with the given table edits: a nil content
// removes the table, other content replaces or adds it.
func rebuildFont(t *testing.T, raw []byte, edits map[string][]byte) []byte {
	t.Helper()
	ld, err := opentype.NewLoader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	content := map[opentype.Tag][]byte{}
	for _, tag := range ld.Tables() {
		data, err := ld.RawTable(tag)
		if err != nil {
			t.Fatal(err)
		}
		content[tag] = data
	}
	for name, data := range edits {
		if data == nil {
			delete(content, opentype.MustNewTag(name))
		} else {
			content[opentype.MustNewTag(name)] = data
		}
	}
	var tables []opentype.Table
	for tag, data := range content {
		tables = append(tables, opentype.Table{Tag: tag, Content: data})
	}
	for i := range tables { // sorted by tag, as the writer requires
		for j := i + 1; j < len(tables); j++ {
			if tables[j].Tag < tables[i].Tag {
				tables[i], tables[j] = tables[j], tables[i]
			}
		}
	}
	return opentype.WriteOpentype(tables, opentype.TrueType)
}

// metricFixture builds a font whose hhea and vhea declare the given long
// metric counts. The metrics tables are large enough for any count used.
func metricFixture(t *testing.T, hCount, vCount int, dropMetrics ...string) []byte {
	t.Helper()
	raw := readResource(t, "caps/testcaps.ttf")
	ld, err := opentype.NewLoader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	hhea, err := ld.RawTable(opentype.MustNewTag("hhea"))
	if err != nil {
		t.Fatal(err)
	}
	hhea = bytes.Clone(hhea)
	be.PutUint16(hhea[numLongMetricsOffset:], uint16(hCount))
	vhea := make([]byte, 36)
	be.PutUint32(vhea, 0x00011000)
	be.PutUint16(vhea[numLongMetricsOffset:], uint16(vCount))
	edits := map[string][]byte{"hhea": hhea, "vhea": vhea, "vmtx": make([]byte, 1<<16)}
	for _, name := range dropMetrics {
		edits[name] = nil
	}
	return rebuildFont(t, raw, edits)
}

func maxpGlyphs(t *testing.T, raw []byte) int {
	t.Helper()
	start, _ := sfntTableRange(t, raw, "maxp")
	return int(be.Uint16(raw[start+4:]))
}

func TestConflictingMetricCountsRejectedByBothLoaders(t *testing.T) {
	n := maxpGlyphs(t, readResource(t, "caps/testcaps.ttf"))
	cases := []struct {
		name         string
		h, v         int
		drop         []string
		wantErr      string
		wantRejected bool
	}{
		{name: "consistent", h: n, v: n},
		{name: "few long metrics", h: 1, v: 1},
		{name: "hhea zero", h: 0, v: n, wantRejected: true, wantErr: "hhea"},
		{name: "vhea zero", h: n, v: 0, wantRejected: true, wantErr: "vhea"},
		{name: "hhea above maxp", h: n + 1, v: n, wantRejected: true, wantErr: "hhea"},
		{name: "vhea above maxp", h: n, v: n + 1, wantRejected: true, wantErr: "vhea"},
		{name: "zero hhea without hmtx falls back", h: 0, v: n, drop: []string{"hmtx"}},
		{name: "zero vhea without vmtx falls back", h: n, v: 0, drop: []string{"vmtx"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := metricFixture(t, tc.h, tc.v, tc.drop...)
			ld, err := opentype.NewLoader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			_, loadErr := font.NewFont(ld)
			validateErr := font.ValidateFont(ld)
			// ValidateMetrics is what the font index scan applies to each face.
			scanErr := font.ValidateMetrics(ld)
			if (loadErr != nil) != tc.wantRejected || (validateErr != nil) != tc.wantRejected || (scanErr != nil) != tc.wantRejected {
				t.Fatalf("NewFont returned %v, ValidateFont %v, ValidateMetrics %v, want rejected=%v", loadErr, validateErr, scanErr, tc.wantRejected)
			}
			if tc.wantRejected {
				for _, err := range []error{loadErr, validateErr, scanErr} {
					if !strings.Contains(err.Error(), "malformed font tables: "+tc.wantErr) {
						t.Errorf("error %q does not name %s", err, tc.wantErr)
					}
				}
			}
		})
	}
}

// setTableLength rewrites the directory length of a table.
func setTableLength(t *testing.T, data []byte, tag string, length uint32) {
	t.Helper()
	n := int(be.Uint16(data[4:]))
	for i := range n {
		rec := data[12+16*i:]
		if string(rec[:4]) == tag {
			be.PutUint32(rec[12:], length)
			return
		}
	}
	t.Fatalf("table %q not found", tag)
}

// An unreadable metrics table is dropped by NewFont, so validation must not
// reject the face over a header count that would never be used.
func TestUnreadableMetricsTableFallsBack(t *testing.T) {
	n := maxpGlyphs(t, readResource(t, "caps/testcaps.ttf"))
	for _, tag := range []string{"hmtx", "vmtx"} {
		t.Run(tag, func(t *testing.T) {
			h, v := n, n
			if tag == "hmtx" {
				h = 0
			} else {
				v = 0
			}
			data := metricFixture(t, h, v)
			setTableLength(t, data, tag, 1<<30)
			ld, err := opentype.NewLoader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := font.NewFont(ld); err != nil {
				t.Fatalf("NewFont rejected the face: %v", err)
			}
			if err := font.ValidateFont(ld); err != nil {
				t.Errorf("ValidateFont rejected the face: %v", err)
			}
			if err := font.ValidateMetrics(ld); err != nil {
				t.Errorf("ValidateMetrics rejected the face: %v", err)
			}
		})
	}
}

// An empty metrics table placed at the end of the file fails to read from an
// in-memory source, which makes NewFont drop it.
func TestEmptyMetricsTableAtEndOfFileFallsBack(t *testing.T) {
	n := maxpGlyphs(t, readResource(t, "caps/testcaps.ttf"))
	data := metricFixture(t, 0, n)
	recs := int(be.Uint16(data[4:]))
	for i := range recs {
		rec := data[12+16*i:]
		if string(rec[:4]) == "hmtx" {
			be.PutUint32(rec[8:], uint32(len(data)))
			be.PutUint32(rec[12:], 0)
		}
	}
	ld, err := opentype.NewLoader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := font.NewFont(ld); err != nil {
		t.Fatalf("NewFont rejected the face: %v", err)
	}
	if err := font.ValidateFont(ld); err != nil {
		t.Errorf("ValidateFont rejected the face: %v", err)
	}
	if err := font.ValidateMetrics(ld); err != nil {
		t.Errorf("ValidateMetrics rejected the face: %v", err)
	}
}

type readSizeRecorder struct {
	*bytes.Reader
	largest int
}

func (r *readSizeRecorder) ReadAt(p []byte, off int64) (int, error) {
	r.largest = max(r.largest, len(p))
	return r.Reader.ReadAt(p, off)
}

// A header table of any declared size must not be loaded to check its count.
func TestMetricValidationBoundsHeaderReads(t *testing.T) {
	n := maxpGlyphs(t, readResource(t, "caps/testcaps.ttf"))
	raw := metricFixture(t, 0, n)
	ld, err := opentype.NewLoader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	hhea, err := ld.RawTable(opentype.MustNewTag("hhea"))
	if err != nil {
		t.Fatal(err)
	}
	big := append(bytes.Clone(hhea), make([]byte, 4<<20)...)
	data := rebuildFont(t, raw, map[string][]byte{"hhea": big})
	reader := &readSizeRecorder{Reader: bytes.NewReader(data)}
	ld, err = opentype.NewLoader(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := font.ValidateFont(ld); err == nil {
		t.Fatal("ValidateFont accepted a zero long metric count")
	}
	if err := font.ValidateMetrics(ld); err == nil {
		t.Fatal("ValidateMetrics accepted a zero long metric count")
	}
	if reader.largest >= 1<<20 {
		t.Errorf("validation read %d bytes at once from a header table", reader.largest)
	}
}

func BenchmarkValidateFont(b *testing.B) {
	raw := readResource(b, "caps/testcaps.ttf")
	ld, err := opentype.NewLoader(bytes.NewReader(raw))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := font.ValidateFont(ld); err != nil {
			b.Fatal(err)
		}
	}
}

func TestWOFFMetricValidationMatchesNewFont(t *testing.T) {
	n := maxpGlyphs(t, readResource(t, "caps/testcaps.ttf"))
	for _, tc := range []struct {
		name           string
		corrupt        bool
		declaredLength uint32
		wantRejected   bool
	}{
		{name: "readable compressed metrics", wantRejected: true},
		{name: "corrupt compressed metrics", corrupt: true},
		{name: "corrupt compressed metrics with large declared length", corrupt: true, declaredLength: 17 << 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sfnt := metricFixture(t, n, 0)
			head, length := sfntTableRange(t, sfnt, "head")
			header := bytes.Clone(sfnt[head : head+length])
			// The head checksum is calculated with checkSumAdjustment cleared.
			clear(header[8:12])
			data := woffOf(t, rebuildFont(t, sfnt, map[string][]byte{"head": header}))
			var record []byte
			for i := range int(be.Uint16(data[12:])) {
				entry := data[44+20*i:][:20]
				if string(entry[:4]) == "vmtx" {
					record = entry
					break
				}
			}
			if record == nil || be.Uint32(record[8:]) >= be.Uint32(record[12:]) {
				t.Fatal("the fixture must contain a compressed vmtx table")
			}
			if tc.corrupt {
				data[be.Uint32(record[4:])] = 0 // Invalid zlib compression method.
			}
			if tc.declaredLength != 0 {
				total := be.Uint32(data[16:]) - be.Uint32(record[12:]) + tc.declaredLength
				be.PutUint32(data[16:], total)
				be.PutUint32(record[12:], tc.declaredLength)
			}

			ld, err := opentype.NewLoader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			_, loadErr := font.NewFont(ld)
			if (loadErr != nil) != tc.wantRejected {
				t.Fatalf("NewFont error = %v, want rejected=%v", loadErr, tc.wantRejected)
			}
			if err := font.ValidateFont(ld); (err != nil) != tc.wantRejected {
				t.Errorf("ValidateFont error = %v, want rejected=%v", err, tc.wantRejected)
			}
			if err := font.ValidateMetrics(ld); (err != nil) != tc.wantRejected {
				t.Errorf("ValidateMetrics error = %v, want rejected=%v", err, tc.wantRejected)
			}
		})
	}
}
