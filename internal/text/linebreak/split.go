package linebreak

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/hyphen"
)

// SplitResult describes the first line of a text.
type SplitResult struct {
	// Layout holds the first line. Its text is the text of the line, with
	// the hyphenation character when the line is hyphenated.
	Layout *Layout
	// Length is the length in bytes of the text on the first line.
	Length int
	// ResumeIndex is the byte offset where the next line starts, -1 when
	// the whole text fits. It is greater than Length when a preserved line
	// break or a collapsed space separates the lines.
	ResumeIndex int
	// Width, Height and Baseline are the size of the first line and the
	// position of its baseline from its top, in px.
	Width, Height, Baseline float64
}

// viewDraftRatio is the ratio of the first draft of a view: views are
// cheap, and lengthened as needed.
var viewDraftRatio = 3.0

// maxWrapWidth is the widest width lines wrap at: wider widths do not fit
// in 32-bit 1/1024 px units and are treated as unconstrained.
const maxWrapWidth = 1 << 21

// maxHyphenationScan is how many characters into the next line hyphenation
// points are looked for. Each point is tried by laying out the text up to
// it, which is quadratic in the number of points; a hyphenated line longer
// than this is wider than any page.
const maxHyphenationScan = 1024

// wordBreakDraft is the number of characters first laid out to break a
// word anywhere, and wordBreakMargin how many characters must follow the
// break in that draft for the break to be the one of the whole text, as
// the shaping and break context of a character spans a few characters.
const (
	wordBreakDraft  = 64
	wordBreakMargin = 16
)

// maxWholeText is the length in bytes of the rest of a paragraph past which
// a draft of the first line that does not show where the line ends is made
// twice as long, instead of laying out the whole rest. The whole rest is
// laid out for every line, which made paragraphs whose lines hold a word or
// two quadratic in their length: 64 kB of words in a narrow column took
// minutes. Shorter rests keep the whole layout, whose breaks differ from
// those of the drafts only for lines that overflow narrow boxes.
const maxWholeText = 1024

// NewLayout returns a layout of text that wraps at maxWidth px, or does not
// wrap when maxWidth is nil. The justification spacing is added to
// word-spacing when the layout is drawn, see Reactivate.
func NewLayout(ctx *Context, text string, style *Style, maxWidth *float64, justificationSpacing float64) *Layout {
	l := newWrappingLayout(ctx, style, maxWidth, justificationSpacing)
	l.SetText(text)
	return l
}

func newWrappingLayout(ctx *Context, style *Style, maxWidth *float64, justificationSpacing float64) *Layout {
	l := newLayout(ctx, style, justificationSpacing, maxWidth)
	if maxWidth != nil && style.textWrap() && *maxWidth < maxWrapWidth {
		l.setWidth(int(math.Max(0, *maxWidth) * fonts.UnitsPerPx))
	}
	return l
}

// Reactivate lays the text out again for drawing, without width limit and
// with the justification spacing added to word-spacing.
func (l *Layout) Reactivate(style *Style) {
	if l.reactivateKept(style) {
		return
	}
	l.Style = style
	l.features = nil
	l.width = -1
	l.wrap = wrapWord
	l.reactivated = true
	l.setText(l.Text, true)
}

func firstLineMetrics(line *Line, text string, layout *Layout, resumeIndex int, spaceCollapse bool, style *Style, hyphenated bool) SplitResult {
	length := line.Length
	if hyphenated {
		length -= len(style.HyphenateCharacter)
	} else if resumeIndex >= 0 {
		// Lines are already split: lay the first one out again without
		// width, as it is drawn.
		layout.setWidth(-1)
		lineText := text[:length]
		if spaceCollapse {
			lineText = strings.TrimRight(lineText, " ")
		}
		layout.SetText(lineText)
		line = layout.FirstLine()
		length = line.Length
	}
	width, height := LineSize(line, style)
	return SplitResult{
		Layout:      layout,
		Length:      length,
		ResumeIndex: resumeIndex,
		Width:       width,
		Height:      height,
		Baseline:    layout.Baseline(),
	}
}

