package linebreak

import (
	"iter"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/gotext/bidi"
	"github.com/tomasweigenast/pdfgen/internal/gotext/language"
	"github.com/tomasweigenast/pdfgen/internal/gotext/segmenter"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

// Glyph is a positioned glyph of a line.
type Glyph struct {
	shape.Glyph
	// Empty glyphs are not drawn: tabs, invisible characters and spaces
	// collapsed at the end of a wrapped line.
	Empty bool
}

// Run is a sequence of glyphs set with one face, in one direction.
type Run struct {
	Face *fonts.Face
	// Size is the font size in px, on the 1/1024 px grid.
	Size float64
	// Start and End are byte offsets of the characters of the run in the
	// text of the layout. Glyph clusters are relative to Start.
	Start, End int
	Level      bidi.Level
	Script     language.Script
	// Glyphs are in visual order. Advances include letter-spacing,
	// word-spacing and tab stops.
	Glyphs []Glyph
	// Ellipsis is the text an inserted ellipsis stands for: "…" or "...".
	// It is empty for the runs of the text.
	Ellipsis string
	// Orientation tells how the run sits in a vertical line. It is
	// Horizontal in horizontal text. The glyphs of a vertical line are
	// given in the frame of the line (see shape.Glyph).
	Orientation shape.Orientation

	item    *item
	tab     bool
	spacing int
}

// RTL reports whether the run is set from right to left.
func (r *Run) RTL() bool { return r.Level%2 == 1 }

// Width returns the advance of the run in 1/1024 px.
func (r *Run) Width() int {
	w := 0
	for _, g := range r.Glyphs {
		w += int(g.XAdvance)
	}
	return w
}

// Line is a line of a layout.
type Line struct {
	// Start and Length are the byte range of the line in the text of the
	// layout. A paragraph separator ending the line is not included.
	Start, Length int
	// Runs are in visual order.
	Runs []*Run
	// RTL is the resolved direction of the paragraph of the line.
	RTL bool

	layout         *Layout
	paragraphStart bool
}

// Width returns the logical width of the line in 1/1024 px.
func (l *Line) Width() int {
	w := 0
	for _, r := range l.Runs {
		w += r.Width()
	}
	return w
}

// extents returns the logical top of the line, measured upwards as a
// negative value from the baseline, and its height, in 1/1024 px.
func (l *Line) extents() (y, height int) {
	if len(l.Runs) == 0 {
		face := l.layout.primaryFace()
		if face == nil {
			return 0, 0
		}
		m := face.Metrics(l.layout.Style.Font.Size)
		return -int(m.Ascent), int(m.Ascent + m.Descent)
	}
	top, bottom := 0, 0
	for _, r := range l.Runs {
		ry, rh := r.extents()
		top = min(top, ry)
		bottom = max(bottom, ry+rh)
	}
	return top, bottom - top
}

func (r *Run) extents() (y, height int) {
	// Every glyph, empty ones included, spans the ascent and descent of
	// the font. A tab has a glyph even when no font is available, and
	// then no extent.
	if len(r.Glyphs) == 0 || r.Face == nil {
		return 0, 0
	}
	m := r.Face.Metrics(r.Size)
	return -int(m.Ascent), int(m.Ascent + m.Descent)
}

type wrapMode uint8

const (
	wrapWord wrapMode = iota
	wrapChar
)

type textBuffers struct {
	runes   []rune
	offsets []int // byte offsets including the end, empty for ASCII
	// spacing is the letter-spacing of each character, word-spacing
	// included for separators, in 1/1024 px.
	spacing []int
	// spaced marks the characters given a letter-spacing, which may be
	// zero for separators.
	spaced []bool
	attrs  []logAttr
}

// Layout holds text set in one style and broken into lines. Only the first
// line and the start of the second one are computed: that is all line
// breaking needs.
type Layout struct {
	// Text is the laid-out text.
	Text  string
	Style *Style
	// MaxWidth is the available width the layout was created for, nil
	// when unconstrained.
	MaxWidth             *float64
	JustificationSpacing float64

	ctx   *Context
	width int // in 1/1024 px, negative when lines do not wrap
	wrap  wrapMode

	*textBuffers
	insertHyphens bool
	// ellipsizeWidth is the width, in 1/1024 px, the first line is cut to
	// when ellipsize is set.
	ellipsize      bool
	ellipsizeWidth int
	tabStop        int // distance between tab stops in 1/1024 px

	line     *Line
	nextLine int // byte offset, or -1 when there is no second line
	built    bool

	// source and justify are the arguments of the last setText, enough to
	// lay the text out again once released.
	source  string
	justify bool
	// released tells that the computed data was dropped, see release, and
	// releasedRTL keeps the direction of the first line meanwhile.
	released    bool
	releasedRTL bool
	// Reactivated layouts draw once in most boxes. Drop input buffers when
	// handing off the line and keep only a bounded number of recent lines.
	reactivated bool
	// reuse lets setText and build write over the buffers of the previous
	// text, which is only safe while no line of that text is used any
	// more: SplitFirstLine sets it on the layouts it alone works on.
	reuse bool
	// glyphScratch lends mutable glyph storage to SplitFirstLine drafts.
	// Those drafts are released before the storage is reused.
	glyphScratch *[]Glyph
	// features are the font features of the style, computed once.
	features []fonts.Feature
	// view offers the paragraph the text of the layout may be a view of.
	// para is set while it is, and paraStart is the index in the paragraph
	// of the first character of the view.
	view      view
	para      *paragraph
	paraStart int
	viewEnd   int // byte offset in the source of the end of the view
	// suffix is the number of characters of the hyphenation character
	// that follows the view in the text of the layout.
	suffix int
	// kept is the line of the layout when it was split, see keptLine.
	kept *keptLine
}

// newLayout returns an empty layout. Lines do not wrap until a width is
// set.
func newLayout(ctx *Context, style *Style, justificationSpacing float64, maxWidth *float64) *Layout {
	return &Layout{
		Style:                style,
		MaxWidth:             maxWidth,
		JustificationSpacing: justificationSpacing,
		ctx:                  ctx,
		width:                -1,
	}
}

// setWidth sets the width lines wrap at, in 1/1024 px. A negative width
// turns wrapping off.
func (l *Layout) setWidth(width int) {
	if width < 0 {
		width = -1
	}
	if width != l.width {
		l.width = width
		l.line, l.built = nil, false
	}
}

func (l *Layout) setWrap(mode wrapMode) {
	if mode != l.wrap {
		l.wrap = mode
		l.line, l.built = nil, false
	}
}

// SetText replaces the text of the layout. Only the first line break and
// the character after it are kept: that is enough to find where the first
// line ends.
func (l *Layout) SetText(text string) { l.setText(text, false) }

// setText sets the text. With justify, the justification spacing of the
// layout is added to word-spacing, as when drawing.
func (l *Layout) setText(text string, justify bool) {
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		end := i + 1
		if end < len(text) {
			_, size := utf8.DecodeRuneInString(text[end:])
			end += size
		}
		text = text[:end]
	}

	wordSpacing := l.Style.WordSpacing
	if justify {
		wordSpacing += l.JustificationSpacing
	}
	wordSpacing = clampSpacing(wordSpacing)
	letterSpacing := 0
	if l.Style.LetterSpacing != 0 {
		letterSpacing = int(clampSpacing(l.Style.LetterSpacing) * fonts.UnitsPerPx)
	}
	wordBreaking := l.Style.overflowWrapBreaksWords()

	// A single space cannot get word-spacing, so a zero-width space is
	// added after it. Letter-spacing only covers the text as given.
	l.source, l.justify, l.released, l.kept = text, justify, false, nil
	letterSpaced := utf8.RuneCountInString(text)
	n := letterSpaced
	if text == " " && wordSpacing != 0 {
		text = " \u200b"
		n++
	}
	l.Text = text
	if !l.reuse || l.textBuffers == nil {
		l.textBuffers = new(textBuffers)
	}
	l.runes = resize(l.runes, n)
	if n == len(text) && utf8.ValidString(text) {
		l.offsets = l.offsets[:0]
		for i := range len(text) {
			l.runes[i] = rune(text[i])
		}
	} else {
		l.offsets = resize(l.offsets, n+1)
		i := 0
		for _, r := range text {
			l.runes[i] = r
			// Invalid bytes are counted as the replacement character they
			// decode to.
			l.offsets[i+1] = l.offsets[i] + utf8.RuneLen(r)
			i++
		}
	}

	l.spacing, l.spaced = l.spacing[:0], l.spaced[:0]
	if text != "" && (wordSpacing != 0 || l.Style.LetterSpacing != 0) {
		l.spacing = resize(l.spacing, n+1)
		l.spaced = resize(l.spaced, n+1)
		if letterSpacing != 0 {
			for i := range letterSpaced {
				l.spacing[i] = letterSpacing
				l.spaced[i] = true
			}
		}
		if wordSpacing != 0 {
			spaceSpacing := int(wordSpacing*fonts.UnitsPerPx + float64(letterSpacing))
			last := len(text) - 1
			for i, r := range l.runes {
				if r != ' ' && r != '\u00a0' {
					continue
				}
				// Separators at the ends of the text lose half of their
				// spacing, so they get twice as much.
				factor := 1
				if offset := l.byteOffset(i); offset == 0 || offset == last {
					factor = 2
				}
				l.spacing[i] = factor * spaceSpacing
				l.spaced[i] = true
			}
		}
	}
	l.insertHyphens = !(text != "" && wordBreaking)

	l.tabStop = 0
	if strings.ContainsRune(text, '\t') {
		l.tabStop = l.tabWidth()
	}
	l.attrs = l.attrs[:0]
	l.line, l.built = nil, false
	l.bind()
}

