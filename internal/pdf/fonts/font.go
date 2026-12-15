package fonts

import (
	"bytes"
	"crypto/md5"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"runtime"
	"strings"

	gtfont "github.com/tomasweigenast/pdfgen/internal/gotext/font"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts/subset"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// maxCID is the highest code of a two-byte Identity-H font.
const maxCID = 1<<16 - 1

// Font is a face embedded in a document. Content streams show glyphs by CID,
// codes that [Font.CID] hands out in the order glyphs are first drawn, so
// that the subset can number its glyphs the same way and CIDToGIDMap can be
// /Identity (ISO 32000-1 section 9.7.4.2).
//
// With full fonts, or when a font cannot be subset, the whole font is
// embedded and the CID of a glyph is its glyph index or, for CID-keyed CFF
// outlines, the CID its charset gives it.
type Font struct {
	// Face is the font data and the shaping face the layout used.
	Face *textfonts.Face
	// Hash is the six-letter tag that names the font resource. It is also
	// the subset tag of BaseFont (ISO 32000-1 section 9.6.4).
	Hash string
	// Family is the family name of the face.
	Family string
	// Ascent and Descent are the vertical metrics in thousandths of an em;
	// Descent is negative.
	Ascent, Descent int
	// Flags are the font descriptor flags (ISO 32000-1 table 123).
	Flags int
	// ItalicAngle, StemV and StemH fill the font descriptor. The face has no
	// data for them, so StemV and StemH are fixed guesses.
	ItalicAngle  float64
	StemV, StemH int

	name       string
	glyphCount int
	parsed     *subset.Font // set when using the regular subsetter
	sparse     *subset.SparseFont
	// trySparse is set when the sparse subsetter may write the font. It is
	// opened when the own subsetter first writes the program, and not when
	// another writer does.
	trySparse bool
	identity  bool
	// coords is the instance of a variable font to embed; static is set
	// when its variations cannot be read and the default instance is
	// embedded instead.
	coords []subset.Coord
	static bool
	forms  bool // the font is used by form fields
	// log receives the warnings about the font; nil means logging.Logger.
	log *slog.Logger
	// fullCIDs and fullGlyphs map glyph indices to CIDs and back when a
	// whole CID-keyed font whose CIDs are not its glyph indices is embedded.
	fullCIDs   []uint16
	fullGlyphs map[uint16]uint16
	// err is why the font cannot be embedded.
	err error

	bitmap bool // glyphs are bitmaps, written as a Type 3 font

	order []uint16 // CID -> glyph index, in subset mode
	// cidToGID is set when the whole font is embedded for a subset: the
	// glyph of each CID, written as the CIDToGIDMap.
	cidToGID []uint16
	// writers write the program of a subset font; nil means
	// defaultWriters.
	writers []programWriter
	// writing is set while the program writers run, and staticErr is then
	// the reason the default instance of a variable font is embedded.
	writing   bool
	staticErr error
	cids      map[uint16]uint16 // glyph index -> CID, in subset mode

	widths  map[uint16]float64 // by CID, in thousandths of an em
	text    map[uint16]string  // by CID
	missing map[rune]uint16    // CID of the stand-in of a character no font has
	// missingOrder keeps the missing characters in the order they were
	// first drawn.
	missingOrder []rune
	// vertical holds the metrics of the codes shown in vertical writing.
	vertical map[uint16]vmetric
}

var nameChars = regexp.MustCompile(`[^A-Za-z0-9-]`)

func newFont(face *textfonts.Face, full bool, logger *slog.Logger) *Font {
	f := &Font{
		log:      logger,
		Face:     face,
		Family:   face.Family,
		StemV:    80,
		StemH:    80,
		widths:   map[uint16]float64{},
		text:     map[uint16]string{},
		missing:  map[rune]uint16{},
		cids:     map[uint16]uint16{0: 0},
		order:    []uint16{0},
		identity: full,
	}

	// Never derive the tag from something unstable: it ends up in the file.
	sum := md5.Sum([]byte(face.ID))
	tag := make([]byte, 6)
	for i := range tag {
		tag[i] = 'A' + sum[i]%26
	}
	f.Hash = string(tag)
	family := nameChars.ReplaceAllString(strings.ReplaceAll(face.Family, " ", "-"), "")
	if family == "" {
		family = "Font"
	}
	f.name = f.Hash + "+" + family

	size := 1000.0
	m := face.Metrics(size)
	f.Ascent = int(math.RoundToEven(textfonts.FromUnits(m.Ascent)))
	f.Descent = -int(math.RoundToEven(textfonts.FromUnits(m.Descent)))

	f.Flags = 1 << (3 - 1) // symbolic: the encoding is custom
	desc := face.GoText.Describe()
	if desc.Aspect.Style != gtfont.StyleNormal {
		f.Flags |= 1 << (7 - 1)
	}
	for _, word := range strings.Split(face.Family, " ") {
		if word == "Serif" {
			f.Flags |= 1 << (2 - 1)
		}
	}

	count, err := subset.GlyphCount(face.Raw, face.Index)
	if err == nil {
		f.glyphCount = count
	}
	for _, v := range face.Variations {
		f.coords = append(f.coords, subset.Coord{Tag: v.Tag.String(), Value: float64(v.Value)})
	}
	if hasBitmapOnly(face.Raw, face.Index) {
		// Codes are glyph indices and nothing is embedded to subset.
		f.bitmap, f.identity = true, true
	} else if !full {
		f.trySparse = len(f.coords) == 0 && !face.WasCompressed() && !face.IsCFF
		if face.IsCFF && !f.outlinesWritable() {
			// A CIDFontType0 font selects glyphs by CID: the whole font
			// cannot replace a subset once codes are handed out. When even
			// its outlines cannot be written as a subset, the whole font
			// must be chosen before then, if the own subsetter cannot read
			// it. Other fonts are parsed when they are written, if
			// hb-subset cannot subset them: the whole TrueType font, with
			// a CIDToGIDMap, or the CFF outlines can still replace the
			// subset then.
			f.prepareSubset()
		}
	}
	if f.identity && face.IsCFF {
		f.setFullCIDs()
	}
	return f
}

// outlinesWritable reports whether outlineWriter can write a program for
// the font: whether its head and hhea tables can be kept and go-text reads
// its CFF table, as it reads its .notdef glyph.
func (f *Font) outlinesWritable() (ok bool) {
	defer runtime.KeepAlive(f.Face)
	if subset.CheckOutlineProgram(f.Face.Raw, f.Face.Index) != nil {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_, ok = f.Face.GoText.GlyphDataOutline(0)
	return ok
}

func (f *Font) prepareSubset() {
	// The parsed font may borrow the face's mapped data.
	defer runtime.KeepAlive(f.Face)
	parsed, err := f.parseSubset()
	if err != nil {
		logging.Warnf(f.log, "Unable to subset %q, embedding the whole font: %v", f.Family, err)
		f.identity = true
	}
	f.parsed = parsed
}

// parseSubset parses the face for the own subsetter: the instance of a
// variable font, or its default instance when its variations cannot be
// read.
func (f *Font) parseSubset() (*subset.Font, error) {
	face := f.Face
	defer runtime.KeepAlive(face)
	parsed, err := subset.ParseInstance(face.Raw, face.Index, f.coords)
	if errors.Is(err, subset.ErrVariations) {
		f.warnStatic(err)
		parsed, err = subset.Parse(face.Raw, face.Index)
	}
	return parsed, err
}

// warnStatic warns, once, that the default instance of a variable font is
// embedded. While the program writers run, the warning waits for them: it
// joins the one warning they give.
func (f *Font) warnStatic(err error) {
	if !f.static {
		if f.writing {
			f.staticErr = err
		} else {
			logging.Warnf(f.log, "Unable to instantiate %q variable font, embedding its default instance: %v", f.Family, err)
		}
	}
	f.static = true
}

// wholeFont returns the whole font program: the instance of a variable font,
// or the font as it is.
func (f *Font) wholeFont() (data []byte, err error) {
	face := f.Face
	defer func() {
		if face.RawIsMapped() && len(data) != 0 && len(face.Raw) != 0 && &data[0] == &face.Raw[0] {
			// A standalone font can be returned as-is. The PDF stream can
			// outlive the registry that keeps the mapping alive.
			data = bytes.Clone(data)
		}
	}()
	if !f.static {
		data, err = subset.FullInstance(face.Raw, face.Index, f.coords)
		if err == nil {
			return data, nil
		}
		// Data that cannot be read as a font is embedded as it is, as
		// static fonts are.
		if errors.Is(err, subset.ErrUnsupported) {
			f.warnStatic(err)
		}
	}
	return subset.Full(face.Raw, face.Index)
}

// setFullCIDs reads the CIDs of a whole CFF font, which a CIDFontType0 font
// selects its glyphs by.
func (f *Font) setFullCIDs() {
	face := f.Face
	cids, err := subset.CIDs(face.Raw, face.Index)
	runtime.KeepAlive(face)
	if err != nil {
		f.err = fmt.Errorf("reading the CIDs of %q: %w", f.Family, err)
		return
	}
	identity := true
	for gid, cid := range cids {
		identity = identity && int(cid) == gid
	}
	if identity {
		return
	}
	f.fullCIDs = cids
	f.fullGlyphs = make(map[uint16]uint16, len(cids))
	for gid, cid := range cids {
		if _, ok := f.fullGlyphs[cid]; !ok {
			f.fullGlyphs[cid] = uint16(gid)
		}
	}
}

// fullCID returns the code of glyph gid in a whole font.
func (f *Font) fullCID(gid uint16) uint16 {
	if f.fullCIDs != nil && int(gid) < len(f.fullCIDs) {
		return f.fullCIDs[gid]
	}
	return gid
}

// fullCodes returns the number of codes of a whole font: those of its glyphs.
func (f *Font) fullCodes() int {
	n := f.glyphCount
	for _, cid := range f.fullCIDs {
		n = max(n, int(cid)+1)
	}
	return n
}

// BaseFont returns the PostScript name of the font as written in the PDF:
// the subset tag, a plus sign and the family.
func (f *Font) BaseFont() string { return f.name }

// IsCFF reports whether the font has PostScript outlines.
func (f *Font) IsCFF() bool { return f.Face.IsCFF }

// CID returns the code that shows glyph gid, assigning the next free code the
// first time a glyph is used. Code 0 is .notdef.
func (f *Font) CID(gid uint16) uint16 {
	if f.identity {
		return f.fullCID(gid)
	}
	if cid, ok := f.cids[gid]; ok {
		return cid
	}
	if len(f.order) > maxCID {
		logging.Warnf(f.log, "Too many glyphs used from %q, expect missing characters", f.Family)
		return 0
	}
	cid := uint16(len(f.order))
	f.order = append(f.order, gid)
	f.cids[gid] = cid
	return cid
}

// MissingCID returns the code of a stand-in glyph for r, a character no font
// provides, and records width (in thousandths of an em) as its advance. The
// stand-in is drawn as .notdef, and the same code is returned for every use
// of r. Glyph 0 gets the same width when it has none, so that text keeps the
// layout the shaper computed.
func (f *Font) MissingCID(r rune, width float64) uint16 {
	cid, ok := f.missing[r]
	if !ok {
		switch {
		case f.identity:
			// A code beyond the glyphs of the font; the encoding CMap sends
			// it to .notdef.
			next := f.fullCodes() + len(f.missing)
			if next > maxCID {
				logging.Warnf(f.log, "Too many glyphs missing from %q, expect text selection problems", f.Family)
				next = maxCID
				if next < f.fullCodes() {
					// No code is free: .notdef itself stands in.
					next = 0
				}
			}
			cid = uint16(next)
		case len(f.order) > maxCID:
			logging.Warnf(f.log, "Too many glyphs missing from %q, expect text selection problems", f.Family)
			cid = maxCID
		default:
			cid = uint16(len(f.order))
			f.order = append(f.order, 0)
		}
		f.missing[r] = cid
		f.missingOrder = append(f.missingOrder, r)
	}
	f.widths[cid] = width
	if _, ok := f.widths[0]; !ok {
		f.widths[0] = width
	}
	return cid
}

// Width returns the advance recorded for cid, in thousandths of an em.
func (f *Font) Width(cid uint16) (float64, bool) {
	w, ok := f.widths[cid]
	return w, ok
}

// SetWidth records the advance of cid in thousandths of an em.
func (f *Font) SetWidth(cid uint16, w float64) { f.widths[cid] = w }

// LogicalWidth returns the advance of cid in thousandths of an em. When none
// was recorded it is measured on the face at size px and rounded like the
// shaper rounds, and recorded.
func (f *Font) LogicalWidth(cid uint16, size float64) float64 {
	if w, ok := f.widths[cid]; ok {
		return w
	}
	gid := cid
	if !f.identity {
		if int(cid) < len(f.order) {
			gid = f.order[cid]
		}
	} else if g, ok := f.fullGlyphs[cid]; ok {
		gid = g
	}
	advance := f.Face.HB(textfonts.ToUnits(size)).GlyphHAdvance(gtfont.GID(gid))
	w := math.RoundToEven(float64(advance) * 1000 / textfonts.UnitsPerPx / size)
	f.widths[cid] = w
	return w
}

// SetText records the text that cid stands for, for the ToUnicode map. It is
// kept only the first time: the same glyph may be drawn for several clusters,
// and the first is what gets copied.
func (f *Font) SetText(cid uint16, text string) {
	if _, ok := f.text[cid]; !ok {
		f.text[cid] = text
	}
}

// HasText reports whether the text of cid is known.
func (f *Font) HasText(cid uint16) bool {
	_, ok := f.text[cid]
	return ok
}
