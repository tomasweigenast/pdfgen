package cascade

import (
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/counters"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/selector"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/css/validation"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// Origin is where a stylesheet comes from (CSS Cascade 5 §6.3).
type Origin uint8

const (
	// UserAgent is the default stylesheet of the renderer.
	UserAgent Origin = iota
	// User is a stylesheet given by the user of the renderer.
	User
	// Author is a stylesheet of the document.
	Author
)

// precedence orders declarations by origin and importance (CSS Cascade 5
// §6.1): user agent, user, author, important author, important user.
func precedence(origin Origin, important bool) int {
	switch {
	case origin == UserAgent:
		return 1
	case origin == User && !important:
		return 2
	case origin == Author && !important:
		return 3
	case origin == Author:
		return 4
	}
	return 5
}

// SheetEntry is a stylesheet with its origin. A non-nil Specificity
// replaces the specificity of every selector of the stylesheet, as for
// presentational hints.
type SheetEntry struct {
	Sheet       *Stylesheet
	Origin      Origin
	Specificity *[3]int
}

// Options configure ComputeAll.
type Options struct {
	// Environment loads the stylesheets of the document and receives their
	// fonts, counter styles and color profiles. Missing registries are
	// created.
	Environment *Environment
	// UserStylesheets are the stylesheets given by the user.
	UserStylesheets []*Stylesheet
	// UAStylesheets replace the default user agent stylesheets when not
	// nil.
	UAStylesheets []*Stylesheet
	// PresentationalHints turns presentational HTML attributes into styles.
	PresentationalHints bool
	// Forms adds the user agent styles of form controls.
	Forms bool
	// Targets receives the anchors of the document.
	Targets *targets.Collector
}

type styleKey struct {
	element *html.Element
	pseudo  string
}

func (p PageType) key() string { return fmt.Sprintf("%#v", p) }

type pageKey struct {
	page   string
	pseudo string
}

// StyleFor holds the computed styles of the elements, pseudo-elements and
// page types of a document.
type StyleFor struct {
	ctx    *computed.Context
	doc    *html.Document
	sheets []SheetEntry

	cascaded map[styleKey]computed.Cascaded
	// pseudoOrder lists the pseudo-elements with cascaded declarations, in
	// the order their styles are computed.
	pseudoOrder []styleKey
	styles      map[styleKey]*computed.Style

	pageStyles map[pageKey]*computed.Style
	// pageTypeStyles keeps the styles of the page types by the @page
	// selectors that match them (see pageMatches), so that the pages that
	// match the same selectors share their styles.
	pageTypeStyles map[string]map[string]*computed.Style
}

// ComputeAll finds the stylesheets of a document and computes the styles of
// its elements and pseudo-elements. The error is a fatal fetching error.
func ComputeAll(doc *html.Document, opts Options) (*StyleFor, error) {
	env := opts.Environment
	if env == nil {
		env = &Environment{}
	}
	if env.CounterStyle == nil {
		env.CounterStyle = counters.Registry{}
	}
	if env.FontConfig == nil {
		env.FontConfig = fonts.NewFontConfiguration()
	}
	// Styles the user sheets already registered keep precedence over the
	// predefined ones; author sheets are parsed below and replace them.
	for name, style := range UACounterStyle() {
		if _, defined := env.CounterStyle[name]; !defined {
			env.CounterStyle[name] = style
		}
	}

	var sheets []SheetEntry
	ua := opts.UAStylesheets
	if ua == nil {
		ua = UAStylesheets(opts.Forms)
	}
	for _, s := range ua {
		sheets = append(sheets, SheetEntry{Sheet: s, Origin: UserAgent})
	}
	if opts.PresentationalHints {
		sheets = append(sheets, SheetEntry{Sheet: PresentationalHintsStylesheet(), Origin: Author, Specificity: &[3]int{}})
	}
	for _, s := range FindStylesheets(doc, env) {
		sheets = append(sheets, SheetEntry{Sheet: s, Origin: Author})
	}
	for _, s := range opts.UserStylesheets {
		sheets = append(sheets, SheetEntry{Sheet: s, Origin: User})
	}
	if err := env.Err(); err != nil {
		return nil, err
	}
	ctx := computed.NewContext(env.FontConfig)
	ctx.Logger = env.Logger
	return NewStyleFor(doc, sheets, opts.PresentationalHints, ctx, opts.Targets), nil
}

// apply cascades a declaration: it replaces the current one unless that
// one is heavier.
func apply(style computed.Cascaded, d validation.Declaration, w computed.Weight) {
	if old, ok := style[d.Name]; !ok || old.Weight.Compare(w) <= 0 {
		style[d.Name] = computed.Declared{Value: d.Value, Weight: w}
	}
}

// NewStyleFor cascades the declarations of the stylesheets and of the style
// attributes for every element, then computes the styles of the elements,
// in tree order, and of their pseudo-elements.
func NewStyleFor(doc *html.Document, sheets []SheetEntry, presentationalHints bool, ctx *computed.Context, collector *targets.Collector) *StyleFor {
	logging.Progressf("Step 3 - Applying CSS")
	sf := &StyleFor{
		ctx:            ctx,
		doc:            doc,
		sheets:         sheets,
		cascaded:       map[styleKey]computed.Cascaded{},
		styles:         map[styleKey]*computed.Style{},
		pageStyles:     map[pageKey]*computed.Style{},
		pageTypeStyles: map[string]map[string]*computed.Style{},
	}

	unlayered := math.Inf(1)
	withAttributes := map[*html.Element]bool{}
	var logger *slog.Logger
	if ctx != nil {
		logger = ctx.Logger
	}
	for _, a := range styleAttributes(logger, doc, presentationalHints) {
		style := sf.cascadedFor(styleKey{a.element, ""})
		withAttributes[a.element] = true
		for _, d := range a.declarations {
			apply(style, d, computed.Weight{Precedence: precedence(Author, d.Important), Layer: unlayered, Specificity: a.specificity})
		}
	}

	// Styles are computed in tree order, so that parents come before their
	// children. Elements with the same parent style, attributes and rules
	// share their style.
	c := cascader{
		sf:       sf,
		blockIDs: map[*ruleBlock]uint64{},
		styleIDs: map[*computed.Style]uint64{},
		shared:   map[string]*computed.Style{},
		cascaded: map[string]cascadedRules{},
		pseudos:  map[pseudoStyleKey]*computed.Style{},
	}
	for _, el := range doc.Elements() {
		parent := el.ParentElement()
		c.trim()
		c.match(el)
		if withAttributes[el] {
			// The attributes of an element are its own: its style is not
			// shared.
			c.cascade(el, true, cascadeElement)
			sf.setComputedStyles(el, parent, "", collector)
			delete(sf.cascaded, styleKey{el, ""})
			c.cascade(el, true, cascadePseudos)
			continue
		}
		key := c.styleKey(parent)
		if s, ok := c.shared[string(key)]; ok {
			// The element shares a computed style: its own cascaded
			// declarations would never be read.
			sf.styles[styleKey{el, ""}] = s
			c.cascade(el, false, cascadePseudos)
			continue
		}
		// cascade reuses the storage of key.
		stored := string(key)
		c.cascade(el, false, cascadeElement)
		sf.setComputedStyles(el, parent, "", collector)
		c.shared[stored] = sf.styles[styleKey{el, ""}]
		// The declarations of an element are only read to compute its
		// style; dropping them lets the next elements reuse their space.
		delete(sf.cascaded, styleKey{el, ""})
		c.cascade(el, false, cascadePseudos)
	}

	// The pseudo-elements that declare an anchor have their own style,
	// computed last so that the collector meets their anchors after those
	// of the elements. Only pseudo-elements with declarations exist.
	for _, k := range sf.pseudoOrder {
		sf.setComputedStyles(k.element, k.element, k.pseudo, collector)
	}
	sf.cascaded, sf.pseudoOrder = nil, nil
	return sf
}

// step is a rule block that an element or one of its pseudo-elements
// matches, with the weight of its declarations.
type step struct {
	pseudo      string
	entry       int
	block       *ruleBlock
	specificity [3]int
	layer       float64
}

// cascadedRules is the declarations cascaded from a sequence of rule
// blocks, with a number that identifies the sequence.
type cascadedRules struct {
	declarations computed.Cascaded
	id           uint64
}

// pseudoStyleKey identifies the style of a pseudo-element: the style of its
// element, the pseudo-element and the sequence of rule blocks it matches,
// which determine its computed values.
type pseudoStyleKey struct {
	parent *computed.Style
	pseudo string
	rules  uint64
}

// cascadeMode tells cascade which declarations to cascade.
type cascadeMode uint8

const (
	// cascadeElement cascades the declarations of the element.
	cascadeElement cascadeMode = iota
	// cascadePseudos cascades the declarations of the pseudo-elements and
	// computes their styles: the style of the element must be computed.
	cascadePseudos
)

// cascader cascades the rule blocks that the elements of a document match,
// in tree order.
//
// The cascaded declarations of an element or pseudo-element only depend on
// the sequence of rule blocks it matches, and the user agent stylesheet
// gives the same pseudo-elements, such as ::marker, to every element. Equal
// sequences share their cascaded declarations, which are not modified once
// cascaded, so that a document does not hold one copy per element.
type cascader struct {
	sf *StyleFor
	// blockIDs and styleIDs number the rule blocks and the styles, to make
	// the keys of shared and cascaded.
	blockIDs map[*ruleBlock]uint64
	styleIDs map[*computed.Style]uint64
	// shared maps the parent style and the matched rule blocks of the
	// elements without attributes to their style.
	shared map[string]*computed.Style
	// cascaded maps a sequence of matched rule blocks to its declarations.
	cascaded map[string]cascadedRules
	// pseudos holds the styles of the pseudo-elements without anchor, which
	// the pseudo-elements with the same key share. Layout must copy one of
	// these styles before changing it for a single box.
	pseudos map[pseudoStyleKey]*computed.Style

	// layerIndex gives, for each sheet entry, the position of its layers in
	// the layer order: searching the order for every match made cascading
	// quadratic in the number of layers.
	layerIndex []map[string]int

	// matches, steps and key are scratch storage, reused from one element
	// to the next.
	matches []selector.Match
	steps   []step
	key     []byte
	// selectors keeps what matching learnt about the siblings of the
	// elements, for the next elements of the document.
	selectors selector.Cache
	// idle counts the elements in a row that did not need the scratch
	// storage that grew beyond maxScratch.
	idle int
}

// maxScratch is the capacity of the scratch storage of a cascader kept
// from one element to the next once scratchIdle elements in a row needed
// no more: an element matching many rules must not make the following
// ones hold its storage, nor elements that all match many rules allocate
// it again for each one.
const (
	maxScratch  = 1 << 12
	scratchIdle = 64
)

// match finds the rule blocks that an element and its pseudo-elements
// match, in cascade order.
func (c *cascader) match(el *html.Element) {
	c.steps = c.steps[:0]
	for i := range c.sf.sheets {
		entry := &c.sf.sheets[i]
		// The matches are consumed before the next sheet reuses them.
		c.matches = entry.Sheet.Matcher.MatchIntoCache(el, c.matches, &c.selectors)
		for _, m := range c.matches {
			block := m.Payload.(*ruleBlock)
			layer := math.Inf(1)
			if block.layered {
				layer = float64(c.layerOf(i, block.layer))
			}
			c.steps = append(c.steps, step{m.PseudoElement, i, block, m.Specificity, layer})
		}
	}
}

// trim drops the scratch storage that grew beyond maxScratch once
// scratchIdle elements in a row used no more than maxScratch of it. It is
// called before each element, while the storage still holds what the
// previous element used.
func (c *cascader) trim() {
	if cap(c.matches) <= maxScratch && cap(c.steps) <= maxScratch && cap(c.key) <= maxScratch {
		c.idle = 0
		return
	}
	if len(c.matches) > maxScratch || len(c.steps) > maxScratch || len(c.key) > maxScratch {
		c.idle = 0
		return
	}
	if c.idle++; c.idle < scratchIdle {
		return
	}
	c.idle = 0
	if cap(c.matches) > maxScratch {
		c.matches = nil
	}
	if cap(c.steps) > maxScratch {
		c.steps = nil
	}
	if cap(c.key) > maxScratch {
		c.key = nil
	}
}

// layerOf returns the position of a layer in the layer order of the
// stylesheet of entry i, or -1.
func (c *cascader) layerOf(i int, layer string) int {
	if c.layerIndex == nil {
		c.layerIndex = make([]map[string]int, len(c.sf.sheets))
	}
	if c.layerIndex[i] == nil {
		layers := c.sf.sheets[i].Sheet.Layers()
		c.layerIndex[i] = make(map[string]int, len(layers))
		for position := len(layers) - 1; position >= 0; position-- {
			c.layerIndex[i][layers[position]] = position
		}
	}
	if position, ok := c.layerIndex[i][layer]; ok {
		return position
	}
	return -1
}

// appendStep appends what identifies a matched rule block to the key. The
// layer of a block only depends on its stylesheet.
func (c *cascader) appendStep(s step) {
	id, ok := c.blockIDs[s.block]
	if !ok {
		id = uint64(len(c.blockIDs))
		c.blockIDs[s.block] = id
	}
	c.key = binary.AppendUvarint(c.key, uint64(s.entry))
	c.key = binary.AppendUvarint(c.key, id)
	for _, n := range s.specificity {
		c.key = binary.AppendVarint(c.key, int64(n))
	}
}

// styleKey returns the key of the style of an element without attributes:
// its parent style and the rule blocks that it and its pseudo-elements
// match.
func (c *cascader) styleKey(parent *html.Element) []byte {
	c.key = c.key[:0]
	if parent != nil {
		style := c.sf.styles[styleKey{parent, ""}]
		id, ok := c.styleIDs[style]
		if !ok {
			id = uint64(len(c.styleIDs)) + 1
			c.styleIDs[style] = id
		}
		c.key = binary.AppendUvarint(c.key, id)
	}
	for _, s := range c.steps {
		c.appendStep(s)
	}
	return c.key
}

// cascade applies the matched rule blocks to the declarations of the
// element or, depending on mode, to those of its pseudo-elements, which are
// handled in the order they are first matched. The declarations of the
// attributes of the element, if any, already are in its own cascaded
// declarations.
func (c *cascader) cascade(el *html.Element, withAttributes bool, mode cascadeMode) {
	sf := c.sf
	for i, first := range c.steps {
		if (first.pseudo == "") != (mode == cascadeElement) {
			continue
		}
		if slices.ContainsFunc(c.steps[:i], func(s step) bool { return s.pseudo == first.pseudo }) {
			continue
		}
		k := styleKey{el, first.pseudo}
		if first.pseudo == "" && withAttributes {
			style := sf.cascaded[k]
			for _, s := range c.steps[i:] {
				if s.pseudo == "" {
					c.apply(style, s)
				}
			}
			continue
		}
		c.key = c.key[:0]
		for _, s := range c.steps[i:] {
			if s.pseudo == first.pseudo {
				c.appendStep(s)
			}
		}
		rules, ok := c.cascaded[string(c.key)]
		if !ok {
			rules = cascadedRules{computed.Cascaded{}, uint64(len(c.cascaded))}
			for _, s := range c.steps[i:] {
				if s.pseudo == first.pseudo {
					c.apply(rules.declarations, s)
				}
			}
			c.cascaded[string(c.key)] = rules
		}
		style := rules.declarations
		if k.pseudo == "" {
			sf.cascaded[k] = style
			continue
		}
		if _, anchor := style["anchor"]; anchor {
			sf.cascaded[k] = style
			sf.pseudoOrder = append(sf.pseudoOrder, k)
			continue
		}
		parent := sf.styles[styleKey{el, ""}]
		pk := pseudoStyleKey{parent, k.pseudo, rules.id}
		shared := c.pseudos[pk]
		if shared == nil {
			root := sf.styles[styleKey{sf.doc.Root, ""}]
			shared = computed.NewStyle(sf.ctx, parent, root, style, k.pseudo, sf.doc.BaseURL)
			c.pseudos[pk] = shared
		}
		sf.styles[k] = shared
	}
}

func (c *cascader) apply(style computed.Cascaded, s step) {
	entry := &c.sf.sheets[s.entry]
	specificity := s.specificity
	if entry.Specificity != nil {
		specificity = *entry.Specificity
	}
	for _, d := range s.block.declarations {
		apply(style, d, computed.Weight{Precedence: precedence(entry.Origin, d.Important), Layer: s.layer, Specificity: specificity})
	}
}

func (sf *StyleFor) cascadedFor(k styleKey) computed.Cascaded {
	style, ok := sf.cascaded[k]
	if !ok {
		style = computed.Cascaded{}
		sf.cascaded[k] = style
		if k.pseudo != "" {
			sf.pseudoOrder = append(sf.pseudoOrder, k)
		}
	}
	return style
}

// setComputedStyles makes the style of an element or pseudo-element from
// its cascaded values, parent being the element it inherits from.
func (sf *StyleFor) setComputedStyles(el, parent *html.Element, pseudo string, collector *targets.Collector) {
	var parentStyle, root *computed.Style
	if el != sf.doc.Root || pseudo != "" {
		parentStyle = sf.styles[styleKey{parent, ""}]
		root = sf.styles[styleKey{sf.doc.Root, ""}]
	}
	k := styleKey{el, pseudo}
	cascaded := sf.cascaded[k]
	style := computed.NewStyle(sf.ctx, parentStyle, root, cascaded, pseudo, sf.doc.BaseURL)
	sf.styles[k] = style
	// The anchor property is not inherited: without a declaration, it has
	// its initial value, none. Not computing it keeps the many styles that
	// are never used, such as most ::marker styles, empty.
	if _, declared := cascaded["anchor"]; declared && collector != nil {
		if anchor := style.Anchor(); anchor != "" {
			collector.CollectAnchor(string(anchor))
		}
	}
}

// Context returns the context shared by the computed styles, whose page
// sizes the layout sets once the first page is made.
func (sf *StyleFor) Context() *computed.Context { return sf.ctx }

// Sheets returns the stylesheets of the document with their origins.
func (sf *StyleFor) Sheets() []SheetEntry { return sf.sheets }

// Get returns the computed style of an element, or of one of its
// pseudo-elements, or nil for a pseudo-element without declarations. The
// padding of tables with collapsing borders and the margins of internal
// table boxes are set to zero, as they do not apply (CSS 2.1 §17.6.2,
// §17.5).
func (sf *StyleFor) Get(el *html.Element, pseudo string) *computed.Style {
	style := sf.styles[styleKey{el, pseudo}]
	if style == nil {
		return nil
	}
	display := style.Display()
	if containsKeyword(display, "table") && style.BorderCollapse() == "collapse" {
		for _, id := range []props.PropID{props.PropPaddingTop, props.PropPaddingBottom, props.PropPaddingLeft, props.PropPaddingRight} {
			style.Set(id, props.Px(0))
		}
	}
	if len(display) == 1 && strings.HasPrefix(string(display[0]), "table-") && display[0] != "table-caption" {
		for _, id := range []props.PropID{props.PropMarginTop, props.PropMarginBottom, props.PropMarginLeft, props.PropMarginRight} {
			style.Set(id, props.Px(0))
		}
	}
	return style
}

func containsKeyword(display props.Display, k props.Keyword) bool {
	for _, d := range display {
		if d == k {
			return true
		}
	}
	return false
}

// pageMatch is a selector of an @page rule that matches a page type: the
// indexes of its stylesheet, of the rule in it and of the selector.
type pageMatch struct{ sheet, rule, selector int }

// pageMatches returns the selectors of the @page rules that match a page
// type, and a key that two page types matching the same ones share.
func (sf *StyleFor) pageMatches(page PageType) (matches []pageMatch, key string) {
	var b strings.Builder
	for i, entry := range sf.sheets {
		for j, rule := range entry.Sheet.PageRules() {
			for k, sel := range rule.Selectors {
				if sel.Matches(page) {
					matches = append(matches, pageMatch{i, j, k})
					fmt.Fprintf(&b, "%d.%d.%d;", i, j, k)
				}
			}
		}
	}
	return matches, b.String()
}

// SetPageTypeComputedStyles computes the styles of a page type and of its
// margin boxes from the declarations of the @page rules that match it.
// Pages inherit from the root element, and margin boxes from their page.
// The page types that the same selectors match share their styles: each
// page has its own type, and a few thousand pages would otherwise keep
// gigabytes of identical styles.
func (sf *StyleFor) SetPageTypeComputedStyles(page PageType) {
	pk := page.key()
	matches, key := sf.pageMatches(page)
	styles, ok := sf.pageTypeStyles[key]
	if !ok {
		cascaded := map[string]computed.Cascaded{"": {}}
		var order []string
		for _, m := range matches {
			entry := sf.sheets[m.sheet]
			rule := entry.Sheet.PageRules()[m.rule]
			specificity := rule.Selectors[m.selector].Specificity
			if entry.Specificity != nil {
				specificity = *entry.Specificity
			}
			style, ok := cascaded[rule.MarginBox]
			if !ok {
				style = computed.Cascaded{}
				cascaded[rule.MarginBox] = style
				order = append(order, rule.MarginBox)
			}
			for _, d := range rule.Declarations {
				apply(style, d, computed.Weight{Precedence: precedence(entry.Origin, d.Important), Layer: math.Inf(1), Specificity: specificity})
			}
		}
		root := sf.styles[styleKey{sf.doc.Root, ""}]
		pageStyle := computed.NewStyle(sf.ctx, root, root, cascaded[""], "", sf.doc.BaseURL)
		pageStyle.MarkPageContext()
		styles = map[string]*computed.Style{"": pageStyle}
		for _, pseudo := range order {
			if pseudo != "" {
				styles[pseudo] = computed.NewStyle(sf.ctx, pageStyle, root, cascaded[pseudo], pseudo, sf.doc.BaseURL)
			}
		}
		sf.pageTypeStyles[key] = styles
	}
	for pseudo, style := range styles {
		sf.pageStyles[pageKey{pk, pseudo}] = style
	}
}

// Page returns the style of a page type, or of one of its margin boxes such
// as "@top-left", once SetPageTypeComputedStyles has computed them. It is
// nil for a margin box without declarations.
func (sf *StyleFor) Page(page PageType, marginBox string) *computed.Style {
	return sf.pageStyles[pageKey{page.key(), marginBox}]
}

// SetComputedStyles computes the style of an element or pseudo-element
// that inherits from parent, replacing any existing one, from the
// declarations cascaded for it.
func (sf *StyleFor) SetComputedStyles(el, parent *html.Element, pseudo string) {
	sf.setComputedStyles(el, parent, pseudo, nil)
}