// maxSpacing bounds letter-spacing and word-spacing, in px. Glyph
// advances are 32-bit in 1/1024 px: a larger spacing would overflow them,
// and is wider than any page anyway.
const maxSpacing = 1 << 16

// clampSpacing returns a spacing within ±maxSpacing, and 0 for NaN.
func clampSpacing(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return max(-maxSpacing, min(v, maxSpacing))
}

// resize returns a zeroed slice of n elements, reusing the array of s when
// it is large enough.
func resize[T any](s []T, n int) []T {
	if cap(s) < n {
		return make([]T, n)
	}
	s = s[:n]
	clear(s)
	return s
}

// release drops what was computed from the text, which the next use of the
// layout computes again from the same text, style and width. Text boxes
// keep their layout until they are drawn, and drawing lays the text out
// again anyway: keeping the lines of every box would hold the shaped text
// of the whole document in memory.
func (l *Layout) release() {
	l.releasedRTL = l.FirstLine().RTL
	l.textBuffers = nil
	l.line, l.built = nil, false
	l.glyphScratch, l.reuse = nil, false
	l.view, l.para = view{}, nil
	l.released = true
}

// restore rebuilds the input buffers when the last line left none behind.
func (l *Layout) restore() {
	if l.textBuffers == nil {
		l.setText(l.source, l.justify)
	}
}

