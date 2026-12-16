package linebreak

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/tomasweigenast/pdfgen/internal/gotext/language"
	"github.com/tomasweigenast/pdfgen/internal/gotext/segmenter"

	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

// A paragraph holds what line breaking computes from a text before knowing
// the width of its lines: characters, break attributes, items and shaped
// glyphs. It is computed once and every line of the text is broken on views
// of it, instead of analysing and shaping the rest of the text again for
// each line.
//
// A paragraph covers a window of the text that starts at a fixed tile of
// paragraphTile bytes, or at the start of the paragraph that holds the line
// when it starts later, and spans at most two tiles. Where a window starts
// only depends on the text and the offset of the line, so a line is broken
// the same way whatever was laid out before it. Memory stays bounded: a
// window holds at most 2*paragraphTile bytes of text, and a context keeps
// at most len(paragraphCache) of them.
//
// Views only stand for the fresh layout of their text when the analysis of
// a part of a text is the same as that of the whole text: one bidi level,
// one script, no letter-spacing or word-spacing, horizontal text. Other
// texts are laid out as before.
type paragraph struct {
	// src is the whole text, base:end the window analysed and itemsEnd the
	// end of its first paragraph, all in bytes of src. Views start in
	// [base, itemsEnd).
	src       string
	style     *Style
	base, end int
	itemsEnd  int
	// textEnd is where the text of the layouts of the lines of the window
	// ends, past end when the window is cut to its largest size.
	textEnd     int
	eligible    bool
	analysis    *Layout
	items       []*item
	glyphs      [][]shape.Glyph
	shapedItems []bool
}

// paragraphTile is the step, in bytes, of the windows paragraphs analyse.
const paragraphTile = 8 << 10

// paragraphCache keeps the paragraphs a context analysed last. A line
// holds the ends of a few boxes at most, so the paragraphs of the text
// boxes being broken are found again.
type paragraphCache struct {
	entries [4]*paragraph
	next    int
	// glyphs is scratch for the glyphs of a part of an item, which are
	// copied as soon as they are made.
	glyphs []shape.Glyph
}

// eligibleStyle reports whether texts in style can be broken on views of
// a paragraph.
func eligibleStyle(style *Style) bool {
	return style.LetterSpacing == 0 && style.WordSpacing == 0 && !style.vertical()
}

// paragraphFor returns the paragraph a line of src starting at offset is
// broken on, or nil when the line is laid out on its own.
func (c *Context) paragraphFor(src string, offset int, style *Style) *paragraph {
	if offset < 0 || offset >= len(src) || !eligibleStyle(style) {
		return nil
	}
	if c.paragraphs == nil {
		c.paragraphs = new(paragraphCache)
	}
	cache := c.paragraphs
	tile := tileStart(src, offset)
	for _, p := range cache.entries {
		if p != nil && p.style == style && sameString(p.src, src) &&
			offset >= p.base && offset < p.itemsEnd && tile <= p.base {
			return p.usable()
		}
	}
	// The buffers of the paragraph left out are reused: no layout uses it
	// between two splits.
	var buffers *textBuffers
	if old := cache.entries[cache.next]; old != nil && old.analysis != nil {
		buffers = old.analysis.textBuffers
	}
	p := newParagraph(c, src, paragraphBase(src, offset, tile), style, buffers)
	cache.entries[cache.next] = p
	cache.next = (cache.next + 1) % len(cache.entries)
	return p.usable()
}

func (p *paragraph) usable() *paragraph {
	if !p.eligible {
		return nil
	}
	return p
}

// sameString reports whether a and b are the same string in memory.
func sameString(a, b string) bool {
	return len(a) == len(b) && unsafe.StringData(a) == unsafe.StringData(b)
}

// tileStart returns the start of the tile holding offset, moved forward to
// the start of a character.
func tileStart(src string, offset int) int {
	t := offset / paragraphTile * paragraphTile
	for t < offset && !utf8.RuneStart(src[t]) {
		t++
	}
	return t
}

