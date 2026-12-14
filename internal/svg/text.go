package svg

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

func init() {
	tags["text"] = drawText
	tags["textPath"] = drawText
	tags["tspan"] = drawText
	textCascade = fixText
}

// textContext returns the context laying out the text of the document,
// created on first use with the fonts of the embedding document.
func (s *SVG) textContext() *linebreak.Context {
	if s.text == nil {
		fc := s.env.FontConfig
		if fc == nil {
			fc = fonts.NewFontConfiguration()
		}
		s.text = linebreak.NewContextShaper(fc, s.env.Shaper)
	}
	return s.text
}

// textStyleKey returns the style of the text of a node, and the values of
// the node it is made from. Only the font and the direction come from the
// node, other properties keep their initial value.
func textStyleKey(node *Node, fontSize float64) (*linebreak.Style, letterStyle) {
	key := letterStyle{
		size:   fontSize,
		family: node.Get("font-family", "sans-serif"),
		style:  node.Get("font-style", "normal"),
	}
	var families []string
	for _, family := range strings.Split(key.family, ",") {
		families = append(families, strings.Trim(family, ` "'`))
	}
	style := linebreak.NewStyle(fontSize, families...)
	style.Font.Style = key.style
	if direction := node.Get("direction", ""); direction == "ltr" || direction == "rtl" {
		style.Direction = direction
	}
	switch weight := node.Get("font-weight", "400"); weight {
	case "normal":
		style.Font.Weight = 400
	case "bold":
		style.Font.Weight = 700
	default:
		w, err := strconv.Atoi(strings.TrimFunc(weight, isSpace))
		if err != nil {
			w = 400
		}
		style.Font.Weight = w
	}
	key.direction, key.weight = style.Direction, style.Font.Weight
	return style, key
}

// textLine lays out text on a single line.
func (s *SVG) textLine(text string, style *linebreak.Style) linebreak.SplitResult {
	maxWidth := math.Inf(1)
	return linebreak.SplitFirstLine(s.textContext(), text, style, &maxWidth, 0, true, false)
}

// maxCachedLetters is the number of letters whose shape a drawing keeps. It
// is a variable for tests.
var maxCachedLetters = 256

// letterStyle is what the style of a letter is made from, see textStyleKey.
// It identifies the style within one drawing, whose letters are laid out
// with the fonts of one context.
type letterStyle struct {
	size                     float64
	family, style, direction string
	weight                   int
}

// letterKey identifies the shape of a letter in a style.
type letterKey struct {
	style  letterStyle
	letter string
}

// letterLine lays out a letter on a single line, as textLine does. The
// lines of the first letters and styles of a drawing are kept and given
// again, with the layout shared by every use of the letter.
func (s *SVG) letterLine(key letterKey, style *linebreak.Style) linebreak.SplitResult {
	if line, ok := s.letters[key]; ok {
		return line
	}
	line := s.textLine(key.letter, style)
	// A NaN size never finds its letters again.
	if len(s.letters) >= maxCachedLetters || key.style.size != key.style.size {
		return line
	}
	if s.letters == nil {
		s.letters = make(map[letterKey]linebreak.SplitResult)
	}
	s.letters[key] = line
	return line
}

// lengthList returns the lengths of a list attribute.
func lengthList(node *Node, key string, fontSize, reference float64) []float64 {
	var out []float64
	for _, v := range strings.Split(strings.TrimFunc(normalize(node.Get(key, "")), isSpace), " ") {
		out = append(out, size(v, fontSize, reference))
	}
	return out
}

