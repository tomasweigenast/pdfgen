package fuzzdoc

import (
	"strconv"
	"strings"
)

// Feature is a set of grammar groups a generated document may use.
type Feature uint32

// The feature groups. Block and inline flow is always available because
// every other group needs elements to attach to; FlowBlocks only enables its
// extra properties (margins, padding, sizes, white-space, overflow).
const (
	FlowBlocks Feature = 1 << iota
	Floats
	Positioned
	Tables
	Flex
	Grid
	Columns
	PageRules
	Counters
	Decoration
	SVG
	Images

	// All enables every group.
	All = FlowBlocks | Floats | Positioned | Tables | Flex | Grid | Columns |
		PageRules | Counters | Decoration | SVG | Images
)

// Default bounds of a Config whose fields are zero.
const (
	DefaultMaxNodes = 64
	DefaultMaxBytes = 16 << 10
	DefaultMaxSpan  = 20
)

// Config bounds and focuses the generated documents.
type Config struct {
	// Features selects the grammar groups. Zero means All.
	Features Feature
	// MaxNodes caps the number of nodes in the body: each HTML element
	// counts once, and so does each SVG shape, even one written as several
	// elements (a gradient in its defs, a line in a group). Zero means DefaultMaxNodes.
	MaxNodes int
	// MaxBytes caps the length of the whole document. Zero means
	// DefaultMaxBytes. Values below 512 are raised to 512 so the fixed
	// skeleton always fits.
	MaxBytes int
	// MaxSpan caps column and row spans, grid line numbers, column counts
	// and similar repetition counts. Zero means DefaultMaxSpan.
	MaxSpan int
}

func (c Config) normalized() Config {
	if c.Features == 0 {
		c.Features = All
	}
	if c.MaxNodes <= 0 {
		c.MaxNodes = DefaultMaxNodes
	}
	if c.MaxBytes <= 0 {
		c.MaxBytes = DefaultMaxBytes
	}
	if c.MaxBytes < 512 {
		c.MaxBytes = 512
	}
	if c.MaxSpan <= 0 {
		c.MaxSpan = DefaultMaxSpan
	}
	return c
}

// Generate returns the document that data describes under cfg. It never
// fails: exhausted input reads as zeros, which select the first, simplest
// alternative of every choice. The result has at most cfg.MaxNodes body
// elements and at most cfg.MaxBytes bytes.
func Generate(data []byte, cfg Config) string {
	g := &gen{in: data, cfg: cfg.normalized()}
	return g.document()
}

type gen struct {
	in    []byte
	pos   int
	cfg   Config
	nodes int
	out   strings.Builder
	// closing is the length of the end tags still owed, reserved in the
	// byte budget so the document stays well formed when it stops growing.
	closing int
}

func (g *gen) byte() byte {
	if g.pos >= len(g.in) {
		return 0
	}
	b := g.in[g.pos]
	g.pos++
	return b
}

// n returns a choice in [0, k).
func (g *gen) n(k int) int {
	if k <= 1 {
		return 0
	}
	v := int(g.byte())
	if k > 256 {
		v = v<<8 | int(g.byte())
	}
	return v % k
}

func (g *gen) has(f Feature) bool { return g.cfg.Features&f != 0 }

func (g *gen) pick(options ...string) string { return options[g.n(len(options))] }

// fits reports whether s can be written without breaking the byte budget.
func (g *gen) fits(s string) bool {
	return g.out.Len()+len(s)+g.closing <= g.cfg.MaxBytes
}

// write appends s if it fits and reports whether it did.
func (g *gen) write(s string) bool {
	if !g.fits(s) {
		return false
	}
	g.out.WriteString(s)
	return true
}

const (
	head = "<!DOCTYPE html><html><head><style>"
	mid  = "</style></head><body>"
	tail = "</body></html>"
)

func (g *gen) document() string {
	g.out.WriteString(head)
	// The stylesheet gets at most half of the budget so the body always
	// has room for some elements.
	cssBudget := (g.cfg.MaxBytes - len(head) - len(mid) - len(tail)) / 2
	g.closing = len(mid) + len(tail)
	g.stylesheet(len(head) + cssBudget)
	g.out.WriteString(mid)
	g.closing = len(tail)
	for g.nodes < g.cfg.MaxNodes && g.pos < len(g.in) {
		if !g.element(0) {
			break
		}
	}
	g.closing = 0
	g.out.WriteString(tail)
	return g.out.String()
}