// paragraphBase returns where the window of a line starting at offset
// starts: after the last paragraph separator before offset, or at tile.
func paragraphBase(src string, offset, tile int) int {
	head := src[tile:offset]
	i := strings.LastIndexAny(head, "\n\r ")
	if i < 0 {
		return tile
	}
	_, size := utf8.DecodeRuneInString(head[i:])
	return tile + i + size
}

// newParagraph analyses the window of src starting at base.
func newParagraph(ctx *Context, src string, base int, style *Style, buffers *textBuffers) *paragraph {
	end := len(src)
	limit := base + 2*paragraphTile
	// Layouts keep the text up to the first line feed and the character
	// after it, see setText. A line feed past the window is not searched
	// for: the text then ends past the window anyway.
	if i := strings.IndexByte(src[base:min(len(src), limit)], '\n'); i >= 0 {
		end = base + i + 1
		if end < len(src) {
			_, size := utf8.DecodeRuneInString(src[end:])
			end += size
		}
	}
	textEnd := end
	if end > limit {
		end = limit
		for end > base && !utf8.RuneStart(src[end]) {
			end--
		}
	}
	p := &paragraph{src: src, style: style, base: base, end: end, itemsEnd: base, textEnd: textEnd}
	text := src[base:end]
	if text == "" || !utf8.ValidString(text) {
		return p
	}
	l := newLayout(ctx, style, 0, nil)
	l.textBuffers, l.reuse = buffers, buffers != nil
	l.setText(text, false)
	l.reuse = false
	if l.Text != text {
		return p
	}
	first, next := paragraphBoundary(l.runes, 0)
	l.buildAttrs(first, next)
	items := l.itemize(0, first)
	if len(items) == 0 {
		return p
	}
	level := items[0].level
	script := items[0].script
	baseLevel := 0
	if style.rtl() {
		baseLevel = 1
	}
	if int(level) != baseLevel {
		return p
	}
	for _, it := range items {
		if it.level != level || it.script != script || it.spaced || it.spacing != 0 {
			return p
		}
	}
	p.analysis = l
	p.items = items
	p.glyphs = make([][]shape.Glyph, len(items))
	p.shapedItems = make([]bool, len(items))
	p.itemsEnd = base + l.byteOffset(first)
	p.eligible = true
	return p
}

// view is the part of the text of a paragraph that a layout of
// splitFirstLine is made from: offset is the byte offset in the source of
// the text the layout drafts the first line of.
type view struct {
	p      *paragraph
	offset int
}

// bind tells whether the text of l, after setText, is a view of its
// paragraph, and records where the view starts.
func (l *Layout) bind() {
	l.para, l.paraStart, l.suffix = nil, 0, 0
	v := l.view
	if v.p == nil || l.justify || l.reactivated {
		return
	}
	p := v.p
	text := l.Text
	suffix := 0
	if !strings.HasPrefix(p.src[v.offset:], text) {
		// A line hyphenated at a hyphenation opportunity: a part of the
		// paragraph followed by the hyphenation character.
		h := l.Style.HyphenateCharacter
		if !hyphenSuffix(h) || !strings.HasSuffix(text, h) {
			return
		}
		text = text[:len(text)-len(h)]
		last, _ := utf8.DecodeLastRuneInString(text)
		if text == "" || last == ' ' || considerAsSpace(last) || !strings.HasPrefix(p.src[v.offset:], text) {
			return
		}
		suffix = utf8.RuneCountInString(h)
	}
	if text == "" || v.offset < p.base || v.offset >= p.itemsEnd || v.offset+len(text) > p.end {
		return
	}
	// Spaces at the start of a text take the face of what follows them,
	// and those inside a paragraph the face of what precedes them.
	if r, _ := utf8.DecodeRuneInString(text); v.offset > p.base && (r == ' ' || considerAsSpace(r)) {
		return
	}
	l.para = p
	l.paraStart = p.analysis.runeIndex(v.offset - p.base)
	l.viewEnd = v.offset + len(text)
	l.suffix = suffix
}

