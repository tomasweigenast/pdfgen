package fonts

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"

	tdfont "github.com/tdewolff/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
	"github.com/tomasweigenast/pdfgen/internal/gotext/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/text/fontfile"
)

// Axis is a variation axis of a variable font.
type Axis struct {
	Tag               font.Tag
	Min, Default, Max float32
}

// Face is a loaded font at one point of its variation space.
type Face struct {
	// ID is a stable identifier derived from the font data, the face index,
	// the @font-face rule that provided the font, if any, and the variation
	// coordinates. Faces with the same ID embed the same glyph outlines.
	ID string

	// Raw is the sfnt data, after WOFF and WOFF2 decompression. For a
	// collection it is the whole collection, and Index selects the face.
	// Treat these bytes as read-only. Keep the face alive while using them.
	Raw   []byte
	Index int

	GoText *font.Face
	IsCFF  bool

	// Variations are the coordinates applied to GoText, in design units.
	Variations []font.Variation

	// Features are the OpenType features declared by the @font-face rule
	// that provided the font. They are applied before the features of the
	// style, so the style wins on conflicts.
	Features []Feature

	Family string

	mapping *mappedFont
	loader  *opentype.Loader
	axes    []Axis
	avar    []tables.SegmentMaps
	hb      map[int32]*harfbuzz.Font
	// buffers holds shaping buffers, which keep the shape plans made for
	// the face: making a plan costs far more than shaping a short run.
	buffers *sync.Pool

	color      ColorTables
	compressed bool
}

// NewFace parses a font from raw bytes. WOFF and WOFF2 data is decompressed,
// and index selects a face inside a collection. The caller must keep data
// immutable for the lifetime of the face.
func NewFace(data []byte, index int) (*Face, error) {
	raw, err := Decompress(data)
	if err != nil {
		return nil, err
	}
	ld, err := loadFace(raw, index)
	if err != nil {
		return nil, fmt.Errorf("parsing font: %w", err)
	}
	if colr, err := ld.RawTable(colrTag); err == nil && !colrSane(colr) {
		// The table is dropped before it is parsed, which could take
		// forever. Raw keeps the original data for hashing and embedding.
		if ld, err = loadFace(withoutTable(raw, index, "COLR"), index); err != nil {
			return nil, fmt.Errorf("parsing font: %w", err)
		}
	}
	gt, err := parseFont(ld)
	if err != nil {
		return nil, fmt.Errorf("loading font: %w", err)
	}
	f := newFace(newFontData(raw), index, ld, gt)
	f.compressed = len(data) >= 4 && (string(data[:4]) == "wOFF" || string(data[:4]) == "wOF2")
	return f, nil
}

// WasCompressed reports whether the source was decoded from WOFF or WOFF2.
func (f *Face) WasCompressed() bool { return f.compressed }

// parseFont reports malformed tables when the parser panics while reading
// font data.
func parseFont(ld *opentype.Loader) (ft *font.Font, err error) {
	defer func() {
		if r := recover(); r != nil {
			ft, err = nil, fmt.Errorf("malformed font tables: %v", r)
		}
	}()
	return font.NewFont(ld)
}

// fontData pairs a font's bytes with the identity prefix used by all its faces.
type fontData struct {
	raw     []byte
	digest  [8]byte
	mapping *mappedFont
}

// mappedFont holds the fontfile reference shared by configurations, faces and
// their variation instances. A face can outlive the cache that found it.
type mappedFont struct {
	file *fontfile.File
}

func openFontData(path string) (fontData, error) {
	file, err := fontfile.Open(path)
	if err != nil {
		return fontData{}, err
	}
	raw := file.Bytes()
	key := fmt.Appendf(nil, "%q %s", file.Path(), file.Version())
	sum := sha256.Sum256(key)
	mapping := &mappedFont{file: file}
	runtime.AddCleanup(mapping, (*fontfile.File).Release, file)
	return fontData{raw: raw, digest: [8]byte(sum[:8]), mapping: mapping}, nil
}

func newFontData(raw []byte) fontData {
	sum := sha256.Sum256(raw)
	return fontData{raw: raw, digest: [8]byte(sum[:8])}
}

func newFace(data fontData, index int, ld *opentype.Loader, gt *font.Font) *Face {
	f := &Face{
		ID:      hex.EncodeToString(data.digest[:]) + "-" + strconv.Itoa(index),
		Raw:     data.raw,
		Index:   index,
		GoText:  font.NewFace(gt),
		IsCFF:   ld.HasTable(opentype.MustNewTag("CFF ")) || ld.HasTable(opentype.MustNewTag("CFF2")),
		Family:  gt.Describe().Family,
		mapping: data.mapping,
		loader:  ld,
		hb:      map[int32]*harfbuzz.Font{},
	}
	f.buffers = newBufferPool()
	f.axes = readAxes(ld)
	f.avar = readAvar(ld)
	f.color = colorTables(ld)
	if f.mapping != nil {
		// The shaper and scanner can hold the parsed font independently of
		// the face. Its outline tables (glyf, CFF, CFF2) and color bitmap
		// tables are views of the mapping, so the parsed font keeps its own
		// reference to the file.
		runtime.AddCleanup(gt, (*fontfile.File).Release, f.mapping.file.Retain())
	}
	return f
}