// Hostile values. Each list starts with a benign value so that zero bytes
// yield a plain document.

func (g *gen) length() string {
	switch g.n(12) {
	case 0:
		return "10px"
	case 1:
		return "0"
	case 2:
		return "-" + g.number() + "px"
	case 3:
		return g.pick("1e9px", "99999999px", "1e30px", "3.4e38px")
	case 4:
		return g.percent()
	case 5:
		return "calc(" + g.percent() + " " + g.pick("-", "+") + " " + g.number() + "px)"
	case 6:
		return "calc(" + g.number() + "px * " + g.pick("0", "-1", "1e9", "0.5") + ")"
	case 7:
		return g.number() + g.pick("em", "rem", "ex", "ch")
	case 8:
		return g.number() + g.pick("vw", "vh", "vmin", "vmax")
	case 9:
		return g.number() + g.pick("pt", "mm", "cm", "in", "pc", "q")
	case 10:
		return "0.0001px"
	default:
		return g.number() + "px"
	}
}

func (g *gen) number() string {
	return g.pick("0", "1", "3", "7.5", "50", "333", "1000", "65536", "1e6")
}

func (g *gen) percent() string {
	return g.pick("50%", "0%", "100%", "150%", "1000%", "-50%", "99999%")
}

func (g *gen) lengthOrAuto() string {
	if g.n(5) == 0 {
		return "auto"
	}
	return g.length()
}

func (g *gen) integer() string {
	switch g.n(6) {
	case 0:
		return "1"
	case 1:
		return "0"
	case 2:
		return "-" + strconv.Itoa(1+g.n(g.cfg.MaxSpan))
	case 3:
		return strconv.Itoa(g.cfg.MaxSpan)
	default:
		return strconv.Itoa(1 + g.n(g.cfg.MaxSpan))
	}
}

func (g *gen) span() string { return strconv.Itoa(g.n(g.cfg.MaxSpan + 1)) }

func (g *gen) color() string {
	return g.pick("red", "blue", "#0f0", "transparent", "rgba(0,0,0,0.5)",
		"currentcolor", "hsl(120 100% 50%)", "#12345678")
}

// Stylesheet.

func (g *gen) stylesheet(limit int) {
	if g.has(PageRules) {
		g.pageRule(limit)
	}
	rules := g.n(8)
	for i := 0; i < rules && g.pos < len(g.in); i++ {
		var r strings.Builder
		r.WriteString(g.selector())
		r.WriteString("{")
		for d := 1 + g.n(4); d > 0; d-- {
			r.WriteString(g.declaration())
			r.WriteString(";")
		}
		r.WriteString("}")
		if g.out.Len()+r.Len() > limit || !g.write(r.String()) {
			return
		}
	}
}

func (g *gen) selector() string {
	s := g.pick("div", "p", "span", ".a", ".b", "#x", "*", "body", "td", "li",
		"div > p", "p + p", ":first-child", "div:nth-child(2n+1)")
	if g.has(Counters) && g.n(3) == 0 {
		s += g.pick("::before", "::after", "::marker")
	}
	return s
}

func (g *gen) pageRule(limit int) {
	var r strings.Builder
	r.WriteString("@page")
	r.WriteString(g.pick("", ":first", ":left", ":right", ":blank", " named"))
	r.WriteString("{size:")
	r.WriteString(g.pick("200px 150px", "a4", "letter landscape", "0 0", "1px",
		"1e6px 1e6px", "-10px 50px", "100% 100%"))
	r.WriteString(";margin:")
	r.WriteString(g.length())
	for m := g.n(4); m > 0; m-- {
		r.WriteString(";")
		r.WriteString(g.pick("padding:", "border:solid ", "bleed:", "marks:crop;margin:"))
		r.WriteString(g.length())
	}
	r.WriteString(";")
	for m := g.n(4); m > 0; m-- {
		r.WriteString(g.pick("@top-left", "@top-center", "@top-right", "@bottom-center",
			"@left-middle", "@right-bottom", "@top-left-corner", "@bottom-right-corner"))
		r.WriteString("{content:")
		r.WriteString(g.content())
		r.WriteString(";width:")
		r.WriteString(g.lengthOrAuto())
		r.WriteString(";height:")
		r.WriteString(g.lengthOrAuto())
		r.WriteString("}")
	}
	r.WriteString("}")
	if g.out.Len()+r.Len() <= limit {
		g.write(r.String())
	}
}

