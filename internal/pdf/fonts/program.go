package fonts

import (
	"errors"
	"fmt"
	"runtime"
	"strings"

	gtfont "github.com/tomasweigenast/pdfgen/internal/gotext/font"
	ot "github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts/subset"
)

// programWriter writes the font program of a subset font, whose CIDs are
// given by Font.order. Build tries the writers in turn and embeds the first
// program written.
type programWriter interface {
	name() string
	// write returns the program. It returns an error wrapping errSkip for
	// fonts it does not handle.
	write(f *Font, o BuildOptions) ([]byte, error)
}

// errSkip marks the fonts a writer leaves to the next one.
var errSkip = errors.New("not handled")

var allWriters = []programWriter{hbWriter{}, ownWriter{}, wholeWriter{}, outlineWriter{}}

// defaultWriters returns the writers in the order Build tries them for f:
// hb-subset when cgo is enabled, then the own subsetter, then the whole
// font for TrueType outlines and the outlines go-text reads for CFF ones.
// For CID-keyed CFF outlines the own subsetter comes first: its programs
// are as small as those of hb-subset, within a few percent either way, and
// it writes small subsets faster.
func (f *Font) defaultWriters() []programWriter {
	if !harfbuzz.Available() {
		return allWriters[1:]
	}
	if f.IsCFF() && subset.IsCIDKeyed(f.Face.Raw, f.Face.Index) {
		return []programWriter{ownWriter{}, hbWriter{}, wholeWriter{}, outlineWriter{}}
	}
	return allWriters
}

// subsetProgram returns the program of a subset font from the first writer
// that writes it. A writer that fails on a font that the next one handles
// is not worth a warning, except when the next one is a last resort, which
// embeds the whole font or its outlines without hints.
func (f *Font) subsetProgram(o BuildOptions) ([]byte, error) {
	writers := f.writers
	if writers == nil {
		writers = f.defaultWriters()
	}
	f.writing, f.staticErr = true, nil
	defer func() { f.writing, f.staticErr = false, nil }()
	var errs []error
	for _, w := range writers {
		data, err := w.write(f, o)
		if err == nil {
			f.warnWritten(w, errs)
			return data, nil
		}
		if !errors.Is(err, errSkip) {
			logging.Debugf(f.log, "Font %q: %s: %v", f.Family, w.name(), err)
			errs = append(errs, err)
		}
	}
	if len(errs) == 0 {
		return nil, errors.New("no font program writer handles the font")
	}
	return nil, errors.Join(errs...)
}

// warnWritten gives the one warning about the program w wrote, if any:
// that a last resort was taken, after errs, or that the default instance of
// a variable font was embedded.
func (f *Font) warnWritten(w programWriter, errs []error) {
	if f.staticErr != nil {
		errs = append(errs, fmt.Errorf("embedding the default instance: %w", f.staticErr))
	}
	_, whole := w.(wholeWriter)
	_, outlines := w.(outlineWriter)
	switch {
	case whole && len(errs) > 0:
		logging.Warnf(f.log, "Unable to subset %q, embedding the whole font: %s", f.Family, joinErrors(errs))
	case outlines && len(errs) > 0:
		logging.Warnf(f.log, "Unable to subset %q, embedding its outlines without hints: %s", f.Family, joinErrors(errs))
	case f.staticErr != nil:
		logging.Warnf(f.log, "Unable to instantiate %q variable font, embedding its default instance: %v", f.Family, f.staticErr)
	}
}

// hbWriter subsets with hb-subset. It leaves to the next writer the fonts
// whose outlines are blanked (color fonts), CFF2 outlines, which a PDF
// cannot embed, and subsets with several .notdef glyphs, as hb-subset keeps
// each glyph once.
type hbWriter struct{}

func (hbWriter) name() string { return "harfbuzz" }