// Released reports whether the layout dropped what it computed, as
// SplitFirstLine leaves it, and must be reactivated before its lines are
// used.
func (l *Layout) Released() bool { return l.released }

// FirstLineRTL reports whether the paragraph of the first line is set from
// right to left.
func (l *Layout) FirstLineRTL() bool {
	if l.released {
		return l.releasedRTL
	}
	return l.FirstLine().RTL
}

// tabWidth returns the distance between tab stops in 1/1024 px.
func (l *Layout) tabWidth() int {
	var w float64
	if ts := l.Style.tabSize(); ts.IsLength {
		w = ts.Length
	} else {
		// Every space but the last adds the same advance, so a tab size
		// larger than maxTabSpaces is measured on maxTabSpaces spaces and
		// extended, instead of laying out as many spaces as it asks for.
		n := max(ts.Spaces, 0)
		measured := min(n, maxTabSpaces)
		w = l.spacesWidth(measured)
		if n > measured {
			w += float64(n-measured) * (w - l.spacesWidth(measured-1))
		}
		w = math.RoundToEven(w)
	}
	// Negative and non-finite sizes are invalid; sizes wider than any line
	// that wraps all put the next tab stop past the end of the line.
	if math.IsNaN(w) || w < 0 {
		w = 0
	}
	width := int(min(w, maxWrapWidth))
	// A zero distance would make every tab stop the same.
	if width == 0 {
		width = 1
	}
	return width * fonts.UnitsPerPx
}