// SplitFirstLine fits as much of text as possible on a line of maxWidth
// px. A nil maxWidth means no limit. Lines break at the opportunities of
// UAX #14, words are hyphenated as hyphens asks, and words are broken when
// word-break or overflow-wrap allow it (CSS Text 3 §5). isLineStart tells
// whether text starts a line, and minimum asks for the min-content width,
// where overflow-wrap: break-word does not break words.
//
// Unless a line is hyphenated, the trailing spaces of a line are left out
// of its width when spaces collapse.
func SplitFirstLine(ctx *Context, text string, style *Style, maxWidth *float64, justificationSpacing float64, isLineStart, minimum bool) SplitResult {
	return splitFirstLineText(ctx, text, style, maxWidth, justificationSpacing, isLineStart, minimum, false)
}

// splitFirstLineText is SplitFirstLine. With keep, the layout of the result
// keeps its line for drawing, see keptLine.
func splitFirstLineText(ctx *Context, text string, style *Style, maxWidth *float64, justificationSpacing float64, isLineStart, minimum, keep bool) SplitResult {
	valid := text
	if !utf8.ValidString(text) {
		// Lines are laid out on valid text, each invalid byte replaced by
		// U+FFFD as when decoding, and the offsets of the result are given
		// back in the bytes of text.
		valid = toValidUTF8Bytes(text)
	}
	r := splitFirstLine(ctx, valid, style, maxWidth, justificationSpacing, isLineStart, minimum, &ctx.splitScratch, view{})
	if keep && valid == text {
		r.Layout.keepLine()
	}
	r.Layout.release()
	ctx.splitScratch.glyphs = ctx.splitScratch.glyphs[:0]
	// A lone space is laid out with a zero-width space after it, which
	// the length must not count.
	r.Length = min(r.Length, len(valid))
	if valid != text {
		r.Length = sourceOffset(text, r.Length)
		if r.ResumeIndex >= 0 {
			r.ResumeIndex = sourceOffset(text, r.ResumeIndex)
		}
	}
	return r
}

// SplitLine splits the first line of text[offset:] as SplitFirstLine does,
// with offsets relative to offset. text is the whole text the lines are
// broken from, as the text of a box: what is computed from it before its
// lines are known, as break opportunities and shaped glyphs, is kept in ctx
// and shared by the lines that start in the same part of it, instead of
// being computed again for each line.
func SplitLine(ctx *Context, text string, offset int, style *Style, maxWidth *float64, justificationSpacing float64, isLineStart, minimum bool) SplitResult {
	return splitLine(ctx, text, offset, style, maxWidth, justificationSpacing, isLineStart, minimum, false)
}

// SplitLineKeeping is SplitLine for a line that is going to be drawn: the
// layout of the result keeps the line it laid out, which holds the shaped
// glyphs in compact form, so that drawing the text does not shape it again
// (see Reactivate). It takes memory until the text is drawn, which pays off
// when the line is justified, as its spaces are widened without shaping.
func SplitLineKeeping(ctx *Context, text string, offset int, style *Style, maxWidth *float64, justificationSpacing float64, isLineStart, minimum bool) SplitResult {
	return splitLine(ctx, text, offset, style, maxWidth, justificationSpacing, isLineStart, minimum, true)
}

func splitLine(ctx *Context, text string, offset int, style *Style, maxWidth *float64, justificationSpacing float64, isLineStart, minimum, keep bool) SplitResult {
	var p *paragraph
	if maxWidth != nil && !fitsOnLine(len(text)-offset, style, *maxWidth) {
		p = ctx.paragraphFor(text, offset, style)
	}
	if p != nil && offset > p.base {
		// A line starting with spaces inside a paragraph is laid out on
		// its own: spaces at the start of a text take the face of what
		// follows them.
		if r, _ := utf8.DecodeRuneInString(text[offset:]); r == ' ' || considerAsSpace(r) {
			p = nil
		}
	}
	if p == nil {
		return splitFirstLineText(ctx, text[offset:], style, maxWidth, justificationSpacing, isLineStart, minimum, keep)
	}
	rest := text[offset:]
	r := splitFirstLine(ctx, rest, style, maxWidth, justificationSpacing, isLineStart, minimum, &ctx.splitScratch, view{p, offset})
	if keep {
		r.Layout.keepLine()
	}
	r.Layout.release()
	ctx.splitScratch.glyphs = ctx.splitScratch.glyphs[:0]
	r.Length = min(r.Length, len(rest))
	return r
}

// fitsOnLine tells whether a text of n bytes is likely to fit on a line of
// maxWidth px, as no character of a usual font is twice as wide as tall.
// Such a text is split once and laid out on its own: analysing it as a
// paragraph would be done for that one line only.
func fitsOnLine(n int, style *Style, maxWidth float64) bool {
	return float64(n)*style.Font.Size*2 <= maxWidth
}