// drawText draws the text of a text, tspan, textPath or a node, one letter
// at a time, and moves the text cursor after it.
func drawText(s *SVG, node *Node, fontSize float64) {
	style, styleKey := textStyleKey(node, fontSize)
	text := node.Text()
	s.charge(utf8.RuneCountInString(text), lettersPerUnit, letterWeight)
	first := s.textLine(text, style)
	width, height := first.Width, first.Height

	// Get rotations and translations.
	var x, y, dx, dy []float64
	rotate := []float64{0}
	if node.Has("x") {
		x = lengthList(node, "x", fontSize, s.innerWidth)
	}
	if node.Has("y") {
		y = lengthList(node, "y", fontSize, s.innerHeight)
	}
	if node.Has("dx") {
		dx = lengthList(node, "dx", fontSize, s.innerWidth)
	}
	if node.Has("dy") {
		dy = lengthList(node, "dy", fontSize, s.innerHeight)
	}
	if node.Has("rotate") {
		rotate = nil
		for _, v := range strings.Split(strings.TrimFunc(normalize(node.Get("rotate", "")), isSpace), " ") {
			r := 0.0
			if v != "" {
				r = radians(mustFloat(v))
			}
			rotate = append(rotate, r)
		}
	}
	lastRotate := rotate[len(rotate)-1]

	type position struct {
		x, y, dx, dy, r *float64
	}
	pop := func(list *[]float64) *float64 {
		if len(*list) == 0 {
			return nil
		}
		v := (*list)[0]
		*list = (*list)[1:]
		return &v
	}
	type letterPosition struct {
		position
		letter string
	}
	var letters []letterPosition
	for _, r := range text {
		letters = append(letters, letterPosition{
			position{pop(&x), pop(&y), pop(&dx), pop(&dy), pop(&rotate)}, string(r)})
	}

	letterSpacing := s.length(node.Get("letter-spacing", ""), fontSize)
	textLength := s.length(node.Get("textLength", ""), fontSize)
	scaleX := 1.0
	if textLength != 0 && text != "" {
		// The number of spaces to consider in the text.
		spacesCount := float64(utf8.RuneCountInString(text) - 1)
		if normalize(node.Get("lengthAdjust", "")) == "spacingAndGlyphs" {
			// Scale the letter spacing to the text length.
			widthWithSpacing := width + spacesCount*letterSpacing
			letterSpacing *= textLength / widthWithSpacing
			// The glyphs scale is what is left of the text length once the
			// scaled letter spacing is removed, divided by the original
			// width.
			spacelessTextLength := textLength - spacesCount*letterSpacing
			scaleX = spacelessTextLength / width
		} else if spacesCount != 0 {
			// Adjust the letter spacing to fit the text length.
			letterSpacing = (textLength - width) / spacesCount
		}
		width = textLength
	}

	ascent, descent := fontSize*.8, fontSize*.2

	// Align the text box vertically. Other baseline alignments are not
	// supported.
	yAlign := 0.0
	displayAnchor := node.Get("display-anchor", "")
	alignmentBaseline := node.Get("dominant-baseline", node.Get("alignment-baseline", ""))
	switch {
	case displayAnchor == "middle":
		yAlign = -height / 2
	case displayAnchor == "top":
	case displayAnchor == "bottom":
		yAlign = -height
	case alignmentBaseline == "central" || alignmentBaseline == "middle":
		yAlign = (ascent+descent)/2 - descent
	case alignmentBaseline == "text-before-edge" || alignmentBaseline == "before_edge" ||
		alignmentBaseline == "top" || alignmentBaseline == "hanging" || alignmentBaseline == "text-top":
		yAlign = ascent
	case alignmentBaseline == "text-after-edge" || alignmentBaseline == "after_edge" ||
		alignmentBaseline == "bottom" || alignmentBaseline == "text-bottom":
		yAlign = -descent
	}

	// Without text, only the cursor moves.
	if text == "" {
		first := func(list []float64, def float64) float64 {
			if len(list) > 0 {
				return list[0]
			}
			return def
		}
		s.cursorPosition = [2]float64{
			first(x, s.cursorPosition[0]) + first(dx, 0),
			first(y, s.cursorPosition[1]) + first(dy, 0),
		}
		return
	}

	// Lay the letters out.
	type laidOut struct {
		layout     *linebreak.Layout
		xPos, yPos float64
		angle      float64
		x, y       float64 // the position of the letter, before offsets
		baseline   float64
	}
	var layouts []laidOut
	for i, l := range letters {
		if l.x != nil && *l.x != 0 {
			s.cursorDPosition[0] = 0
		}
		if l.y != nil && *l.y != 0 {
			s.cursorDPosition[1] = 0
		}
		if l.dx != nil {
			s.cursorDPosition[0] += *l.dx
		}
		if l.dy != nil {
			s.cursorDPosition[1] += *l.dy
		}
		line := s.letterLine(letterKey{styleKey, l.letter}, style)
		letterX, letterY := s.cursorPosition[0], s.cursorPosition[1]
		if l.x != nil {
			letterX = *l.x
		}
		if l.y != nil {
			letterY = *l.y
		}
		width := line.Width * scaleX
		if i > 0 {
			letterX += letterSpacing
		}
		s.cursorPosition = [2]float64{letterX + width, letterY}

		xPosition := letterX + s.cursorDPosition[0]
		yPosition := letterY + s.cursorDPosition[1] + yAlign
		angle := lastRotate
		if l.r != nil {
			angle = *l.r
		}
		// The logical extents are used, not the ink extents.
		node.TextBoundingBox = node.TextBoundingBox.Extend(
			[2]float64{xPosition, yPosition - line.Baseline},
			[2]float64{xPosition + width, yPosition - line.Baseline + line.Height})
		layouts = append(layouts, laidOut{line.Layout, xPosition, yPosition, angle, letterX, letterY, line.Baseline})
	}

	// Set the state once the bounding box is known for gradients and
	// patterns, before drawing.
	// A text that cannot be drawn stops in the middle of this state, on a
	// stream that the caller does not restore when it is the group of a
	// text chunk: the stream is left balanced.
	textStream, inState, inText := s.stream, true, false
	textStream.PushState()
	defer func() {
		if inText {
			textStream.EndText()
		}
		if inState {
			textStream.PopState()
		}
	}()
	fill, stroke := s.setGraphicalState(node, fontSize, nil)
	s.stream.BeginText()
	inText = true

	type emojiLine struct {
		x, y, baseline float64
		emojis         []stream.Emoji
	}
	var emojiLines []emojiLine
	for _, l := range layouts {
		// A layout shared by letters is laid out again once, by its first
		// letter, and keeps its shape for the others.
		if l.layout.Released() {
			l.layout.Reactivate(style)
		}
		s.fillStroke(fill, stroke, false, true)
		m := matrix.New(scaleX, 0, 0, -1, l.xPos, l.yPos)
		if l.angle != 0 {
			if math.IsInf(l.angle, 0) {
				fail("infinite text rotation")
			}
			a, c := math.Cos(l.angle), math.Sin(l.angle)
			m = matrix.New(a, -c, c, a, 0, 0).Mul(m)
		}
		showFirstLine(s.stream, l.layout, fontSize, m)
		emojiLines = append(emojiLines, emojiLine{l.x, l.y, l.baseline, s.stream.TakeEmojis()})
	}

	s.stream.EndText()
	s.stream.PopState()
	inText, inState = false, false

	// Color glyphs are drawn at the position of their letter, without the
	// offsets, scale and rotation of the text.
	for _, l := range emojiLines {
		images.DrawEmojis(s.stream, fontSize, l.x, l.y, l.baseline, "auto", l.emojis)
	}
}