// hyphenSuffix reports whether a hyphenation character can follow a view:
// dashes of the Common script, which take the face, script and bidi level
// of the text before them.
func hyphenSuffix(h string) bool {
	if h == "" {
		return false
	}
	for _, r := range h {
		if !unicode.Is(unicode.Pd, r) || scriptOf(r) != language.Common {
			return false
		}
	}
	return true
}

// openEnd reports whether the layout is a draft that wraps and ends before
// the end of the text of its line. The end of such a draft is not the end
// of the text: the breaker does not treat its last item as the last one,
// and the attributes of its end are those of the paragraph, so that where
// the first line breaks does not depend on where the draft ends.
func (l *Layout) openEnd() bool {
	return l.para != nil && l.suffix == 0 && l.width >= 0 && l.viewEnd < l.para.textEnd
}

// paragraphBreak returns the first line break opportunity at or after the
// character from of a view, reading its paragraph past the end of the
// view, or -1 when there is none before the end of the window.
func (l *Layout) paragraphBreak(from int) int {
	return l.paragraphBreakWithin(from, -1)
}

// paragraphBreakWithin is paragraphBreak looking at most n characters
// ahead, or as far as the window goes when n is negative.
func (l *Layout) paragraphBreakWithin(from, n int) int {
	if l.para == nil {
		return -1
	}
	attrs := l.para.analysis.attrs
	last := len(l.para.analysis.runes)
	if n >= 0 {
		last = min(last, l.paraStart+from+n)
	}
	for k := l.paraStart + from; k < last; k++ {
		if attrs[k].lineBreak {
			return k - l.paraStart
		}
	}
	return -1
}

// copyParagraphAttrs gives a view the break attributes of its paragraph.
// The ends of the view get the attributes of the ends of a text.
func (l *Layout) copyParagraphAttrs() {
	n := len(l.runes)
	m := n - l.suffix
	l.attrs = resize(l.attrs, n+1)
	copy(l.attrs, l.para.analysis.attrs[l.paraStart:l.paraStart+m+1])
	if l.suffix > 0 {
		l.suffixAttrs(m)
	}
	first := &l.attrs[0]
	*first = logAttr{charBreak: true, cursor: true, wordBoundary: true, white: first.white,
		wordStart: first.wordStart, wordEnd: first.wordEnd}
	if l.openEnd() || l.suffix > 0 {
		return
	}
	hyphenates := n > 0 && l.runes[n-1] == 0x2027
	l.attrs[n] = logAttr{lineBreak: true, mandatoryBreak: true, charBreak: true, cursor: true,
		wordBoundary: true, insertsHyphen: hyphenates, removesPreceding: hyphenates}
}

// suffixAttrs computes the attributes of the last word of a view and of
// the hyphenation character after it, from the last break opportunity of
// the view on, as the text after a break opportunity is broken the same
// way whatever precedes it.
func (l *Layout) suffixAttrs(m int) {
	start := 0
	for j := m - 1; j > 0; j-- {
		if l.attrs[j].lineBreak {
			start = j
			break
		}
	}
	text := l.runes[start:]
	tail := make([]logAttr, len(text)+1)
	var seg segmenter.Segmenter
	fillLogAttrs(text, tail, &seg)
	tailorCatalan(text, tail, l.Style.shapingLanguage())
	if !l.insertHyphens {
		disableHyphenInsertion(tail)
	}
	copy(l.attrs[start+1:], tail[1:])
}