// maxTabSpaces is the largest number of spaces laid out to measure a
// tab-size given in spaces (CSS Text 3 §4.2); larger sizes are extended
// from the width of this many spaces.
const maxTabSpaces = 64

// spacesWidth returns the width in px of n spaces in the style of l.
func (l *Layout) spacesWidth(n int) float64 {
	spaces := newLayout(l.ctx, l.Style, l.JustificationSpacing, nil)
	spaces.SetText(strings.Repeat(" ", max(n, 0)))
	w, _ := LineSize(spaces.FirstLine(), l.Style)
	return w
}

func (l *Layout) primaryFace() *fonts.Face {
	return l.ctx.Fonts.Query(l.description(), l.Style.shapingLanguage(), ' ')
}

// FirstLine returns the first line of the layout.
func (l *Layout) FirstLine() *Line {
	line, _ := l.firstLine()
	return line
}

// firstLine returns the first line and the byte offset where the second
// line starts, or -1 when there is no second line.
func (l *Layout) firstLine() (*Line, int) {
	l.build()
	line, next := l.line, l.nextLine
	if l.reactivated && l.textBuffers != nil {
		l.textBuffers = nil
		l.ctx.keepDrawnLine(line)
	}
	return line, next
}

// logAttrs returns the break attributes of every position of the text.
func (l *Layout) logAttrs() []logAttr {
	l.build()
	if l.textBuffers == nil {
		// Only the characters are needed to compute the attributes.
		l.textBuffers = &textBuffers{runes: []rune(l.Text)}
		defer func() { l.textBuffers = nil }()
	}
	if len(l.attrs) == 0 {
		end, next := paragraphBoundary(l.runes, 0)
		l.buildAttrs(end, next)
	}
	return l.attrs
}

// paragraphBoundary returns the end of the paragraph starting at start,
// and the start of the next one. Paragraphs end at line feeds, carriage
// returns, CR LF pairs and paragraph separators.
func paragraphBoundary(text []rune, start int) (end, next int) {
	for i := start; i < len(text); i++ {
		switch text[i] {
		case '\n', paragraphSeparator:
			return i, i + 1
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				return i, i + 2
			}
			return i, i + 1
		}
	}
	return len(text), len(text)
}

func (l *Layout) build() {
	if l.built && !l.released {
		return
	}
	l.restore()
	l.built = true
	end, next := paragraphBoundary(l.runes, 0)
	if len(l.attrs) == 0 && !l.canDeferBreakAttrs(end) {
		l.buildAttrs(end, next)
	}
	line, wrapped := l.breakParagraph(l.itemize(0, end))
	l.line, l.nextLine = line, -1
	if wrapped {
		l.nextLine = line.Length
	} else if end < len(l.runes) {
		l.nextLine = l.byteOffset(next)
	}
	if l.ellipsize {
		l.ellipsizeLine(line)
	}
}

// canDeferBreakAttrs handles an unwrapped line with no spacing adjustment
// or characters that can force a break or insert a hyphen at its end.
func (l *Layout) canDeferBreakAttrs(end int) bool {
	if l.width >= 0 || end < len(l.runes) || l.Style.LetterSpacing != 0 ||
		l.Style.WordSpacing != 0 || (l.justify && l.JustificationSpacing != 0) {
		return false
	}
	_, ascii := printableASCIIScript(l.runes)
	return ascii
}

func (l *Layout) buildAttrs(end, next int) {
	if l.para != nil {
		l.copyParagraphAttrs()
		return
	}
	l.attrs = resize(l.attrs, len(l.runes)+1)
	for start := 0; ; {
		l.paragraphAttrs(start, next)
		if end == len(l.runes) {
			return
		}
		start = next
		end, next = paragraphBoundary(l.runes, start)
	}
}

// maxBreakScratchRunes bounds the paragraph scratch kept by a document.
const maxBreakScratchRunes = 2048