func (g *gen) content() string {
	if !g.has(Counters) {
		return g.pick(`"x"`, `""`, "none")
	}
	return g.pick(`"x"`, "counter(c)", "counter(page)", "counter(pages)",
		`counters(c, ".")`, "counter(c, upper-roman)", "attr(id)",
		`string(s)`, "element(e)", `"a" counter(c, lower-greek) "b"`,
		"leader('.')", `target-counter(attr(href), page)`, "open-quote", "none")
}

// declaration picks a property and value among the enabled groups.
func (g *gen) declaration() string {
	var groups []func() string
	groups = append(groups, g.flowDecl)
	if g.has(Floats) {
		groups = append(groups, g.floatDecl)
	}
	if g.has(Positioned) {
		groups = append(groups, g.positionDecl)
	}
	if g.has(Tables) {
		groups = append(groups, g.tableDecl)
	}
	if g.has(Flex) {
		groups = append(groups, g.flexDecl)
	}
	if g.has(Grid) {
		groups = append(groups, g.gridDecl)
	}
	if g.has(Columns) {
		groups = append(groups, g.columnsDecl)
	}
	if g.has(PageRules) {
		groups = append(groups, g.pagedDecl)
	}
	if g.has(Counters) {
		groups = append(groups, g.counterDecl)
	}
	if g.has(Decoration) {
		groups = append(groups, g.decorationDecl)
	}
	return groups[g.n(len(groups))]()
}

func (g *gen) flowDecl() string {
	if !g.has(FlowBlocks) {
		return "display:" + g.pick("block", "inline", "inline-block", "none")
	}
	switch g.n(10) {
	case 0:
		return "display:" + g.pick("block", "inline", "inline-block", "none",
			"list-item", "flow-root", "contents")
	case 1:
		return g.pick("width:", "height:", "min-width:", "max-width:",
			"min-height:", "max-height:") + g.lengthOrAuto()
	case 2:
		return g.pick("margin:", "margin-top:", "margin-left:", "margin-bottom:") + g.lengthOrAuto()
	case 3:
		return g.pick("padding:", "padding-left:", "text-indent:", "line-height:",
			"letter-spacing:", "word-spacing:") + g.length()
	case 4:
		return "font-size:" + g.length()
	case 5:
		return "white-space:" + g.pick("normal", "pre", "nowrap", "pre-wrap", "break-spaces")
	case 6:
		return "overflow:" + g.pick("visible", "hidden", "auto")
	case 7:
		return g.pick("text-align:justify", "text-align:right", "vertical-align:super",
			"vertical-align:"+g.length(), "direction:rtl", "hyphens:auto", "overflow-wrap:anywhere")
	case 8:
		return g.pick("box-sizing:border-box", "word-break:break-all",
			"text-overflow:ellipsis", "orphans:"+g.integer(), "widows:"+g.integer())
	default:
		return "line-clamp:" + g.integer()
	}
}

func (g *gen) floatDecl() string {
	return g.pick("float:left", "float:right", "clear:both", "clear:left",
		"shape-outside:none", "float:"+g.pick("left", "right", "footnote"))
}

func (g *gen) positionDecl() string {
	switch g.n(3) {
	case 0:
		return "position:" + g.pick("relative", "absolute", "fixed", "static", "running(e)")
	case 1:
		return g.pick("top:", "left:", "right:", "bottom:") + g.lengthOrAuto()
	default:
		return "z-index:" + g.integer()
	}
}

func (g *gen) tableDecl() string {
	switch g.n(4) {
	case 0:
		return "display:" + g.pick("table", "table-row", "table-cell", "inline-table",
			"table-caption", "table-row-group", "table-header-group", "table-column")
	case 1:
		return "border-collapse:" + g.pick("collapse", "separate")
	case 2:
		return "border-spacing:" + g.length()
	default:
		return "table-layout:" + g.pick("auto", "fixed")
	}
}