// toValidUTF8Bytes returns text with each invalid byte replaced by U+FFFD.
func toValidUTF8Bytes(text string) string {
	var b strings.Builder
	b.Grow(len(text) + 8)
	for _, r := range text {
		b.WriteRune(r)
	}
	return b.String()
}

// sourceOffset converts a byte offset in toValidUTF8Bytes(text) to the
// offset of the same character in text.
func sourceOffset(text string, offset int) int {
	valid := 0
	for i, r := range text {
		if valid >= offset {
			return i
		}
		valid += utf8.RuneLen(r)
	}
	return len(text)
}

// longerDraft returns the next draft of the first line of text after
// draft: the whole text when it is at most maxWholeText bytes long,
// otherwise a draft twice as long. Drafts of views are always made twice
// as long: they are cheap, and where their line breaks does not depend on
// their length.
func longerDraft(text, draft string, view bool) string {
	if len(text) <= maxWholeText && !view {
		return text
	}
	return text[:byteOffset(text, 2*utf8.RuneCountInString(draft))]
}

// keepLineBreak returns draft, lengthened by the line feed of text that
// follows it when it ends with a carriage return: a view must not take a
// CR LF pair for a lone CR, as where its line ends would then depend on
// where the draft ends.
func keepLineBreak(text, draft string, view bool) string {
	if view && strings.HasSuffix(draft, "\r") && len(text) > len(draft) && text[len(draft)] == '\n' {
		return text[:len(draft)+1]
	}
	return draft
}

// splitScratch is lent to transient drafts. A returned layout is released
// before the next SplitFirstLine call can overwrite the buffers.
type splitScratch struct {
	text   *textBuffers
	glyphs []Glyph
}

func retainDraftBuffer[T any](s []T) []T {
	const maxDraftBuffer = 2048
	if cap(s) > maxDraftBuffer {
		return nil
	}
	return s[:0]
}