// showFirstLine shows the first line of a layout with the given text
// matrix.
func showFirstLine(st *stream.Stream, layout *linebreak.Layout, fontSize float64, m matrix.Matrix) {
	// Lines with only invisible characters have nothing to show.
	if strings.TrimSpace(layout.Text) == "" || fontSize < stream.MinFontSize {
		return
	}
	line := layout.FirstLine()
	st.SetTextMatrix(m.Values())
	st.ShowLine(line, layout.Text)
}

var (
	newlines      = regexp.MustCompile("[\n\r]")
	controlSpaces = regexp.MustCompile("[\n\r\t]")
	spaces        = regexp.MustCompile(" +")
)

// processWhitespace replaces newlines by spaces, and merges spaces when they
// are not preserved.
func processWhitespace(s string, preserve bool) string {
	if s == "" {
		return ""
	}
	if preserve {
		return controlSpaces.ReplaceAllString(s, " ")
	}
	s = newlines.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\t", " ")
	return spaces.ReplaceAllString(s, " ")
}

// fixText fixes the white space of a text, textPath or a node and of its
// descendants, and makes its children from its child elements and from
// the text that follows them.
func fixText(node *Node) {
	children, _ := textChildren(node, node.elementChildren(), true, true)
	elements := make([]*element, len(children))
	for i, child := range children {
		elements[i] = child.el
	}
	node.childElements, node.hasChildElements = elements, true
}