// RawIsMapped reports whether Raw is a read-only memory mapping of a system
// font file. It is false for a private copy, including the copy made on
// targets without mmap.
func (f *Face) RawIsMapped() bool { return f.mapping != nil && f.mapping.file.Mapped() }

func readAxes(ld *opentype.Loader) []Axis {
	table, err := ld.RawTable(opentype.MustNewTag("fvar"))
	if err != nil {
		return nil
	}
	fvar, _, err := tables.ParseFvar(table)
	if err != nil {
		return nil
	}
	axes := make([]Axis, len(fvar.Axis))
	for i, a := range fvar.Axis {
		axes[i] = Axis{Tag: a.Tag, Min: a.Minimum, Default: a.Default, Max: a.Maximum}
	}
	return axes
}

// parseWOFF and parseWOFF2 decode WOFF files. They are variables only so
// that tests can replace them.
var (
	parseWOFF  = tdfont.ParseWOFF
	parseWOFF2 = tdfont.ParseWOFF2
)

// Decompress returns the sfnt data inside a WOFF or WOFF2 file, and
// returns any other data unchanged. The decoders read untrusted files: a
// panic in them is returned as an error instead of crashing the process.
func Decompress(data []byte) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("decoding WOFF: %v", r)
		}
	}()
	if len(data) < 4 || string(data[:3]) != "wOF" {
		return data, nil
	}
	if err := checkInflation(data); err != nil {
		return nil, fmt.Errorf("decoding WOFF: %w", err)
	}
	switch data[3] {
	case 'F':
		out, err := parseWOFF(data)
		if err != nil {
			return nil, fmt.Errorf("decoding WOFF: %w", err)
		}
		return out, nil
	case '2':
		out, err := parseWOFF2(data)
		if err != nil {
			return nil, fmt.Errorf("decoding WOFF2: %w", err)
		}
		return out, nil
	}
	return data, nil
}

// Axes returns the variation axes of the font, which is empty for a static
// font.
func (f *Face) Axes() []Axis { return f.axes }

// IsVariable reports whether the font has variation axes.
func (f *Face) IsVariable() bool { return len(f.axes) > 0 }

// HasGlyph reports whether the cmap maps r to a glyph.
func (f *Face) HasGlyph(r rune) bool {
	_, ok := f.GoText.NominalGlyph(r)
	return ok
}

// Instance returns the face at the given variation coordinates, sharing the
// font data with f. It returns f when the font is not variable.
func (f *Face) Instance(vars []font.Variation) *Face {
	if !f.IsVariable() {
		return f
	}
	inst := *f
	inst.GoText = font.NewFace(f.GoText.Font)
	if len(vars) > 0 {
		inst.GoText.SetCoords(normalizedCoords(f.axes, f.avar, vars))
	}
	inst.Variations = vars
	inst.hb = map[int32]*harfbuzz.Font{}
	inst.buffers = newBufferPool()
	inst.ID = f.baseID() + variationsKey(vars)
	return &inst
}

func (f *Face) baseID() string {
	if i := strings.IndexByte(f.ID, '@'); i >= 0 {
		return f.ID[:i]
	}
	return f.ID
}

func variationsKey(vars []font.Variation) string {
	if len(vars) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteByte('@')
	for i, v := range vars {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(v.Tag.String())
		b.WriteByte('=')
		b.WriteString(strconv.FormatFloat(float64(v.Value), 'g', -1, 32))
	}
	return b.String()
}

func newBufferPool() *sync.Pool {
	return &sync.Pool{New: func() any { return harfbuzz.NewBuffer() }}
}

// Buffer returns an empty HarfBuzz buffer to shape text with the face,
// which may hold the shape plans of earlier runs. Give it back with
// ReleaseBuffer once its glyphs are read. It is safe to call from several
// goroutines.
func (f *Face) Buffer() *harfbuzz.Buffer {
	if f.buffers == nil {
		return harfbuzz.NewBuffer()
	}
	return f.buffers.Get().(*harfbuzz.Buffer)
}

// ReleaseBuffer clears a buffer returned by Buffer and keeps it, with its
// shape plans, for the next run shaped with the face.
func (f *Face) ReleaseBuffer(b *harfbuzz.Buffer) {
	if f.buffers == nil {
		return
	}
	b.Clear()
	f.buffers.Put(b)
}

// HB returns a HarfBuzz font scaled to size, given in 1/1024 px. The same
// value is returned for the same size, so callers must not change its
// scale.
func (f *Face) HB(size int32) *harfbuzz.Font {
	if h, ok := f.hb[size]; ok {
		return h
	}
	h := harfbuzz.NewFont(f.GoText)
	h.XScale, h.YScale = size, size
	f.hb[size] = h
	return h
}