func splitFirstLine(ctx *Context, text string, style *Style, maxWidth *float64, justificationSpacing float64, isLineStart, minimum bool, scratch *splitScratch, v view) SplitResult {
	var primary *Layout
	defer func() {
		if primary != nil {
			*primary.textBuffers = textBuffers{
				runes: retainDraftBuffer(primary.runes), offsets: retainDraftBuffer(primary.offsets),
				spacing: retainDraftBuffer(primary.spacing), spaced: retainDraftBuffer(primary.spaced),
				attrs: retainDraftBuffer(primary.attrs),
			}
			scratch.text = primary.textBuffers
		}
	}()
	newDraft := func(text string, width *float64) *Layout {
		layout := newWrappingLayout(ctx, style, width, justificationSpacing)
		if scratch != nil {
			layout.glyphScratch = &scratch.glyphs
			if primary == nil {
				primary = layout
				layout.textBuffers = scratch.text
			}
		}
		layout.reuse = true
		layout.view = v
		layout.SetText(text)
		return layout
	}
	textWrap := style.textWrap()
	spaceCollapse := style.spaceCollapse()

	originalMaxWidth := maxWidth
	canBreak := style.WordBreak == "break-all" || (isLineStart &&
		(style.OverflowWrap == "anywhere" || (style.OverflowWrap == "break-word" && !minimum)))
	if !textWrap {
		maxWidth = nil
	}

	// Step 1: lay out a draft of the first line. Laying out the whole
	// text is slow, so only a part of it is used when its first line and
	// a break opportunity on the second line are likely to fit in it.
	ratio := 4.0 // characters are almost always less than 4 times as wide as tall
	if v.p != nil {
		ratio = viewDraftRatio
	}
	shortText := text
	var layout *Layout
	var line *Line
	var resumeIndex int
	wordDraft := false
	fontSize := style.Font.Size
	if maxWidth != nil && !math.IsInf(*maxWidth, 1) && fontSize != 0 {
		if fontSize*ratio > *maxWidth {
			// Very narrow: keep one word, a space and one letter.
			if i := strings.IndexByte(text, ' '); i >= 0 {
				shortText = text[:byteOffset(text, utf8.RuneCountInString(text[:i])+2)]
			} else if canBreak {
				// No space in a word that may be broken anywhere: start
				// with a draft, lengthened below while it overflows.
				shortText = text[:byteOffset(text, wordBreakDraft)]
				wordDraft = true
			} else if utf8.RuneCountInString(text) > wordBreakDraft {
				// No space, but the text may still break between its
				// characters, as ideographs do: a draft is lengthened
				// below until it shows the end of the line and the break
				// after it, instead of laying out the whole rest of the
				// paragraph for each of its lines.
				shortText = text[:byteOffset(text, wordBreakDraft)]
			}
		} else {
			shortText = text[:byteOffset(text, int(*maxWidth/fontSize*ratio))]
		}
		shortText = keepLineBreak(text, shortText, v.p != nil)
		layout = newDraft(shortText, maxWidth)
		line, resumeIndex = layout.firstLine()
		for shortText != text {
			if resumeIndex < 0 {
				// The whole draft is on the line. A word drafted because
				// it may be broken anywhere and that overflows is broken
				// in step 5, which needs no more of it; otherwise lay out
				// more text.
				if w, _ := LineSize(line, style); wordDraft && w > *maxWidth {
					break
				}
			} else if !wordDraft || utf8.RuneCountInString(shortText[resumeIndex:]) > wordBreakMargin {
				// Otherwise the draft of a word broke too close to its
				// end to be the break of the whole text.
				break
			}
			shortText = longerDraft(text, shortText, v.p != nil)
			shortText = keepLineBreak(text, shortText, v.p != nil)
			layout.SetText(shortText)
			line, resumeIndex = layout.firstLine()
		}
		// The draft stands for the whole text when it holds the break
		// that follows its first line, needed by step 3.
		for resumeIndex >= 0 && shortText != text {
			firstLineText := shortText[:resumeIndex]
			if firstLineText == shortText {
				break
			}
			attrs := attrsRange(layout.logAttrs(), utf8.RuneCountInString(firstLineText)+1, utf8.RuneCountInString(shortText))
			if nextBreakPoint(attrs) >= 0 {
				text = shortText
				break
			}
			if q := layout.paragraphBreak(utf8.RuneCountInString(firstLineText) + 1); q >= 0 {
				// The paragraph shows where the break is: the draft is
				// lengthened up to it, whatever the length of the text.
				shortText = text[:byteOffset(text, q+1)]
				shortText = keepLineBreak(text, shortText, v.p != nil)
				layout.SetText(shortText)
				line, resumeIndex = layout.firstLine()
				continue
			}
			if len(text) <= maxWholeText {
				// The whole text is used by the following steps.
				break
			}
			shortText = longerDraft(text, shortText, v.p != nil)
			shortText = keepLineBreak(text, shortText, v.p != nil)
			layout.SetText(shortText)
			line, resumeIndex = layout.firstLine()
		}
	} else {
		layout = newDraft(text, originalMaxWidth)
		line, resumeIndex = layout.firstLine()
	}

	// Step 2: keep the line when it does not have to be split.
	if maxWidth == nil {
		return firstLineMetrics(line, text, layout, resumeIndex, spaceCollapse, style, false)
	}
	available := *maxWidth
	lineWidth, _ := LineSize(line, style)
	if resumeIndex < 0 && lineWidth <= available {
		return firstLineMetrics(line, text, layout, resumeIndex, spaceCollapse, style, false)
	}

	// Step 3: the line may have been broken too early. Try to put the
	// first word of the second line on the first line.
	var firstLineText, secondLineText string
	if lineWidth <= available {
		firstLineText, secondLineText = text[:resumeIndex], text[resumeIndex:]
	} else {
		// The line cannot be broken earlier: try to hyphenate its first
		// word.
		secondLineText = text
	}
	breakPoint := -1
	if firstLineText != shortText {
		attrs := attrsRange(layout.logAttrs(), utf8.RuneCountInString(firstLineText)+1, utf8.RuneCountInString(shortText))
		breakPoint = nextBreakPoint(attrs)
	}
	// The word ends before the character preceding the break, usually a
	// space.
	nextWord := secondLineText
	if breakPoint >= 0 {
		nextWord = secondLineText[:byteOffset(secondLineText, breakPoint)]
	}
	nextWord = strings.TrimRight(nextWord, " ")
	if nextWord != "" {
		if spaceCollapse && runeAt(secondLineText, breakPoint) == ' ' {
			// The word might fit without the space after it, which only
			// works when spaces collapse.
			newFirstLineText := firstLineText + nextWord
			layout.SetText(newFirstLineText)
			line, resumeIndex = layout.firstLine()
			if resumeIndex < 0 {
				if firstLineText != "" {
					resumeIndex = len(newFirstLineText) + 1
					return firstLineMetrics(line, text, layout, resumeIndex, spaceCollapse, style, false)
				}
				resumeIndex = line.Length + 1
				if resumeIndex >= len(text) {
					resumeIndex = -1
				}
			}
		}
	} else if firstLineText != "" {
		// No word on the second line: there is nothing to hyphenate.
		return firstLineMetrics(line, text, layout, resumeIndex, spaceCollapse, style, false)
	}

	// Step 4: try to hyphenate.
	hyphens := style.hyphens()
	lang := ""
	if style.Lang != "" {
		lang = hyphen.LanguageFallback(style.Lang)
	}
	limits := style.HyphenateLimitChars
	hyphenated := false
	const softHyphen = "\u00ad"
	hyphenChar := style.HyphenateCharacter

	// Soft hyphens are looked for in the rest of the text, which drafts
	// cut at various places. Views look for them in the next word, the
	// text before the next break opportunity, which does not depend on
	// the draft: words with soft hyphens are hyphenated at them, and the
	// others as hyphens asks.
	hyphenText := secondLineText
	if v.p != nil {
		hyphenText = secondLineText[:byteOffset(secondLineText, maxHyphenationScan)]
		if hyphens != "none" && strings.Contains(hyphenText, softHyphen) {
			start := utf8.RuneCountInString(text[:len(text)-len(secondLineText)])
			if q := layout.paragraphBreakWithin(start+1, maxHyphenationScan); q > start {
				hyphenText = secondLineText[:byteOffset(secondLineText, q-start)]
			}
		}
	}
	manual := hyphens != "none" && (strings.Contains(firstLineText, softHyphen) || strings.Contains(hyphenText, softHyphen))
	auto := false
	nextTextIndex := 0
	if hyphens == "auto" && lang != "" {
		// Hyphenate words before the next break opportunity.
		nextText := textBeforeBreak(secondLineText, lang)
		nextText = nextText[:min(len(nextText), maxHyphenationScan)]
		for len(nextText) > 0 {
			start, end, ok := nextWordBoundaries(nextText, lang)
			if !ok {
				break
			}
			nextWord = string(nextText[start:end])
			if end-start >= limits.Total {
				lineWidth, _ := LineSize(line, style)
				space := available - lineWidth
				zone := style.HyphenateLimitZone.Resolve(available)
				if space > zone || space < 0 {
					// Hyphenating is worth it, or the line is too long
					// anyway.
					auto = true
					nextTextIndex += start
					break
				}
			}
			nextText = nextText[end:]
			nextTextIndex += end
		}
	}

	// Words with soft hyphens are only hyphenated at them (CSS Text 3
	// §5.4).
	var attempts []string
	switch {
	case manual:
		if strings.HasSuffix(firstLineText, softHyphen) {
			// The line was broken at a soft hyphen.
			firstLineText, secondLineText = "", firstLineText
			hyphenText = secondLineText
		}
		scanned := hyphenText[:byteOffset(hyphenText, maxHyphenationScan)]
		attempts = softHyphenAttempts(scanned)
	case auto:
		if dict := ctx.hyphenator(lang, limits.Before, limits.After); dict != nil {
			previous := secondLineText[:byteOffset(secondLineText, nextTextIndex)]
			for _, s := range dict.Iterate(nextWord) {
				attempts = append(attempts, previous+s.Head)
			}
		}
	}

	var newFirstLineText, hyphenatedText string
	if len(attempts) > 0 {
		for i, part := range attempts {
			newFirstLineText = firstLineText + part
			hyphenatedText = newFirstLineText + hyphenChar
			if v.p != nil && i < len(attempts)-1 {
				// An attempt whose text before the hyphen is already wider
				// than the line, by more than a hyphen and its kerning can
				// take back, does not fit: its text is measured on the
				// paragraph instead of being laid out.
				prefix := newDraft(newFirstLineText, nil)
				if prefix.para != nil {
					if w, _ := LineSize(prefix.FirstLine(), style); w-style.Font.Size > available {
						continue
					}
				}
			}
			newLayout := newDraft(hyphenatedText, maxWidth)
			newLine, index := newLayout.firstLine()
			newWidth, _ := LineSize(newLine, style)
			// The shortest attempt is kept even when it overflows.
			hyphenated = index < 0 && (available-newWidth >= 0 || part == attempts[len(attempts)-1])
			if hyphenated {
				layout, line = newLayout, newLine
				resumeIndex = len(newFirstLineText)
				break
			}
		}
		if !hyphenated && firstLineText == "" {
			// Lay the hyphenated word out without width, so that no break
			// happens before or inside the hyphenation character. A forced
			// break before the word, as a line feed, leaves it unhyphenated.
			draft := newDraft(hyphenatedText, nil)
			if draftLine, index := draft.firstLine(); index < 0 {
				hyphenated = true
				layout, line = draft, draftLine
				resumeIndex = len(newFirstLineText)
				if strings.HasPrefix(text, softHyphen) {
					resumeIndex += len(softHyphen)
				}
			}
		}
	}
	if !hyphenated && strings.HasSuffix(firstLineText, softHyphen) {
		hyphenated = true
		layout.SetText(firstLineText + hyphenChar)
		layout.setWidth(-1)
		line = layout.FirstLine()
		resumeIndex = len(firstLineText)
	}

	// Step 5: break the word if it is too long for the line.
	lineWidth, _ = LineSize(line, style)
	if available-lineWidth < 0 && canBreak {
		// Words broken this way are shaped as separate words. Only the
		// start of a long text is laid out, twice as much until the line
		// breaks clear of its end.
		hyphenated = false
		layout.setWidth(int(available * fonts.UnitsPerPx))
		layout.setWrap(wrapChar)
		var index int
		for n := wordBreakDraft; ; n *= 2 {
			draft := text[:byteOffset(text, n)]
			layout.SetText(draft)
			line, index = layout.firstLine()
			if draft == text || (index > 0 && utf8.RuneCountInString(draft[index:]) > wordBreakMargin) {
				break
			}
		}
		resumeIndex = index
		if index <= 0 {
			resumeIndex = line.Length
		}
		if resumeIndex >= len(text) {
			resumeIndex = -1
		}
	}

	return firstLineMetrics(line, text, layout, resumeIndex, spaceCollapse, style, hyphenated)
}

