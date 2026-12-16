package linebreak

import (
	"unicode"

	"github.com/tomasweigenast/pdfgen/internal/gotext/bidi"
	"github.com/tomasweigenast/pdfgen/internal/gotext/language"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

// maxBidiScratchRunes bounds the input size allowed to grow context scratch.
const maxBidiScratchRunes = 2048

// item is a piece of a paragraph shaped as a whole: one face, one bidi
// level, one script and one letter-spacing. Indices are in characters.
type item struct {
	start, end int
	face       *fonts.Face
	// fontPosition ranks the face: 0 for the face of the text, 1 for a
	// fallback face.
	fontPosition int
	level        bidi.Level
	script       language.Script
	spacing      int
	spaced       bool
	// needHyphen appends a hyphen when shaping, for a line broken after
	// the item.
	needHyphen bool
	// orientation is how the item sits in a vertical line, and
	// orientFeatures the features it adds for it.
	orientation    shape.Orientation
	orientFeatures []fonts.Feature
}

func (it *item) numChars() int { return it.end - it.start }
func (it *item) rtl() bool     { return it.level%2 == 1 }

// split cuts the first n characters off it and returns them as a new item.
func (it *item) split(n int) *item {
	head := *it
	head.end = it.start + n
	it.start += n
	return &head
}

// considerAsSpace tells the characters that take the face of the text
// around them instead of selecting one.
func considerAsSpace(r rune) bool {
	if r >= 0 && r < rune(len(latin1Space)) {
		return latin1Space[r]
	}
	return considerAsSpaceSlow(r)
}

// latin1Space caches considerAsSpace for the Latin-1 characters.
var latin1Space = func() (t [0x100]bool) {
	for r := range t {
		t[r] = considerAsSpaceSlow(rune(r))
	}
	return t
}()

// latin1Scripts caches the script of the Latin-1 characters.
var latin1Scripts = func() (t [0x100]language.Script) {
	for r := range t {
		t[r] = language.LookupScript(rune(r))
	}
	return t
}()

// scriptOf is language.LookupScript with a table for Latin-1.
func scriptOf(r rune) language.Script {
	if r >= 0 && r < rune(len(latin1Scripts)) {
		return latin1Scripts[r]
	}
	return language.LookupScript(r)
}

func considerAsSpaceSlow(r rune) bool {
	switch {
	case unicode.Is(unicode.Cc, r), unicode.Is(unicode.Cs, r),
		unicode.Is(unicode.Zl, r), unicode.Is(unicode.Zp, r):
		return true
	case unicode.Is(unicode.Cf, r):
		return !((r >= 0x600 && r <= 0x6ff) || r == 0x70f || r == 0x8e2)
	case unicode.Is(unicode.Zs, r):
		return r != 0x1680
	}
	return (r >= 0xfe00 && r <= 0xfe0f) || (r >= 0xe0100 && r <= 0xe01ef)
}

// bracketPairs maps opening brackets to their closing ones. A closing
// bracket takes the script of its opening bracket.
var bracketPairs = map[rune]rune{
	'(': ')', '[': ']', '{': '}', 0xab: 0xbb, 0x2018: 0x2019, 0x201c: 0x201d,
	0x2039: 0x203a, 0x2045: 0x2046, 0x207d: 0x207e, 0x208d: 0x208e,
	0x3008: 0x3009, 0x300a: 0x300b, 0x300c: 0x300d, 0x300e: 0x300f,
	0x3010: 0x3011, 0x3014: 0x3015, 0x3016: 0x3017, 0x3018: 0x3019,
	0x301a: 0x301b, 0xff08: 0xff09, 0xff3b: 0xff3d, 0xff5b: 0xff5d,
	0xff5f: 0xff60, 0xff62: 0xff63,
}

var closingBrackets = func() map[rune]rune {
	m := make(map[rune]rune, len(bracketPairs))
	for open, close := range bracketPairs {
		m[close] = open
	}
	return m
}()

func isRealScript(s language.Script) bool {
	return s != language.Common && s != language.Inherited
}

// scriptRuns resolves the script of every character (UAX #24): Common and
// Inherited characters take the script of the run they are in, the first
// real script of a run applies to its beginning, and closing brackets take
// the script of the matching opening bracket.
func scriptRuns(text []rune) []language.Script {
	out := make([]language.Script, len(text))
	type paren struct {
		open   rune
		script language.Script
	}
	var stack []paren
	runStart := 0
	current := language.Common
	for i, r := range text {
		sc := scriptOf(r)
		if _, ok := bracketPairs[r]; ok {
			stack = append(stack, paren{r, current})
		} else if open, ok := closingBrackets[r]; ok {
			for len(stack) > 0 && stack[len(stack)-1].open != open {
				stack = stack[:len(stack)-1]
			}
			if len(stack) > 0 {
				sc = stack[len(stack)-1].script
				stack = stack[:len(stack)-1]
			}
		}
		switch {
		case !isRealScript(sc) || sc == current:
		case !isRealScript(current):
			current = sc
			for j := runStart; j < i; j++ {
				out[j] = current
			}
			for k := range stack {
				if !isRealScript(stack[k].script) {
					stack[k].script = current
				}
			}
		default:
			runStart = i
			current = sc
		}
		out[i] = current
	}
	return out
}

// printableASCIIScript identifies paragraphs with only Common and Latin
// script characters, and no characters that can change bidi levels in LTR
// text. With Latin letters present, Common characters take their script.
func printableASCIIScript(text []rune) (language.Script, bool) {
	script := language.Common
	for _, r := range text {
		if r < ' ' || r > '~' {
			return 0, false
		}
		if lower := r | 0x20; lower >= 'a' && lower <= 'z' {
			script = language.Latin
		}
	}
	return script, true
}

// itemize splits the paragraph text[start:end] into items.
func (l *Layout) itemize(start, end int) []*item {
	if start == end {
		return nil
	}
	if l.para != nil && start == 0 {
		return l.viewItems(end)
	}
	para := l.runes[start:end]
	dir := bidi.LeftToRight
	if l.Style.rtl() {
		dir = bidi.RightToLeft
	}
	uniformScript, ascii := printableASCIIScript(para)
	var runs bidi.Runs
	if !ascii || dir == bidi.RightToLeft {
		var local bidi.Paragraph
		paragraph := &local
		if len(para) <= maxBidiScratchRunes {
			paragraph = &l.ctx.bidiParagraph
		}
		// Segment lends its run view until the next segmentation. Each
		// item keeps its level by value.
		runs = paragraph.Segment(para, dir)
	}
	var scripts []language.Script
	if !ascii {
		scripts = scriptRuns(para)
	}

	desc := l.description()
	lang := l.Style.shapingLanguage()
	resolver := l.ctx.Fonts.Resolver(desc, lang)
	spaceFace := resolver.Face(' ')

	var items []*item
	var cur *item
	var run bidi.Run
	nextRun := 0
	prevScript := uniformScript
	prevSpacing, prevSpaced := 0, false
	firstSpace := -1
	lastWasForcedBreak := false
	for i := range para {
		r := para[i]
		pos := start + i
		levelChanged := false
		if i == run.End {
			previousLevel := run.Level
			if nextRun < runs.NumRuns() {
				run = runs.Run(nextRun)
				nextRun++
			} else {
				// Segment can stop at a paragraph separator. Treat the
				// remainder as level zero.
				run = bidi.Run{End: len(para)}
			}
			levelChanged = run.Level != previousLevel
		}
		script := uniformScript
		if !ascii {
			script = scripts[i]
		}
		spacing, spaced := 0, false
		if len(l.spacing) != 0 {
			spacing, spaced = l.spacing[pos], l.spaced[pos]
		}
		newRun := i == 0 || levelChanged || script != prevScript || spacing != prevSpacing || spaced != prevSpaced
		prevScript = script
		prevSpacing, prevSpaced = spacing, spaced
		if newRun {
			if cur != nil && cur.face == nil {
				fillFace(items, spaceFace, 0)
			}
			cur = nil
			firstSpace = -1
		}
		forced := r == '\t' || r == '\u2028'
		forceBreak := forced || lastWasForcedBreak
		lastWasForcedBreak = forced

		var face *fonts.Face
		position := 0xffff
		isSpace := r == ' ' || !ascii && considerAsSpace(r)
		if !isSpace {
			face = resolver.Face(r)
			position = 1
			if face == spaceFace {
				position = 0
			}
		}
		prevFirstSpace := firstSpace
		if isSpace {
			if firstSpace < 0 {
				firstSpace = pos
			}
		} else {
			firstSpace = -1
		}

		if cur != nil {
			if cur.face == nil && face != nil {
				fillFace(items, face, position)
			} else if cur.face != nil && face == nil {
				face, position = cur.face, cur.fontPosition
			}
			if !forceBreak && cur.face == face {
				cur.end++
				continue
			}
			// A fallback item ending with spaces gives them to the next
			// item when its face is less of a fallback.
			startAt := pos
			if prevFirstSpace > cur.start && position < cur.fontPosition {
				startAt = prevFirstSpace
			}
			cur.end = startAt
			cur = &item{start: startAt, end: pos + 1, face: face, fontPosition: position,
				level: run.Level, script: script, spacing: spacing, spaced: spaced}
			items = append(items, cur)
			continue
		}
		cur = &item{start: pos, end: pos + 1, face: face, fontPosition: position,
			level: run.Level, script: script, spacing: spacing, spaced: spaced}
		items = append(items, cur)
	}
	if cur != nil && cur.face == nil {
		fillFace(items, spaceFace, 0)
	}
	items = splitLongItems(items, maxItemRunes)
	if l.Style.vertical() {
		items = l.orient(items)
	}
	return items
}

// maxItemRunes is the most characters of an item. Shaped glyphs give their
// cluster as a 32-bit byte offset in the UTF-8 text of the run, and HarfBuzz
// takes at most 2 GiB of text with its context and language; at most 4 bytes
// a character, an item takes at most 1 GiB.
const maxItemRunes = 1 << 28

// splitLongItems splits the items longer than limit characters. The parts
// are shaped apart, still with the text around them as context.
func splitLongItems(items []*item, limit int) []*item {
	long := false
	for _, it := range items {
		long = long || it.end-it.start > limit
	}
	if !long {
		return items
	}
	out := make([]*item, 0, len(items)+1)
	for _, it := range items {
		for it.end-it.start > limit {
			part := *it
			part.end = it.start + limit
			out = append(out, &part)
			rest := *it
			rest.start = part.end
			it = &rest
		}
		out = append(out, it)
	}
	return out
}

// orient splits items into items of one orientation in a vertical line.
// With text-orientation: upright, the text is set left to right, as if
// every character were strongly left-to-right (CSS Writing Modes 3 §5.1).
func (l *Layout) orient(items []*item) []*item {
	upright := l.Style.upright()
	size := fonts.FromUnits(fonts.ToUnits(l.Style.Font.Size))
	var lang language.Language
	if s := l.Style.shapingLanguage(); s != "" {
		lang = language.NewLanguage(s)
	}
	features := l.Style.features()
	out := make([]*item, 0, len(items))
	for _, it := range items {
		if upright {
			it.level = 0
		}
		segments := shape.Orient(l.ctx.Shaper, shape.Run{
			Text: l.runes, Start: it.start, End: it.end,
			Face: it.face, Size: size, Features: features,
			Lang: lang, Script: it.script, RTL: it.rtl(),
		}, upright)
		for _, s := range segments {
			part := *it
			part.start, part.end = s.Start, s.End
			part.orientation, part.orientFeatures = s.Orientation, s.Features
			out = append(out, &part)
		}
	}
	return out
}

// fillFace gives a face to the items at the end of items that have none:
// items holding only spaces, tabs or controls take the face of what
// follows them.
func fillFace(items []*item, face *fonts.Face, position int) {
	for i := len(items) - 1; i >= 0 && items[i].face == nil; i-- {
		items[i].face, items[i].fontPosition = face, position
	}
}

func (l *Layout) description() fonts.Description {
	d := l.Style.Font
	d.Size = fonts.FromUnits(fonts.ToUnits(d.Size))
	return d
}