func (g *gen) flexDecl() string {
	switch g.n(5) {
	case 0:
		return "display:" + g.pick("flex", "inline-flex")
	case 1:
		return "flex-direction:" + g.pick("row", "column", "row-reverse", "column-reverse")
	case 2:
		return "flex:" + g.pick("1", "0 0 auto", "-1", "1e9 1 0", "1 1 "+g.length())
	case 3:
		return g.pick("flex-wrap:wrap", "flex-wrap:wrap-reverse", "align-items:stretch",
			"justify-content:space-between", "align-content:center", "order:"+g.integer())
	default:
		return g.pick("gap:", "row-gap:", "flex-basis:") + g.length()
	}
}

func (g *gen) gridDecl() string {
	switch g.n(5) {
	case 0:
		return "display:" + g.pick("grid", "inline-grid")
	case 1:
		return g.pick("grid-template-columns:", "grid-template-rows:") + g.track()
	case 2:
		return g.pick("grid-column:", "grid-row:") + g.pick(g.integer(),
			g.integer()+"/"+g.integer(), "span "+g.span(), "1/-1", "auto")
	case 3:
		return g.pick("grid-auto-flow:dense", "grid-auto-flow:column",
			"grid-auto-rows:"+g.length(), `grid-template-areas:"a b" "a c"`, "grid-area:a")
	default:
		return "gap:" + g.length()
	}
}

func (g *gen) track() string {
	return g.pick("1fr 1fr", "repeat("+g.span()+", 1fr)", "100px auto",
		"minmax("+g.length()+", 1fr)", "repeat(auto-fill, "+g.length()+")",
		"fit-content("+g.length()+")", "min-content max-content", "0fr", "1e9fr")
}

func (g *gen) columnsDecl() string {
	switch g.n(4) {
	case 0:
		return "columns:" + g.span()
	case 1:
		return g.pick("column-width:", "column-gap:") + g.length()
	case 2:
		return "column-span:" + g.pick("all", "none")
	default:
		return "column-fill:" + g.pick("auto", "balance") + ";column-rule:solid " + g.length()
	}
}

func (g *gen) pagedDecl() string {
	return g.pick("break-before:page", "break-after:page", "break-inside:avoid",
		"page:named", "break-before:column", "page-break-after:always",
		"break-before:"+g.pick("left", "right", "recto", "avoid-page"))
}

func (g *gen) counterDecl() string {
	switch g.n(5) {
	case 0:
		return "content:" + g.content()
	case 1:
		return g.pick("counter-reset:", "counter-increment:", "counter-set:") +
			g.pick("c", "c "+g.integer(), "c 2147483647", "c -2147483648", "page 1", "none")
	case 2:
		return "list-style:" + g.pick("decimal", "upper-roman", "disc inside", "none",
			`"*"`, "lower-alpha")
	case 3:
		return g.pick("string-set:s content()", "bookmark-level:"+g.integer(),
			"bookmark-label:content()", "quotes:none")
	default:
		return "footnote-display:" + g.pick("block", "inline", "compact")
	}
}

func (g *gen) decorationDecl() string {
	switch g.n(8) {
	case 0:
		return "border:" + g.length() + " " + g.pick("solid", "dashed", "dotted",
			"double", "groove", "outset", "none") + " " + g.color()
	case 1:
		return "border-radius:" + g.length() + " " + g.percent()
	case 2:
		return "background:" + g.color() + g.pick("",
			" linear-gradient(red, blue)", " radial-gradient(circle, red 0%, blue 1000%)",
			" repeating-linear-gradient(45deg, red 0, blue 0)")
	case 3:
		return "box-shadow:" + g.length() + " " + g.length() + " " + g.length() +
			g.pick("", " inset", " "+g.color())
	case 4:
		return "transform:" + g.pick("rotate(45deg)", "scale(0)", "scale(-1, 1e9)",
			"translate("+g.length()+")", "skew(90deg)", "matrix(0,0,0,0,0,0)",
			"matrix(1e30,0,0,1e30,0,0)", "rotate(1e30deg)")
	case 5:
		return g.pick("opacity:", "outline-width:") + g.pick("0", "0.5", "-1", "2")
	case 6:
		return "background-size:" + g.pick("cover", "contain", "0 0", g.length()) +
			";background-repeat:" + g.pick("repeat", "round", "space")
	default:
		return "outline:" + g.length() + " solid " + g.color()
	}
}

// Body.