// attrsRange returns attrs[start:end], clamped to the attributes there are.
func attrsRange(attrs []logAttr, start, end int) []logAttr {
	end = min(end, len(attrs))
	if start >= end {
		return nil
	}
	return attrs[start:end]
}

// maxSoftHyphenAttempts is the number of soft hyphens, the nearest ones,
// at which the text after a line is tried to be hyphenated. Each attempt
// lays out the text up to its soft hyphen, and on very narrow lines that
// text is the rest of the paragraph: trying all of them took a time cubic
// in the length of a paragraph with a soft hyphen in each word.
const maxSoftHyphenAttempts = 8

// softHyphenAttempts returns the beginnings of text that end with one of its
// first maxSoftHyphenAttempts soft hyphens, the longest first.
func softHyphenAttempts(text string) []string {
	const softHyphen = "\u00ad"
	var attempts []string
	for i := 0; len(attempts) < maxSoftHyphenAttempts; {
		j := strings.Index(text[i:], softHyphen)
		if j < 0 {
			break
		}
		i += j + len(softHyphen)
		attempts = append(attempts, text[:i])
	}
	slices.Reverse(attempts)
	return attempts
}

// breakWindow is the number of characters of text that textBeforeBreak
// reads first.
const breakWindow = 64

// textBeforeBreak returns the characters of text before its first break
// opportunity after the first character, or all of them when there is
// none. The text is the rest of a paragraph, split once for each of its
// lines: it is read in a window that doubles until the break is found in
// its first half, as a break opportunity only depends on the few characters
// that follow it.
func textBeforeBreak(text, lang string) []rune {
	for window := breakWindow; ; window *= 2 {
		end := byteOffset(text, window)
		runes := []rune(text[:end])
		bp := nextBreakPointInText(runes, lang)
		if end == len(text) {
			if bp > 0 {
				return runes[:bp]
			}
			return runes
		}
		if bp >= 0 && 2*bp <= len(runes) {
			if bp > 0 {
				return runes[:bp]
			}
			return []rune(text)
		}
	}
}

// runeAt returns the character at index i of text, the last character for
// a non-positive index. It reads text only up to that character: the text
// is the rest of a paragraph, split once for each of its lines.
func runeAt(text string, i int) rune {
	if i <= 0 {
		r, size := utf8.DecodeLastRuneInString(text)
		if size == 0 {
			return 0
		}
		return r
	}
	n := 0
	for _, r := range text {
		if n == i {
			return r
		}
		n++
	}
	return 0
}
