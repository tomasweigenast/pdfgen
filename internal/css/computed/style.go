package computed

import (
	"cmp"
	"log/slog"
	"maps"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/css/validation"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

// Weight orders the declarations of a property in the cascade (CSS Cascade
// 5 §6): origin and importance first, then the cascade layer, then the
// specificity of the selector. Of two declarations with equal weights, the
// later one wins.
type Weight struct {
	// Precedence combines origin and importance, from 1 for user agent
	// declarations to 5 for important user declarations.
	Precedence int
	// Layer is the position of the cascade layer in the layer order, and
	// +Inf for declarations outside any layer.
	Layer       float64
	Specificity [3]int
}

// Compare returns -1, 0 or +1 when w is lighter than, equal to or heavier
// than o.
func (w Weight) Compare(o Weight) int {
	if c := cmp.Compare(w.Precedence, o.Precedence); c != 0 {
		return c
	}
	if c := cmp.Compare(w.Layer, o.Layer); c != 0 {
		return c
	}
	for i := range w.Specificity {
		if c := cmp.Compare(w.Specificity[i], o.Specificity[i]); c != 0 {
			return c
		}
	}
	return 0
}

// Declared is the value of the declaration that won the cascade for a
// property, with its weight.
type Declared struct {
	Value  props.Value
	Weight Weight
}

// Cascaded maps the names of the properties declared for an element or a
// pseudo-element, longhands and custom properties, to their cascaded value.
type Cascaded map[string]Declared

type styleKind uint8

const (
	elementStyle styleKind = iota
	anonymousStyle
	initialStyle
)

// Style holds the computed values of the properties of an element, a
// pseudo-element, a page or an anonymous box. Values are computed the first
// time they are read, from the cascaded values, the parent style and the
// initial values. The typed getters in style_gen.go read from it.
//
// A document has a style for every element and for every pseudo-element
// that a rule matches, and the user agent stylesheet gives pseudo-elements,
// such as ::marker, to every element. Most of these styles only ever compute
// a handful of properties, so the values are stored in chunks that are
// allocated when one of their properties is first computed, and the maps
// when they are first written.
type Style struct {
	kind      styleKind
	chunks    []*valueChunk
	custom    map[string]props.Tokens
	specified map[props.PropID]props.Value

	// shared has a bit for every chunk that another style may hold too, see
	// Copy; such a chunk is cloned before it is written. customShared and
	// specifiedShared say the same of the maps.
	shared                        uint64
	customShared, specifiedShared bool

	parent, root *Style
	cascaded     Cascaded
	pseudoType   string
	baseURL      string
	ctx          *Context
	anonymous    *Style
	// lineBreak caches LineBreakStyle until a value is set.
	lineBreak *linebreak.Style
	// pageContext marks the style of a page, see MarkPageContext.
	pageContext bool
	// flow caches VerticalFlow plus one; zero is not computed.
	flow uint8
}

// chunkSize is the number of properties of a valueChunk.
const chunkSize = 16

// valueChunk holds the values of chunkSize consecutive properties, with
// the properties whose value is computed and those being computed.
type valueChunk struct {
	computed, computing uint16
	values              [chunkSize]props.Value
}

// numChunks is the number of chunks that hold every property.
var numChunks = (props.NumProps() + chunkSize - 1) / chunkSize

// lookup returns the computed value of a property, if it is stored.
func (s *Style) lookup(id props.PropID) (props.Value, bool) {
	if s.chunks == nil {
		return nil, false
	}
	c := s.chunks[id/chunkSize]
	if c == nil || c.computed&(1<<(id%chunkSize)) == 0 {
		return nil, false
	}
	return c.values[id%chunkSize], true
}

// chunk returns the chunk of a property to write to, allocating it when
// needed and cloning it when another style shares it.
func (s *Style) chunk(id props.PropID) *valueChunk {
	if s.chunks == nil {
		s.chunks = make([]*valueChunk, numChunks)
	}
	i := id / chunkSize
	c := s.chunks[i]
	switch {
	case c == nil:
		c = &valueChunk{}
		s.chunks[i] = c
	case s.shared&(1<<i) != 0:
		c = &valueChunk{computed: c.computed, values: c.values}
		s.chunks[i] = c
		s.shared &^= 1 << i
	}
	return c
}

func (s *Style) setCustom(name string, v props.Tokens) {
	if s.custom == nil {
		s.custom = map[string]props.Tokens{}
	} else if s.customShared {
		s.custom = maps.Clone(s.custom)
		s.customShared = false
	}
	s.custom[name] = v
}

// deleteCustom removes a custom property.
func (s *Style) deleteCustom(name string) {
	if _, ok := s.custom[name]; !ok {
		return
	}
	if s.customShared {
		s.custom = maps.Clone(s.custom)
		s.customShared = false
	}
	delete(s.custom, name)
}

// setSpecified records the specified value of a property.
func (s *Style) setSpecified(id props.PropID, v props.Value) {
	if s.specified == nil {
		s.specified = map[props.PropID]props.Value{}
	} else if s.specifiedShared {
		s.specified = maps.Clone(s.specified)
		s.specifiedShared = false
	}
	s.specified[id] = v
}

// NewStyle returns the style of an element or pseudo-element whose
// declarations are cascaded. parent is the style of the parent element, or
// of the element for a pseudo-element, and nil for the root element. root
// is the style of the root element; it is ignored for the root element,
// whose root style holds the initial values.
func NewStyle(ctx *Context, parent, root *Style, cascaded Cascaded, pseudoType, baseURL string) *Style {
	if parent == nil {
		root = ctx.initial
	}
	s := &Style{
		kind:       elementStyle,
		parent:     parent,
		root:       root,
		cascaded:   cascaded,
		pseudoType: pseudoType,
		baseURL:    baseURL,
		ctx:        ctx,
	}
	return s
}

// New returns a style without declarations whose parent style is parent,
// which may be nil. It shares the context of its parent, or has a new one
// using the installed fonts.
func New(parent *Style) *Style {
	if parent == nil {
		return NewStyle(NewContext(nil), nil, nil, nil, "", "")
	}
	return NewStyle(parent.ctx, parent, parent.root, nil, "", parent.baseURL)
}

// Anonymous returns the style of the anonymous boxes whose parent box has
// style s: inherited properties come from s and the others have their
// initial value (CSS 2.1 §9.2.1.1). The style is made once and shared.
func (s *Style) Anonymous() *Style {
	if s.anonymous == nil {
		a := &Style{
			kind:    anonymousStyle,
			parent:  s,
			root:    s.root,
			baseURL: s.baseURL,
			ctx:     s.ctx,
		}
		// Borders and outlines have no style, so their widths compute to
		// zero; the other properties that need computing do not apply.
		for _, id := range []props.PropID{
			props.PropBorderTopWidth, props.PropBorderBottomWidth,
			props.PropBorderLeftWidth, props.PropBorderRightWidth,
			props.PropOutlineWidth,
		} {
			a.store(id, props.Pixels(0))
		}
		s.anonymous = a
	}
	return s.anonymous
}

// Copy returns a style with the same values and sources. Values that the
// copy computes later are its own. Chunks and maps are shared with s until
// either style writes to them, except the chunks being computed.
func (s *Style) Copy() *Style {
	c := &Style{
		kind:       s.kind,
		parent:     s.parent,
		root:       s.root,
		cascaded:   s.cascaded,
		pseudoType: s.pseudoType,
		baseURL:    s.baseURL,
		ctx:        s.ctx,
		custom:     s.custom,
		specified:  s.specified,

		pageContext: s.pageContext,
	}
	if s.custom != nil {
		s.customShared, c.customShared = true, true
	}
	if s.specified != nil {
		s.specifiedShared, c.specifiedShared = true, true
	}
	if s.chunks != nil {
		c.chunks = make([]*valueChunk, numChunks)
		for i, chunk := range s.chunks {
			switch {
			case chunk == nil:
			case chunk.computing != 0:
				// Lazy computation writes to the chunk.
				c.chunks[i] = &valueChunk{computed: chunk.computed, values: chunk.values}
			default:
				c.chunks[i] = chunk
				s.shared |= 1 << i
				c.shared |= 1 << i
			}
		}
	}
	return c
}

// Parent returns the style the inherited values come from, or nil for the
// root element.
func (s *Style) Parent() *Style { return s.parent }

// Root returns the style of the root element, or the initial style for the
// root element itself.
func (s *Style) Root() *Style { return s.root }

// Context returns the context shared by the styles of the document.
func (s *Style) Context() *Context { return s.ctx }

// PseudoType returns the pseudo-element the style is for, such as "before",
// or the margin box of a page style, such as "@top-left", or "".
func (s *Style) PseudoType() string { return s.pseudoType }

// Logger returns the logger of the rendering the style belongs to, nil
// for logging.Logger.
func (s *Style) Logger() *slog.Logger {
	if s == nil || s.ctx == nil {
		return nil
	}
	return s.ctx.Logger
}

// IsRootElement reports whether s is the style of the root element.
func (s *Style) IsRootElement() bool { return s.kind == elementStyle && s.parent == nil }

// IsAnonymous reports whether s is the style of anonymous boxes.
func (s *Style) IsAnonymous() bool { return s.kind == anonymousStyle }

// BaseURL returns the URL that relative URLs of the style resolve against.
func (s *Style) BaseURL() string { return s.baseURL }

// Cascaded returns the cascaded declarations of the style.
func (s *Style) Cascaded() Cascaded { return s.cascaded }

// Set stores the computed value of a property, replacing any other.
func (s *Style) Set(id props.PropID, v props.Value) {
	s.store(id, v)
	s.lineBreak = nil
}

// Specified returns the specified value of position, float, display or an
// overflow axis, set
// once the property has been computed, or nil.
func (s *Style) Specified(id props.PropID) props.Value {
	if v, ok := s.specified[id]; ok {
		return v
	}
	if s.kind != elementStyle {
		if id == props.PropOverflowX || id == props.PropOverflowY {
			return id.Initial()
		}
		return s.Get(id)
	}
	if id == props.PropOverflowX || id == props.PropOverflowY {
		// The computed value of an axis depends on the specified value of
		// the other one, which may not have been computed yet.
		s.Get(id)
		return s.specified[id]
	}
	return nil
}

// ParentValue returns the computed value of a property of the parent
// style, or the initial value when there is no parent.
func (s *Style) ParentValue(id props.PropID) props.Value {
	if s.parent == nil {
		return id.Initial()
	}
	return s.parent.Get(id)
}

func (s *Style) store(id props.PropID, v props.Value) {
	c := s.chunk(id)
	c.values[id%chunkSize] = v
	c.computed |= 1 << (id % chunkSize)
}

func (s *Style) unstore(id props.PropID) {
	if _, ok := s.lookup(id); ok {
		c := s.chunk(id)
		c.values[id%chunkSize] = nil
		c.computed &^= 1 << (id % chunkSize)
	}
}

// value is read by the generated getters.
func (s *Style) value(id props.PropID) props.Value { return s.Get(id) }

// get returns the value of a property as the type its getter declares. It
// returns the zero value of T if the computed value has another type.
func get[T props.Value](s *Style, id props.PropID) T {
	if s.ctx != nil && s.ctx.frame.Vertical() {
		id = s.frameID(id)
	}
	v, _ := s.value(id).(T)
	return v
}

// Get returns the computed value of a property, computing it on first use.
func (s *Style) Get(id props.PropID) props.Value {
	if v, ok := s.lookup(id); ok {
		return v
	}
	switch s.kind {
	case initialStyle:
		v := id.Initial()
		s.store(id, v)
		return v
	case anonymousStyle:
		return s.computeAnonymous(id)
	}
	return s.compute(id)
}

func isKeyword(v props.Value, k props.Keyword) bool {
	kw, ok := v.(props.Keyword)
	return ok && kw == k
}

func (s *Style) computeAnonymous(id props.PropID) props.Value {
	name := id.Name()
	var v props.Value
	switch {
	case id.Inherited() || id == props.PropPage:
		v = s.parent.Get(id)
	case strings.HasPrefix(name, "text-decoration-"):
		v = textDecoration(id, id.Initial(), s.parent.Get(id), false)
	case id.InitialNotComputed():
		v = s.computeValue(id, id.Initial())
	default:
		v = id.Initial()
	}
	s.store(id, v)
	return v
}

// fallback is the value of a property whose computation depends on itself:
// the inherited or initial value.
func (s *Style) fallback(id props.PropID) props.Value {
	if id.Inherited() && s.parent != nil {
		return s.parent.Get(id)
	}
	return id.Initial()
}

// compute finds the specified value of a property from the cascade, the
// parent style or the initial value, and computes it (CSS Cascade 5 §4).
func (s *Style) compute(id props.PropID) props.Value {
	c, bit := s.chunk(id), uint16(1)<<(id%chunkSize)
	if c.computing&bit != 0 {
		return s.fallback(id)
	}
	c.computing |= bit
	defer func() { c.computing &^= bit }()

	// The computed values of float and display depend on the specified
	// values of position and float (CSS 2.1 §9.7).
	switch id {
	case props.PropFloat:
		s.Get(props.PropPosition)
	case props.PropDisplay:
		s.Get(props.PropFloat)
	}

	name := id.Name()
	parent := s.parent
	declared, isCascaded := s.cascaded[name]
	value, weight := declared.Value, declared.Weight
	if !isCascaded {
		if id.Inherited() {
			value = props.Keyword("inherit")
		} else {
			value = props.Keyword("initial")
		}
	}

	wanted := name
	if logical := logicalName(id, string(s.Direction()), s.logicalMode(id)); logical != "" {
		if d, ok := s.cascaded[logical]; ok && d.Weight.Compare(weight) >= 0 {
			wanted, value = logical, d.Value
		}
	}

	value = s.resolveUnset(id, value)

	if pending, ok := value.(*props.Pending); ok {
		tokens, ok := s.substitute(pending.Tokens)
		var solved props.Value
		var err error
		if ok {
			solved, err = validation.Solve(s.Logger(), pending, tokens, wanted, s.baseURL)
		} else {
			err = errVarTooLong
			logging.Warnf(s.Logger(), "Ignored property %s: its value is more than %d tokens once var() is substituted", wanted, maxVarTokens)
		}
		if err != nil {
			if id.Inherited() && parent != nil {
				value = parent.Get(id)
				s.store(id, value)
			} else {
				value = id.Initial()
				if !id.InitialNotComputed() {
					s.store(id, value)
				}
			}
		} else {
			value = s.resolveUnset(id, solved)
		}
	}

	if isKeyword(value, "initial") {
		value = id.Initial()
		if !id.InitialNotComputed() {
			s.store(id, value)
		}
	} else if isKeyword(value, "inherit") {
		value = parent.Get(id)
		if id != props.PropOverflowX && id != props.PropOverflowY {
			s.store(id, value)
		}
	}

	switch {
	case strings.HasPrefix(name, "text-decoration-") && parent != nil:
		// Text decorations are not inherited but propagated (CSS Text
		// Decoration 3 §2).
		value = s.computeValue(id, value)
		value = textDecoration(id, value, parent.Get(id), isCascaded)
		s.store(id, value)
	case id == props.PropPage && isKeyword(value, "auto"):
		// The used value of auto is the value of the nearest ancestor with
		// a non-auto value, or the empty string on the root (CSS Paged
		// Media 3 §8.1).
		if parent == nil {
			value = props.Keyword("")
		} else {
			value = parent.Get(id)
		}
		s.unstore(id)
	case id == props.PropPosition || id == props.PropFloat || id == props.PropDisplay ||
		id == props.PropOverflowX || id == props.PropOverflowY:
		s.setSpecified(id, value)
	}

	if id == props.PropWritingMode && parent != nil {
		value = s.ownWritingMode(value, isCascaded)
		s.store(id, value)
		return value
	}

	if v, ok := s.resolveMath(id, value); ok {
		value = v
	}

	if v, ok := s.lookup(id); ok {
		return v
	}
	value = s.computeValue(id, value)
	s.store(id, value)
	return value
}

// resolveUnset turns the unset keyword into inherit for the inherited
// properties and into initial for the others (CSS Cascade 4 §7.3.3). Without
// a parent, inherit is initial.
func (s *Style) resolveUnset(id props.PropID, value props.Value) props.Value {
	if isKeyword(value, "unset") {
		if id.Inherited() {
			value = props.Keyword("inherit")
		} else {
			value = props.Keyword("initial")
		}
	}
	if isKeyword(value, "inherit") && s.parent == nil {
		value = props.Keyword("initial")
	}
	return value
}

// computeValue applies the computer of the property, if it has one.
func (s *Style) computeValue(id props.PropID, v props.Value) props.Value {
	if fn := props.Table[id].Compute; fn != nil {
		return fn(s, v)
	}
	return v
}

// textDecoration propagates the text decoration of the parent: the color,
// style and thickness are those of the parent unless they are cascaded, and
// the lines are added to those of the parent.
func textDecoration(id props.PropID, value, parentValue props.Value, cascaded bool) props.Value {
	switch id {
	case props.PropTextDecorationColor, props.PropTextDecorationStyle, props.PropTextDecorationThickness:
		if !cascaded {
			return parentValue
		}
	case props.PropTextDecorationLine:
		parentLines, _ := parentValue.(props.Keywords)
		lines, _ := value.(props.Keywords)
		if isNoLine(parentLines) {
			return value
		}
		if isNoLine(lines) {
			return parentValue
		}
		union := append(props.Keywords(nil), lines...)
		for _, l := range parentLines {
			if !containsKeyword(union, l) {
				union = append(union, l)
			}
		}
		return union
	}
	return value
}

func isNoLine(k props.Keywords) bool { return len(k) == 1 && k[0] == "none" }

func containsKeyword(list props.Keywords, k props.Keyword) bool {
	for _, v := range list {
		if v == k {
			return true
		}
	}
	return false
}

// Custom returns the computed value of a custom property: its tokens with
// var() references substituted. The result is empty when the property is
// not set or invalid at computed-value time, or when its value depends on
// itself (CSS Variables 1 §2.3).
func (s *Style) Custom(name string) props.Tokens {
	if v, ok := s.custom[name]; ok {
		return v
	}
	switch s.kind {
	case initialStyle:
		return nil
	case anonymousStyle:
		v := s.parent.Custom(name)
		s.setCustom(name, v)
		return v
	}

	declared, ok := s.cascaded[name]
	value := declared.Value
	if !ok {
		value = props.Keyword("inherit")
	}
	if isKeyword(value, "inherit") && s.parent == nil {
		value = props.Keyword("initial")
	}

	var result props.Tokens
	switch v := value.(type) {
	case *props.Pending:
		// The property is invalid while its own value is resolved, which
		// breaks dependency cycles.
		s.setCustom(name, nil)
		tokens, ok := s.substitute(v.Tokens)
		s.deleteCustom(name)
		if ok && s.ctx != nil {
			ok = s.ctx.keepVarTokens(deepLen(tokens, maxContextVarTokens+1))
		}
		if !ok {
			logging.Warnf(s.Logger(), "Ignored custom property %s: its value is too large once var() is substituted", logging.Repr(name))
		} else if solved, err := validation.Solve(s.Logger(), v, tokens, name, s.baseURL); err == nil {
			result, _ = solved.(props.Tokens)
		}
	case props.Tokens:
		result = v
	case props.Keyword:
		if v == "inherit" {
			result = s.parent.Custom(name)
		} else {
			result = props.Tokens{}
		}
	}
	s.setCustom(name, result)
	return result
}

// substitute replaces the var() references of tokens by the values of the
// custom properties. It is false when the result would be longer than
// maxVarTokens.
func (s *Style) substitute(tokens []syntax.Node) ([]syntax.Node, bool) {
	budget := &varBudget{left: maxVarTokens}
	var out []syntax.Node
	for _, t := range tokens {
		if resolved, ok := s.resolveVar(t, 0, budget); ok {
			out = append(out, resolved...)
		} else {
			out = append(out, t)
		}
		if budget.spent {
			return nil, false
		}
	}
	return out, true
}