func (hbWriter) write(f *Font, o BuildOptions) ([]byte, error) {
	if !harfbuzz.Available() {
		return nil, fmt.Errorf("%w: %w", errSkip, harfbuzz.ErrUnavailable)
	}
	if f.Face.Color().Any() {
		return nil, fmt.Errorf("%w: color glyphs", errSkip)
	}
	if hasCFF2(f.Face.Raw, f.Face.Index) {
		return nil, fmt.Errorf("%w: CFF2 outlines", errSkip)
	}
	glyphs := make([]uint32, len(f.order))
	for i, g := range f.order {
		if i > 0 && g == 0 {
			return nil, fmt.Errorf("%w: several .notdef glyphs", errSkip)
		}
		glyphs[i] = uint32(g)
	}
	if f.Face.Index < 0 {
		return nil, errors.New("negative face index")
	}
	// The bytes may be the mapping of a system font, which the face owns:
	// keep it alive until HarfBuzz is done with them.
	defer runtime.KeepAlive(f.Face)
	face, err := harfbuzz.NewFace(f.Face.Raw, uint32(f.Face.Index))
	if err != nil {
		return nil, err
	}
	defer face.Close()

	flags := harfbuzz.DropLayout
	if f.IsCFF() {
		// Flattened charstrings compress better: the programs are as
		// small as those of the own subsetter, which flattens them too,
		// or smaller.
		flags |= harfbuzz.DesubroutinizeCFF
	}
	if o.Hinting {
		flags |= harfbuzz.KeepHinting
	}
	var sub *harfbuzz.Subset
	variable := face.AxisCount() > 0
	if variable {
		// The instance is the one the text was laid out with, even when
		// the own subsetter cannot read the variations.
		var axes []harfbuzz.AxisValue
		for _, c := range f.coords {
			axes = append(axes, harfbuzz.AxisValue{Tag: harfbuzz.Tag(c.Tag), Value: float32(c.Value)})
		}
		sub, err = harfbuzz.NewSubsetInstance(face, glyphs, flags, axes)
	} else {
		sub, err = harfbuzz.NewSubset(face, glyphs, flags)
	}
	if err != nil {
		return nil, err
	}
	defer sub.Close()
	data, err := sub.Bytes()
	if err != nil {
		return nil, err
	}
	program, err := subset.Program(data, o.Hinting, f.subsetChars())
	if err != nil {
		return nil, err
	}
	if err := checkProgram(f, program, !variable); err != nil {
		return nil, err
	}
	return program, nil
}

// checkProgram checks that glyph i of program is glyph f.order[i] of the
// font: that it has its advance, when the advances are those of the source.
// hb-subset appends the glyphs that composites use, so the program may have
// more glyphs than CIDs.
func checkProgram(f *Font, program []byte, static bool) error {
	n, err := subset.GlyphCount(program, 0)
	if err != nil {
		return err
	}
	if n < len(f.order) {
		return fmt.Errorf("program has %d glyphs for %d codes", n, len(f.order))
	}
	if !static {
		return nil
	}
	got, err := subset.Advances(program, 0)
	if err != nil {
		return err
	}
	want, err := subset.Advances(f.Face.Raw, f.Face.Index)
	if err != nil {
		return err
	}
	for cid, g := range f.order {
		if int(g) >= len(want) || got[cid] != want[g] {
			return fmt.Errorf("glyph %d of the program is not glyph %d of the font", cid, g)
		}
	}
	return nil
}

// ownWriter subsets with the subset package.
type ownWriter struct{}

func (ownWriter) name() string { return "own" }

func (ownWriter) write(f *Font, o BuildOptions) ([]byte, error) {
	opts := subset.Options{KeepNotdef: len(f.missing) > 0, Hinting: o.Hinting, Blank: f.Face.Color().Any()}
	parsed := f.parsed
	if f.trySparse {
		f.trySparse = false
		if parsed == nil {
			f.sparse = subset.OpenSparse(f.Face.Raw, f.Face.Index)
		}
	}
	if f.sparse != nil {
		data, err := f.sparse.Subset(f.order, opts)
		if err == nil {
			return data, nil
		}
		// Content streams already contain the subset CIDs. The retry must
		// use the same glyph order even if parsing the whole face fails.
		var parseErr error
		parsed, parseErr = subset.ParseInstance(f.Face.Raw, f.Face.Index, f.coords)
		if parseErr != nil {
			return nil, errors.Join(err, fmt.Errorf("retrying font parse: %w", parseErr))
		}
		data, retryErr := parsed.Subset(f.order, opts)
		if retryErr != nil {
			return nil, errors.Join(err, fmt.Errorf("retrying font subset: %w", retryErr))
		}
		return data, nil
	}
	if parsed == nil {
		var err error
		if parsed, err = f.parseSubset(); err != nil {
			return nil, err
		}
		f.parsed = parsed
	}
	data, err := parsed.Subset(f.order, opts)
	if errors.Is(err, subset.ErrCharStrings) {
		// The glyphs are already numbered for the subset: the whole font
		// cannot replace it, but a subset of the charstrings as they are can.
		opts.KeepCharStrings = true
		data, retryErr := parsed.Subset(f.order, opts)
		if retryErr != nil {
			return nil, errors.Join(err, fmt.Errorf("keeping the glyph programs: %w", retryErr))
		}
		logging.Warnf(f.log, "Unable to optimize %q, keeping its glyph programs as they are: %v", f.Family, err)
		return data, nil
	}
	return data, err
}