// viewItems returns the items of the characters [0, end) of a view.
func (l *Layout) viewItems(end int) []*item {
	p := l.para
	start := l.paraStart
	end -= l.suffix
	stop := start + end
	i := sort.Search(len(p.items), func(i int) bool { return p.items[i].end > start })
	// A text with no character of a real script is in the Common script.
	common := isRealScript(p.items[0].script) && !hasRealScript(l.runes[:end])
	var items []*item
	for ; i < len(p.items) && p.items[i].start < stop; i++ {
		it := *p.items[i]
		it.start = max(it.start, start) - start
		it.end = min(it.end, stop) - start
		if common {
			it.script = language.Common
		}
		items = append(items, &it)
	}
	items = joinTrailingSpaces(items, l.runes[:end])
	if l.suffix > 0 && len(items) > 0 {
		// The hyphenation character joins the last item when it has its
		// face, as itemize does.
		resolver := l.ctx.Fonts.Resolver(l.description(), l.Style.shapingLanguage())
		spaceFace := resolver.Face(' ')
		cur := items[len(items)-1]
		for i := end; i < end+l.suffix; i++ {
			face := resolver.Face(l.runes[i])
			position := 1
			if face == spaceFace {
				position = 0
			}
			if face == nil {
				face, position = cur.face, cur.fontPosition
			}
			if face == cur.face {
				cur.end++
				continue
			}
			cur = &item{start: i, end: i + 1, face: face, fontPosition: position,
				level: cur.level, script: cur.script}
			items = append(items, cur)
		}
	}
	return items
}

// joinTrailingSpaces gives the spaces that end a view the face of the item
// before them, as itemize does at the end of a text: a paragraph gives
// spaces to the item after them when its face is less of a fallback.
func joinTrailingSpaces(items []*item, runes []rune) []*item {
	if len(items) < 2 {
		return items
	}
	last, prev := items[len(items)-1], items[len(items)-2]
	_, ascii := printableASCIIScript(runes)
	for _, r := range runes[last.start:last.end] {
		if !(r == ' ' || !ascii && considerAsSpace(r)) || r == '\t' || r == '\u2028' {
			return items
		}
	}
	if r := runes[prev.end-1]; r == '\t' || r == '\u2028' || prev.level != last.level ||
		prev.script != last.script {
		return items
	}
	prev.end = last.end
	return items[:len(items)-1]
}

func hasRealScript(runes []rune) bool {
	for _, r := range runes {
		if isRealScript(scriptOf(r)) {
			return true
		}
	}
	return false
}

// maxSafeCutScan bounds how many characters are searched for a place where
// glyphs can be cut, at the ends of a part of an item.
const maxSafeCutScan = 32

// maxCachedItem is the longest item shaped through the shaping cache: the
// cache is flushed when it holds too many characters.
const maxCachedItem = 1024

// itemGlyphs returns the glyphs of the paragraph item k, shaped once.
func (p *paragraph) itemGlyphs(ctx *Context, k int) []shape.Glyph {
	if !p.shapedItems[k] {
		it := p.items[k]
		run := p.analysis.itemShapeRun(it)
		shaper := ctx.Shaper
		if it.numChars() > maxCachedItem && ctx.rawShaper != nil && ctx.Shaper == ctx.cachedShaper {
			shaper = ctx.rawShaper
		}
		p.glyphs[k] = shaper.Shape(run)
		p.shapedItems[k] = true
	}
	return p.glyphs[k]
}