// element writes one element, its children and maybe text, and reports
// whether anything was written; false means the byte budget is spent.
func (g *gen) element(depth int) bool {
	if g.nodes >= g.cfg.MaxNodes {
		return false
	}
	var kinds []func(int) bool
	kinds = append(kinds, g.flowElement, g.flowElement, g.textElement)
	if g.has(Tables) {
		kinds = append(kinds, g.tableElement)
	}
	if g.has(SVG) {
		kinds = append(kinds, g.svgElement)
	}
	if g.has(Images) {
		kinds = append(kinds, g.imageElement)
	}
	return kinds[g.n(len(kinds))](depth)
}

// open writes a start tag and reserves its end tag.
func (g *gen) open(tag, attrs string) bool {
	if g.nodes >= g.cfg.MaxNodes {
		return false
	}
	start := "<" + tag + attrs + ">"
	if g.out.Len()+len(start)+len(tag)+3+g.closing > g.cfg.MaxBytes {
		return false
	}
	g.out.WriteString(start)
	g.nodes++
	g.closing += len(tag) + 3
	return true
}

func (g *gen) close(tag string) {
	g.closing -= len(tag) + 3
	g.out.WriteString("</" + tag + ">")
}

func (g *gen) attrs() string {
	var a strings.Builder
	switch g.n(4) {
	case 1:
		a.WriteString(` class="a"`)
	case 2:
		a.WriteString(` class="b" id="x"`)
	case 3:
		a.WriteString(` class="a b"`)
	}
	if g.n(3) == 0 {
		a.WriteString(` style="`)
		for d := 1 + g.n(3); d > 0; d-- {
			a.WriteString(strings.ReplaceAll(g.declaration(), `"`, "'"))
			a.WriteString(";")
		}
		a.WriteString(`"`)
	}
	return a.String()
}

func (g *gen) children(depth int) {
	if depth >= 8 {
		return
	}
	for c := g.n(4); c > 0 && g.nodes < g.cfg.MaxNodes; c-- {
		if !g.element(depth + 1) {
			return
		}
	}
}

func (g *gen) flowElement(depth int) bool {
	tag := g.pick("div", "p", "span", "section", "ul", "li", "h1", "pre", "b", "a", "br")
	attrs := g.attrs()
	if tag == "a" {
		attrs += ` href="#x"`
	}
	if !g.open(tag, attrs) {
		return false
	}
	if tag != "br" {
		g.text()
		g.children(depth)
		g.close(tag)
	} else {
		g.closing -= len(tag) + 3
	}
	return true
}

func (g *gen) textElement(int) bool {
	if !g.open("span", g.attrs()) {
		return false
	}
	g.text()
	g.close("span")
	return true
}

func (g *gen) text() {
	g.write(g.pick("", "Lorem ipsum dolor sit amet ", "word ",
		"averyveryveryverylongwordwithoutanybreakopportunity ",
		"a\u00adb\u00adc ", "\u05d0\u05d1 abc ", "x\u200by ", "&nbsp;&nbsp; ",
		"\t  spaced\n\ntext ", "first-letter. Sentence ", "\U0001F600 "))
}

func (g *gen) tableElement(depth int) bool {
	if !g.open("table", g.attrs()) {
		return false
	}
	if g.n(3) == 0 && g.open("caption", "") {
		g.text()
		g.close("caption")
	}
	if g.n(2) == 0 && g.open("colgroup", "") {
		for c := g.n(3); c > 0; c-- {
			if g.open("col", ` span="`+g.span()+`"`+g.attrs()) {
				g.closing -= len("col") + 3
			}
		}
		g.close("colgroup")
	}
	group := g.pick("tbody", "thead", "tfoot")
	if g.open(group, "") {
		for r := 1 + g.n(3); r > 0 && g.nodes < g.cfg.MaxNodes; r-- {
			if !g.open("tr", g.attrs()) {
				break
			}
			for c := 1 + g.n(3); c > 0 && g.nodes < g.cfg.MaxNodes; c-- {
				cell := g.pick("td", "th")
				attrs := g.attrs()
				if g.n(2) == 0 {
					attrs += ` colspan="` + g.span() + `"`
				}
				if g.n(2) == 0 {
					attrs += ` rowspan="` + g.span() + `"`
				}
				if !g.open(cell, attrs) {
					break
				}
				g.text()
				if depth < 3 && g.n(4) == 0 {
					g.children(depth)
				}
				g.close(cell)
			}
			g.close("tr")
		}
		g.close(group)
	}
	g.close("table")
	return true
}