// wholeWriter embeds the whole font, with a CIDToGIDMap that sends the CIDs
// of the subset to their glyphs. CIDFontType0 fonts have no such map, so it
// leaves CFF outlines alone.
type wholeWriter struct{}

func (wholeWriter) name() string { return "whole" }

func (wholeWriter) write(f *Font, o BuildOptions) ([]byte, error) {
	if f.IsCFF() {
		return nil, fmt.Errorf("%w: CFF outlines are selected by CID", errSkip)
	}
	var data []byte
	var err error
	if f.Face.Color().Any() {
		data, err = subset.FullBlank(f.Face.Raw, f.Face.Index)
	} else {
		data, err = f.wholeFont()
	}
	if err != nil {
		return nil, err
	}
	f.cidToGID = f.order
	return data, nil
}

// outlineWriter writes a program of CFF outlines from those go-text reads,
// without hints, for CFF fonts that no subsetter handles: CIDFontType0
// fonts select their glyphs by CID, so the whole font cannot stand for the
// subset. A glyph go-text cannot read is left empty, but it must read one. TrueType outlines are
// left to wholeWriter.
type outlineWriter struct{}

func (outlineWriter) name() string { return "outlines" }

func (outlineWriter) write(f *Font, o BuildOptions) (data []byte, err error) {
	if !f.IsCFF() {
		return nil, fmt.Errorf("%w: TrueType outlines", errSkip)
	}
	defer func() {
		if v := recover(); v != nil {
			data, err = nil, fmt.Errorf("reading the outlines: %v", v)
		}
	}()
	blank := f.Face.Color().Any()
	face := f.Face.GoText
	outlines := make([][]subset.Segment, len(f.order))
	advances := make([]uint16, len(f.order))
	read := 0
	for cid, g := range f.order {
		adv := face.HorizontalAdvance(gtfont.GID(g))
		advances[cid] = uint16(max(0, min(adv, 0xFFFF)))
		if blank {
			continue
		}
		outline, ok := face.GlyphDataOutline(gtfont.GID(g))
		if !ok {
			continue
		}
		read++
		segs := make([]subset.Segment, len(outline.Segments))
		for i, s := range outline.Segments {
			segs[i].Op = segmentOps[s.Op]
			for j, p := range s.Args {
				segs[i].Args[j] = [2]float32{p.X, p.Y}
			}
		}
		outlines[cid] = segs
	}
	if !blank && read == 0 {
		return nil, errors.New("go-text reads none of the outlines")
	}
	return subset.OutlineProgram(f.Face.Raw, f.Face.Index, outlines, advances, f.subsetChars())
}

// segmentOps maps the segment operations of go-text to those of the subset
// package.
var segmentOps = map[ot.SegmentOp]subset.SegmentOp{
	ot.SegmentOpMoveTo: subset.MoveTo,
	ot.SegmentOpLineTo: subset.LineTo,
	ot.SegmentOpQuadTo: subset.QuadTo,
	ot.SegmentOpCubeTo: subset.CubeTo,
}

// hasCFF2 reports whether the face at index has CFF2 outlines.
func hasCFF2(raw []byte, index int) bool {
	ld, err := tableLoader(raw, index)
	return err == nil && ld.HasTable(tagCFF2)
}

// subsetChars maps the BMP characters of the glyphs of a subset font to
// their CIDs, the glyphs of its program.
func (f *Font) subsetChars() map[rune]uint16 {
	chars := map[rune]uint16{}
	eachChar(f.Face.GoText.Cmap, func(r rune, gid gtfont.GID) {
		if cid, ok := f.cids[uint16(gid)]; ok && gid != 0 && gid <= 0xFFFF && r <= 0xFFFF {
			chars[r] = cid
		}
	})
	return chars
}

// maxCmapChars bounds the characters read from a cmap: one for each code
// point. A malformed subtable can describe billions.
const maxCmapChars = 0x110000

// eachChar calls fn for each character that cmap maps, up to maxCmapChars.
func eachChar(cmap gtfont.Cmap, fn func(rune, gtfont.GID)) {
	n := 0
	for it := cmap.Iter(); it.Next() && n < maxCmapChars; n++ {
		r, gid := it.Char()
		if r >= 0 && r <= 0x10FFFF {
			fn(r, gid)
		}
	}
}

// joinErrors writes errs on one line.
func joinErrors(errs []error) string {
	var b strings.Builder
	for i, err := range errs {
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(err.Error())
	}
	return b.String()
}