// shapeView returns the glyphs of the item it of a view, as shaping the
// item in the text of the view gives them. Glyphs are taken from the
// shaping of the paragraph between places where cutting glyphs is safe
// (see shape.Glyph.UnsafeToBreak), and only the ends of the item that are
// not such places are shaped again.
func (l *Layout) shapeView(it *item) []shape.Glyph {
	p := l.para
	ps := l.paraStart
	x, y := it.start+ps, it.end+ps
	k := sort.Search(len(p.items), func(i int) bool { return p.items[i].end > x })
	if k == len(p.items) {
		return l.shapePart(it, it.start, it.end, it.needHyphen)
	}
	pit := p.items[k]
	// The hyphenation character after a view is not in the paragraph: the
	// end of the item is shaped again with it.
	m := ps + len(l.runes) - l.suffix
	forceRight := it.needHyphen
	limit := y
	if y > m {
		if x >= m {
			return l.shapePart(it, it.start, it.end, it.needHyphen)
		}
		limit, forceRight = m, true
	}
	if limit > pit.end || pit.face != it.face || pit.script != it.script || pit.level != it.level {
		return l.shapePart(it, it.start, it.end, it.needHyphen)
	}
	glyphs := p.itemGlyphs(l.ctx, k)
	a := p.analysis
	itemBase := a.byteOffset(pit.start)
	cut := func(pos int) int32 { return int32(a.byteOffset(pos) - itemBase) }
	// The shaper sees contextLength characters around a run: the ends of
	// the paragraph item are only safe when the view shows the same
	// characters around them.
	const context = 5
	viewLen := len(l.runes)
	safe := func(pos int) bool {
		switch pos {
		case pit.start:
			return min(pit.start, context) == min(pos-ps, context)
		case pit.end:
			return min(len(a.runes)-pit.end, context) == min(viewLen-(pos-ps), context)
		}
		return safeCut(glyphs, cut(pos), it.rtl())
	}
	left := x
	if !safe(x) {
		left = limit
		for pos := x + 1; pos < limit && pos <= x+maxSafeCutScan; pos++ {
			if safe(pos) {
				left = pos
				break
			}
		}
	}
	right := limit
	if forceRight || !safe(limit) {
		right = left
		for pos := limit - 1; pos > left && pos >= limit-maxSafeCutScan; pos-- {
			if safe(pos) {
				right = pos
				break
			}
		}
	}
	if left >= right {
		return l.shapePart(it, it.start, it.end, it.needHyphen)
	}
	viewBase := l.byteOffset(it.start)
	out := l.ctx.paragraphs.glyphs[:0]
	appendPart := func(glyphs []shape.Glyph, shift int32) {
		for _, g := range glyphs {
			g.Cluster += shift
			out = append(out, g)
		}
	}
	appendFresh := func(start, end int, hyphen bool) {
		if start < end {
			appendPart(l.shapePart(it, start-ps, end-ps, hyphen), int32(l.byteOffset(start-ps)-viewBase))
		}
	}
	lc, rc := cut(left), cut(right)
	middle := clusterRange(glyphs, lc, rc, it.rtl())
	// The middle part starts at the cluster of left.
	shift := int32(l.byteOffset(left-ps)-viewBase) - lc
	if it.rtl() {
		appendFresh(right, y, it.needHyphen)
		appendPart(middle, shift)
		appendFresh(x, left, false)
	} else {
		appendFresh(x, left, false)
		appendPart(middle, shift)
		appendFresh(right, y, it.needHyphen)
	}
	l.ctx.paragraphs.glyphs = retainDraftBuffer(out)
	return out
}

// shapePart shapes the characters [start, end) of a view in the style of
// the item it, as the layout of the view would.
func (l *Layout) shapePart(it *item, start, end int, hyphen bool) []shape.Glyph {
	part := *it
	part.start, part.end = start, end
	part.needHyphen = hyphen
	return l.ctx.Shaper.Shape(l.itemShapeRun(&part))
}

// safeCut reports whether glyphs can be cut before the cluster starting at
// byte c: a cluster starts there and none of its glyphs is unsafe to break.
func safeCut(glyphs []shape.Glyph, c int32, rtl bool) bool {
	i := clusterIndex(glyphs, c, rtl)
	if i == len(glyphs) || glyphs[i].Cluster != c {
		return false
	}
	for ; i < len(glyphs) && glyphs[i].Cluster == c; i++ {
		if glyphs[i].UnsafeToBreak() {
			return false
		}
	}
	return true
}

// clusterIndex returns the index of the first glyph, in visual order, of
// the first cluster at or after byte c in logical order.
func clusterIndex(glyphs []shape.Glyph, c int32, rtl bool) int {
	if rtl {
		return sort.Search(len(glyphs), func(i int) bool { return glyphs[i].Cluster <= c })
	}
	return sort.Search(len(glyphs), func(i int) bool { return glyphs[i].Cluster >= c })
}

// clusterRange returns the glyphs of the clusters in [from, to), bytes in
// logical order.
func clusterRange(glyphs []shape.Glyph, from, to int32, rtl bool) []shape.Glyph {
	if rtl {
		return glyphs[clusterIndex(glyphs, to-1, true):clusterIndex(glyphs, from-1, true)]
	}
	return glyphs[clusterIndex(glyphs, from, false):clusterIndex(glyphs, to, false)]
}