// textChildren fixes the white space of the text of node and of its child
// elements, and returns the children of node: its child elements and
// anonymous tspan elements for the text that follows them. trailingSpace
// is whether the text before ends with a space.
func textChildren(node *Node, childElements []*element, trailingSpace, textRoot bool) ([]*Node, bool) {
	var children []*Node
	preserve := node.Get(xmlSpace, "") == "preserve"
	node.SetText(processWhitespace(node.Text(), preserve))
	if trailingSpace && !preserve {
		node.SetText(strings.TrimLeft(node.Text(), " "))
	}

	// The rotations of every node are read, so that invalid ones fail the
	// document before anything is drawn, but only those of the text root
	// are kept, given for each of its own letters.
	var originalRotate []float64
	for _, v := range strings.Split(strings.TrimFunc(normalize(node.Get("rotate", "")), isSpace), " ") {
		if v != "" {
			originalRotate = append(originalRotate, mustFloat(v))
		}
	}
	if textRoot {
		if len(originalRotate) > 0 {
			rotations := make([]string, utf8.RuneCountInString(node.Text()))
			for i := range rotations {
				r := originalRotate[len(originalRotate)-1]
				if i < len(originalRotate) {
					r = originalRotate[i]
				}
				rotations[i] = formatFloat(r)
			}
			node.Attrib["rotate"] = strings.Join(rotations, " ")
		}
	}

	if node.Text() != "" {
		trailingSpace = strings.HasSuffix(node.Text(), " ")
	}
	for i, childElement := range childElements {
		if childElement.Tag() == "{"+svgNamespace+"}tref" || childElement.Tag() == "tref" {
			fail("tref elements are not supported")
		}
		child := newNode(childElement, node.style)
		childPreserve := child.Get(xmlSpace, "") == "preserve"
		child.SetText(processWhitespace(childElement.Text, childPreserve))
		textChildren(child, childElement.children, trailingSpace, false)
		trailingSpace = strings.HasSuffix(child.Text(), " ")
		children = append(children, child)
		tail := processWhitespace(childElement.Tail, preserve)
		if textRoot && i == len(childElements)-1 && !preserve {
			tail = strings.TrimRight(tail, " ")
		}
		if tail != "" {
			anonymous := newNode(&element{Space: svgNamespace, Local: "tspan", Text: tail, parent: node.el}, node.style)
			if trailingSpace && !preserve {
				anonymous.SetText(strings.TrimLeft(anonymous.Text(), " "))
			}
			if anonymous.Text() != "" {
				trailingSpace = strings.HasSuffix(anonymous.Text(), " ")
			}
			children = append(children, anonymous)
		}
	}

	if textRoot && len(children) == 0 && !preserve {
		node.SetText(strings.TrimRight(node.Text(), " "))
	}
	return children, trailingSpace
}