func (g *gen) svgElement(int) bool {
	attrs := ` width="` + g.svgNumber() + `" height="` + g.svgNumber() + `"`
	if g.n(2) == 0 {
		attrs += ` viewBox="` + g.pick("0 0 10 10", "0 0 0 0", "-5 -5 1e9 1e9",
			"0 0 -10 10") + `"`
	}
	if !g.open("svg", attrs) {
		return false
	}
	for s := 1 + g.n(4); s > 0 && g.nodes < g.cfg.MaxNodes; s-- {
		shape := g.svgShape()
		if !g.write(shape) {
			break
		}
		g.nodes++
	}
	g.close("svg")
	return true
}

func (g *gen) svgNumber() string {
	return g.pick("20", "0", "-5", "100%", "1e9", "150%", "0.001", "auto")
}

func (g *gen) svgShape() string {
	paint := ` fill="` + g.pick("red", "none", "url(#gr)", "url(#missing)", "currentColor") +
		`" stroke="` + g.pick("none", "blue", "url(#gr)") +
		`" stroke-width="` + g.svgNumber() + `"`
	if g.n(4) == 0 {
		paint += ` transform="` + g.pick("rotate(45)", "scale(0)", "scale(1e30)",
			"matrix(0 0 0 0 0 0)", "translate(-1e9)", "skewX(90)") + `"`
	}
	switch g.n(8) {
	case 0:
		return `<rect x="1" y="1" width="` + g.svgNumber() + `" height="` + g.svgNumber() +
			`" rx="` + g.svgNumber() + `"` + paint + `/>`
	case 1:
		return `<circle cx="5" cy="5" r="` + g.svgNumber() + `"` + paint + `/>`
	case 2:
		return `<ellipse cx="5" cy="5" rx="` + g.svgNumber() + `" ry="` + g.svgNumber() +
			`"` + paint + `/>`
	case 3:
		return `<path d="` + g.pick("M0 0L10 10Z", "M0 0A5 5 0 1 1 10 10",
			"M0 0C1e30 1e30 -1e30 0 5 5", "M0 0Q0 0 0 0z", "L5", "M1e9 1e9 l1 1",
			"M0 0 A0 0 0 0 0 0 0") + `"` + paint + `/>`
	case 4:
		return `<polyline points="` + g.pick("0,0 10,10 0,10", "0", "1e30,1e30 -1e30,0",
			"") + `"` + paint + `/>`
	case 5:
		return `<text x="1" y="8" font-size="` + g.svgNumber() + `"` + paint + `>Ab</text>`
	case 6:
		return `<defs><linearGradient id="gr" gradientTransform="` +
			g.pick("rotate(0)", "scale(0)") + `"><stop offset="` +
			g.pick("0", "-1", "2") + `" stop-color="red"/><stop offset="1"/>` +
			`</linearGradient></defs>`
	default:
		return `<g opacity="` + g.pick("1", "0", "-1", "0.5") + `"><line x1="0" y1="0" x2="` +
			g.svgNumber() + `" y2="5"` + paint + `/></g>`
	}
}

// Images are tiny so a fuzz iteration stays cheap. The PNG is 1×1 pixel;
// the GIF is 1×1; the SVG is valid; the last ones are corrupt on purpose.
var images = []string{
	"data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFBQIAX8jx0gAAAABJRU5ErkJggg==",
	"data:image/gif;base64,R0lGODlhAQABAIAAAP///wAAACH5BAEAAAAALAAAAAABAAEAAAICRAEAOw==",
	"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='4'%3E%3Crect width='4' height='4' fill='red'/%3E%3C/svg%3E",
	"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg'%3E%3C/svg%3E",
	"data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB",
	"data:image/jpeg;base64,/9j/4AAQ",
	"data:,notanimage",
}

func (g *gen) imageElement(int) bool {
	src := images[g.n(len(images))]
	attrs := ` src="` + src + `"` + g.attrs()
	if g.n(2) == 0 {
		attrs += ` width="` + g.svgNumber() + `"`
	}
	if g.n(3) == 0 {
		attrs += ` alt="alt text"`
	}
	if !g.open("img", attrs) {
		return false
	}
	g.closing -= len("img") + 3
	return true
}