// paragraphAttrs computes the break attributes of text[start:end], which
// includes the paragraph separator.
func (l *Layout) paragraphAttrs(start, end int) {
	attrs := l.attrs[start : end+1]
	// The end of the previous paragraph stays a break.
	before := attrs[0]
	var local segmenter.Segmenter
	seg := &local
	if end-start <= maxBreakScratchRunes {
		seg = &l.ctx.breakSegmenter
	}
	text := l.runes[start:end]
	fillLogAttrs(text, attrs, seg)
	tailorCatalan(text, attrs, l.Style.shapingLanguage())
	if !l.insertHyphens {
		disableHyphenInsertion(attrs)
	}
	attrs[0].lineBreak = attrs[0].lineBreak || before.lineBreak
	attrs[0].mandatoryBreak = attrs[0].mandatoryBreak || before.mandatoryBreak
	attrs[0].cursor = attrs[0].cursor || before.cursor
}

// byteOffset returns the byte offset of a character or the end of the text.
func (l *Layout) byteOffset(index int) int {
	if len(l.offsets) == 0 {
		return index
	}
	return l.offsets[index]
}

// runeIndex returns the index of the character at a byte offset.
func (l *Layout) runeIndex(offset int) int {
	if len(l.offsets) == 0 {
		return max(0, min(offset, len(l.runes)+1))
	}
	return sort.SearchInts(l.offsets, offset)
}

// shapeItem shapes an item and applies its letter-spacing.
func (l *Layout) shapeItem(it *item) []Glyph {
	if l.runes[it.start] == '\t' {
		return nil
	}
	if l.para != nil {
		return l.positionItemGlyphs(it, l.shapeView(it))
	}
	return l.positionItemGlyphs(it, l.ctx.Shaper.Shape(l.itemShapeRun(it)))
}

func (l *Layout) itemShapeRun(it *item) shape.Run {
	size := fonts.FromUnits(fonts.ToUnits(l.Style.Font.Size))
	var lang language.Language
	if s := l.Style.shapingLanguage(); s != "" {
		lang = language.NewLanguage(s)
	}
	if l.features == nil {
		// Clipped, so that appending copies it.
		l.features = slices.Clip(l.Style.features())
	}
	features := l.features
	if it.spaced {
		// Ligatures would glue letters that spacing must separate.
		features = append(features, fonts.Feature{Tag: "liga"}, fonts.Feature{Tag: "clig"},
			fonts.Feature{Tag: "dlig"}, fonts.Feature{Tag: "hlig"})
	}
	if len(it.orientFeatures) > 0 {
		features = append(features, it.orientFeatures...)
	}
	return shape.Run{
		Text: l.runes, Start: it.start, End: it.end,
		Face: it.face, Size: size, Features: features,
		Lang: lang, Script: it.script, RTL: it.rtl(), Hyphen: it.needHyphen,
		Orientation: it.orientation,
	}
}

func (l *Layout) positionItemGlyphs(it *item, shaped []shape.Glyph) []Glyph {
	glyphs := l.draftGlyphs(len(shaped))
	base := l.byteOffset(it.start)
	for i, g := range shaped {
		glyphs[i] = Glyph{Glyph: g}
		if g.XAdvance == 0 && isDefaultIgnorable(l.runes[l.runeIndex(base+int(g.Cluster))]) {
			glyphs[i].Empty = true
		}
	}
	if it.spacing != 0 && len(glyphs) > 0 {
		l.letterSpace(it, glyphs)
		left, right := distributeSpacing(it.spacing)
		glyphs[0].XAdvance += int32(left)
		glyphs[0].XOffset += int32(left)
		glyphs[len(glyphs)-1].XAdvance += int32(right)
	}
	return glyphs
}

// maxDraftGlyphs bounds glyph storage retained by a document's line splitter.
const maxDraftGlyphs = 4096

func (l *Layout) draftGlyphs(n int) []Glyph {
	if l.glyphScratch == nil || n > maxDraftGlyphs-len(*l.glyphScratch) {
		return make([]Glyph, n)
	}
	buf := *l.glyphScratch
	start := len(buf)
	end := start + n
	if end > cap(buf) {
		// Prior slices remain valid until the draft is discarded. They are
		// never read through buf, so growing it does not require a copy.
		buf = make([]Glyph, 0, min(maxDraftGlyphs, max(end, 2*cap(buf))))
	}
	*l.glyphScratch = buf[:end]
	return buf[start:end:end]
}

// isDefaultIgnorable approximates Default_Ignorable_Code_Point: characters
// that are invisible unless a font explicitly draws them.
func isDefaultIgnorable(r rune) bool {
	if unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) || unicode.Is(unicode.Variation_Selector, r) {
		return true
	}
	if unicode.Is(unicode.Cf, r) {
		return !unicode.Is(unicode.Prepended_Concatenation_Mark, r) &&
			!(r >= 0xfff9 && r <= 0xfffb) && !(r >= 0x13430 && r <= 0x1343f)
	}
	return r == 0x115f || r == 0x1160 || r == 0x3164 || r == 0xffa0
}

// distributeSpacing splits a letter-spacing between the two sides of a
// character. Whole pixels are kept whole on the left side, as hinted
// glyph positions would be.
func distributeSpacing(spacing int) (left, right int) {
	left = spacing / 2
	if spacing&(fonts.UnitsPerPx-1) == 0 {
		left = (left + fonts.UnitsPerPx/2) &^ (fonts.UnitsPerPx - 1)
	}
	return left, spacing - left
}

type cluster struct {
	first, last int // glyph indices, first <= last
	startChar   int // character index in the item
	endChar     int
}

// clusters visits clusters in logical order, walking the glyphs backwards
// for RTL runs. Only the current and next character positions are needed.
func (l *Layout) clusters(it *item, glyphs []Glyph) iter.Seq[cluster] {
	return func(yield func(cluster) bool) {
		if len(glyphs) == 0 {
			return
		}
		i, stop, step := 0, len(glyphs), 1
		if it.rtl() {
			i, stop, step = len(glyphs)-1, -1, -1
		}
		base := l.byteOffset(it.start)
		startChar := l.runeIndex(base+int(glyphs[i].Cluster)) - it.start
		for i != stop {
			offset := glyphs[i].Cluster
			j := i + step
			for j != stop && glyphs[j].Cluster == offset {
				j += step
			}
			last := j - step
			endChar := it.numChars()
			if j != stop {
				endChar = l.runeIndex(base+int(glyphs[j].Cluster)) - it.start
			}
			if !yield(cluster{min(i, last), max(i, last), startChar, endChar}) {
				return
			}
			i, startChar = j, endChar
		}
	}
}

// letterSpace adds the letter-spacing of an item between its grapheme
// clusters.
func (l *Layout) letterSpace(it *item, glyphs []Glyph) {
	left, right := distributeSpacing(it.spacing)
	n := it.numChars()
	for c := range l.clusters(it, glyphs) {
		if !l.attrs[it.start+c.startChar].cursor {
			// Marks shaped apart from their base are moved with it.
			if it.rtl() && glyphs[c.last].XAdvance == 0 {
				glyphs[c.last].XOffset += int32(left)
			} else if !it.rtl() && glyphs[c.first].XAdvance == 0 {
				glyphs[c.first].XOffset -= int32(right)
			}
			continue
		}
		if !it.rtl() {
			if c.startChar > 0 {
				glyphs[c.first].XAdvance += int32(left)
				glyphs[c.first].XOffset += int32(left)
			}
			if c.endChar < n {
				glyphs[c.last].XAdvance += int32(right)
			}
			continue
		}
		if c.startChar > 0 {
			glyphs[c.last].XAdvance += int32(right)
		}
		if c.endChar < n {
			glyphs[c.first].XOffset += int32(left)
			glyphs[c.first].XAdvance += int32(left)
		}
	}
}

// logicalWidths returns the width of each character of an item, the width
// of a cluster being shared by its characters.
func (l *Layout) logicalWidths(it *item, glyphs []Glyph) []int {
	widths := make([]int, it.numChars())
	if it.end > it.start && l.runes[it.start] == '\t' {
		for _, g := range glyphs {
			widths[0] += int(g.XAdvance)
		}
		return widths
	}
	for c := range l.clusters(it, glyphs) {
		w := 0
		for i := c.first; i <= c.last; i++ {
			w += int(glyphs[i].XAdvance)
		}
		n := c.endChar - c.startChar
		if n <= 0 {
			continue
		}
		each := w / n
		for i := c.startChar; i < c.endChar; i++ {
			widths[i] = each
		}
		widths[c.startChar] += w - each*n
	}
	return widths
}

func glyphsWidth(glyphs []Glyph) int {
	w := 0
	for _, g := range glyphs {
		w += int(g.XAdvance)
	}
	return w
}
