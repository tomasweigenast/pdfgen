package svg

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/encoding/ianaindex"
	"golang.org/x/text/encoding/unicode"
	texttransform "golang.org/x/text/transform"

	"github.com/tomasweigenast/pdfgen/internal/css/selector"
)

// Namespaces of the SVG documents.
const (
	svgNamespace   = "http://www.w3.org/2000/svg"
	xlinkNamespace = "http://www.w3.org/1999/xlink"
	xmlNamespace   = "http://www.w3.org/XML/1998/namespace"
)

// Attribute keys of namespaced attributes, written as "{namespace}name".
const (
	xlinkHref = "{" + xlinkNamespace + "}href"
	xmlSpace  = "{" + xmlNamespace + "}space"
	xmlBase   = "{" + xmlNamespace + "}base"
)

// notInheritedAttributes are the attributes that children do not receive
// from their parent.
var notInheritedAttributes = map[string]bool{
	"clip": true, "clip-path": true, "display": true, "filter": true, "height": true,
	"id": true, "mask": true, "mask-type": true, "opacity": true, "overflow": true,
	"rotate": true, "stop-color": true, "stop-opacity": true, "style": true,
	"transform": true, "transform-origin": true, "viewBox": true,
	"width": true, "x": true, "y": true, "dx": true, "dy": true,
	xlinkHref: true, "href": true,
}

// colorAttributes are the attributes whose currentColor value is replaced
// by the color attribute.
var colorAttributes = []string{"fill", "flood-color", "lighting-color", "stop-color", "stroke"}

// attr is an XML attribute, keyed by "{namespace}name" or by name alone when
// it has no namespace.
type attr struct {
	key, value string
}

// element is a node of the parsed XML tree. Tag, Text and Tail can be
// changed while drawing, and the change is seen by every Node made from the
// element.
type element struct {
	// Space is the namespace URL of the element, and Local its name.
	Space, Local string
	// Text is the text before the first child, Tail the text after the end
	// tag and before the next sibling.
	Text, Tail string
	attrs      []attr

	parent   *element
	children []*element
	index    int
	// order is the position of the element in document order, and last
	// the position of its last descendant, or order without descendants.
	order, last int
	// ids, shared by the elements of a parsed document, finds the
	// elements that contain an id.
	ids *idIndex
}

// idIndex gives, for each id, the positions in document order of the
// elements that have it. The descendants of an element are the elements
// whose position is between its own position and the position of its last
// descendant, so that finding whether one of them has an id takes a binary
// search, and the index the size of the document, however deep the
// elements and however many the ids looked up.
type idIndex struct {
	orders map[string][]int
}

// contains reports whether a descendant of e, e excluded, has the id.
func (x *idIndex) contains(e *element, id string) bool {
	orders := x.orders[id]
	i, _ := slices.BinarySearch(orders, e.order+1)
	return i < len(orders) && orders[i] <= e.last
}

// clone returns a copy of the element and its descendants, with the same
// positions and the same id index, that drawing can change without
// affecting e. The attributes are shared: they are never written.
func (e *element) clone(parent *element) *element {
	c := *e
	c.parent = parent
	c.children = make([]*element, len(e.children))
	for i, child := range e.children {
		c.children[i] = child.clone(&c)
	}
	return &c
}

// Tag returns the tag in "{namespace}name" form, or name alone without a
// namespace.
func (e *element) Tag() string {
	if e.Space == "" {
		return e.Local
	}
	return "{" + e.Space + "}" + e.Local
}

// SetTag changes the tag of the element, given in "{namespace}name" form or
// as a name alone.
func (e *element) SetTag(tag string) {
	if strings.HasPrefix(tag, "{") {
		if i := strings.IndexByte(tag, '}'); i > 0 {
			e.Space, e.Local = tag[1:i], tag[i+1:]
			return
		}
	}
	e.Space, e.Local = "", tag
}

func (e *element) get(key string) (string, bool) {
	for _, a := range e.attrs {
		if a.key == key {
			return a.value, true
		}
	}
	return "", false
}

// The element is a selector.Element.

func (e *element) LocalName() string { return e.Local }
func (e *element) Namespace() string { return e.Space }
func (e *element) Attr(namespace, name string) (string, bool) {
	if namespace != "" {
		name = "{" + namespace + "}" + name
	}
	return e.get(name)
}
func (e *element) ID() string { v, _ := e.get("id"); return v }
func (e *element) Classes() []string {
	v, _ := e.get("class")
	return selector.SplitWhitespace(v)
}
func (e *element) Lang() string {
	return selector.InheritedLang(e, func() string { return "" })
}
func (e *element) Parent() selector.Element {
	if e.parent == nil {
		return nil
	}
	return e.parent
}
func (e *element) sibling(delta int) selector.Element {
	if e.parent == nil {
		return nil
	}
	i := e.index + delta
	if i < 0 || i >= len(e.parent.children) {
		return nil
	}
	return e.parent.children[i]
}
func (e *element) PreviousSibling() selector.Element { return e.sibling(-1) }
func (e *element) NextSibling() selector.Element     { return e.sibling(1) }
func (e *element) FirstChild() selector.Element {
	if len(e.children) == 0 {
		return nil
	}
	return e.children[0]
}
func (e *element) Index() int { return e.index }
func (e *element) IsEmpty() bool {
	if len(e.children) > 0 || e.Text != "" {
		return false
	}
	return true
}
func (e *element) InHTMLDocument() bool { return false }

// iter yields the element and its descendants in document order.
func (e *element) iter(yield func(*element) bool) bool {
	if !yield(e) {
		return false
	}
	for _, c := range e.children {
		if !c.iter(yield) {
			return false
		}
	}
	return true
}

// findID reports whether a descendant of e, e excluded, has the given id.
func (e *element) findID(id string) bool {
	if e.ids != nil {
		return e.ids.contains(e, id)
	}
	for _, c := range e.children {
		found := false
		c.iter(func(d *element) bool {
			if v, ok := d.get("id"); ok && v == id {
				found = true
				return false
			}
			return true
		})
		if found {
			return true
		}
	}
	return false
}

// ErrNoRoot is returned for documents without a root element.
var ErrNoRoot = errors.New("no element found")

// internalEntity matches the declaration of an internal general entity in
// a document type declaration.
var internalEntity = regexp.MustCompile(`<!ENTITY\s+([^\s%"'>]+)\s+(?:"([^"]*)"|'([^']*)')\s*>`)

// decodeByteOrderMark returns the document as UTF-8: a UTF-8 mark is removed,
// and UTF-16 text, which a mark identifies, is converted. The boolean reports
// the conversion, after which the declared encoding is already applied.
func decodeByteOrderMark(data []byte) (r io.Reader, transcoded bool) {
	switch {
	case bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}):
		return bytes.NewReader(data[3:]), false
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		dec := unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewDecoder()
		return texttransform.NewReader(bytes.NewReader(data), dec), true
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		dec := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder()
		return texttransform.NewReader(bytes.NewReader(data), dec), true
	}
	return bytes.NewReader(data), false
}

// charsetReader converts a document declared in a single-byte encoding to
// UTF-8. A declaration of UTF-16 or UTF-32 is only accepted for text that was
// converted from it, as the bytes would not be that encoding otherwise.
func charsetReader(label string, r io.Reader, transcoded bool) (io.Reader, error) {
	enc, err := ianaindex.IANA.Encoding(label)
	if err != nil || enc == nil {
		return nil, fmt.Errorf("unsupported encoding %q", label)
	}
	if name, _ := ianaindex.IANA.Name(enc); strings.HasPrefix(name, "UTF-16") || strings.HasPrefix(name, "UTF-32") {
		if transcoded {
			return r, nil
		}
		return nil, fmt.Errorf("encoding %q does not match the document", label)
	}
	return texttransform.NewReader(r, enc.NewDecoder()), nil
}

// entityReference matches a reference to a general entity.
var entityReference = regexp.MustCompile(`&([^\s;&<>]+);`)

// Documents whose entities expand to more than amplificationThreshold bytes
// in all are refused when they are more than maxAmplification times larger
// than the text read up to that point.
const (
	amplificationThreshold = 8 << 20
	maxAmplification       = 100
)

// amplified reports whether the references to the internal entities of a
// document expand it beyond the allowed size. References are counted
// wherever they are, which can only overestimate the expansion.
func amplified(input []byte, entities map[string]string) bool {
	if len(entities) == 0 {
		return false
	}
	expanded := 0
	for _, m := range entityReference.FindAllSubmatchIndex(input, -1) {
		value, ok := entities[string(input[m[2]:m[3]])]
		if !ok {
			continue
		}
		expanded += len(value)
		direct := m[1]
		if total := direct + expanded; total > amplificationThreshold && total > maxAmplification*direct {
			return true
		}
	}
	return false
}

// duplicateAttribute returns the local name of an attribute given twice,
// attributes being identified by their namespace and local name.
func duplicateAttribute(attrs []xml.Attr) (string, bool) {
	if len(attrs) <= 16 {
		for i, a := range attrs {
			for _, b := range attrs[:i] {
				if a.Name == b.Name {
					return a.Name.Local, true
				}
			}
		}
		return "", false
	}
	seen := make(map[xml.Name]bool, len(attrs))
	for _, a := range attrs {
		if seen[a.Name] {
			return a.Name.Local, true
		}
		seen[a.Name] = true
	}
	return "", false
}

// parseXML parses an XML document. Internal entities declared in the
// document type declaration are expanded as text. External entities are
// never loaded: a reference to one is an error.
func parseXML(data []byte) (*element, error) {
	reader, transcoded := decodeByteOrderMark(data)
	input, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	d := xml.NewDecoder(bytes.NewReader(input))
	d.Strict = true
	d.CharsetReader = func(label string, r io.Reader) (io.Reader, error) {
		return charsetReader(label, r, transcoded)
	}
	d.Entity = map[string]string{}
	var root, current *element
	ids := &idIndex{orders: map[string][]int{}}
	count := 0
	doctype := false
	// Comments and CDATA sections split the text into many tokens: the
	// pieces of a text are joined once it ends, as appending each one to
	// the text would copy it again and again.
	var text strings.Builder
	var textOwner *string
	flush := func() {
		if textOwner != nil {
			*textOwner += text.String()
		}
		text.Reset()
		textOwner = nil
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.Directive:
			// The only markup declaration allowed outside of the document
			// type declaration is that declaration, once and before the
			// root element. XML 1.0 §2.8.
			if !bytes.HasPrefix(t, []byte("DOCTYPE")) || doctype || root != nil {
				return nil, errors.New("misplaced markup declaration")
			}
			doctype = true
			for _, m := range internalEntity.FindAllSubmatch(t, -1) {
				if _, ok := d.Entity[string(m[1])]; !ok {
					d.Entity[string(m[1])] = string(m[2]) + string(m[3])
				}
			}
			if amplified(input, d.Entity) {
				return nil, errors.New("limit on input amplification factor (from DTD and entities) breached")
			}
		case xml.StartElement:
			flush()
			if root != nil && current == nil {
				return nil, errors.New("junk after document element")
			}
			e := &element{Space: t.Name.Space, Local: t.Name.Local, parent: current, order: count, last: count}
			count++
			if name, ok := duplicateAttribute(t.Attr); ok {
				return nil, fmt.Errorf("duplicate attribute %s", name)
			}
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
					continue
				}
				key := a.Name.Local
				if a.Name.Space != "" {
					key = "{" + a.Name.Space + "}" + key
				}
				e.attrs = append(e.attrs, attr{key, a.Value})
				if key == "id" {
					ids.orders[a.Value] = append(ids.orders[a.Value], e.order)
				}
			}
			e.ids = ids
			if current == nil {
				root = e
			} else {
				e.index = len(current.children)
				current.children = append(current.children, e)
			}
			current = e
		case xml.EndElement:
			flush()
			current.last = count - 1
			current = current.parent
		case xml.CharData:
			switch {
			case current == nil:
				if len(bytes.TrimSpace(t)) > 0 {
					return nil, errors.New("text outside of the document element")
				}
			default:
				owner := &current.Text
				if len(current.children) > 0 {
					owner = &current.children[len(current.children)-1].Tail
				}
				if owner != textOwner {
					flush()
					textOwner = owner
				}
				text.Write(t)
			}
		}
	}
	if root == nil {
		return nil, ErrNoRoot
	}
	return root, nil
}

// Node is an element of an SVG document, with its attributes resolved by
// the cascade: inherited attributes, presentation attributes, style
// sheets and the style attribute.
type Node struct {
	el    *element
	style *styleRules

	// Attrib holds the resolved attributes, keyed like the XML attributes.
	Attrib map[string]string

	children    []*Node
	hasChildren bool
	// childElements, when set, replaces the child elements of el as the
	// source of the children, as text nodes do once their text is fixed.
	childElements    []*element
	hasChildElements bool
	// childrenOverride, when set, replaces the children of the node.
	childrenOverride func() []*Node

	// Vertices are the points and angles of the drawn shape, used to place
	// markers: point, angles, point, angles, …, point.
	Vertices [][2]float64
	// BoundingBox caches the bounding box of the node without stroke.
	BoundingBox *BoundingBox
	// TextBoundingBox is the extent of the drawn text of text nodes.
	TextBoundingBox BoundingBox
}

func newNode(el *element, style *styleRules) *Node {
	n := &Node{el: el, style: style, Attrib: make(map[string]string, len(el.attrs))}
	for _, a := range el.attrs {
		n.Attrib[a.key] = a.value
	}
	return n
}

// Copy returns a new node made from the same element, as it was before the
// cascade.
func (n *Node) Copy() *Node {
	c := newNode(n.el, n.style)
	c.childElements, c.hasChildElements = n.childElements, n.hasChildElements
	return c
}

// elementChildren returns the elements the children of the node are made
// from.
func (n *Node) elementChildren() []*element {
	if n.hasChildElements {
		return n.childElements
	}
	return n.el.children
}

// Get returns an attribute, or def when it is not set.
func (n *Node) Get(key, def string) string {
	if v, ok := n.Attrib[key]; ok {
		return v
	}
	return def
}

// Has reports whether an attribute is set.
func (n *Node) Has(key string) bool {
	_, ok := n.Attrib[key]
	return ok
}

// Tag returns the tag name without namespace.
func (n *Node) Tag() string { return n.el.Local }

// SetTag changes the tag of the node's element; see element.SetTag.
func (n *Node) SetTag(tag string) { n.el.SetTag(tag) }

// FullTag returns the tag in "{namespace}name" form.
func (n *Node) FullTag() string { return n.el.Tag() }

// Text returns the text before the first child element.
func (n *Node) Text() string { return n.el.Text }

// SetText changes the text before the first child element.
func (n *Node) SetText(s string) { n.el.Text = s }

// Tail returns the text after the node and before its next sibling.
func (n *Node) Tail() string { return n.el.Tail }

// Display reports whether the node is displayed.
func (n *Node) Display() bool { return n.Get("display", "") != "none" }

// Visible reports whether the node is displayed and visible.
func (n *Node) Visible() bool { return n.Display() && n.Get("visibility", "") != "hidden" }

// Children returns the child nodes, cascaded on first call. They are only
// kept once all of them are cascaded: a cascade that fails is tried again
// on the next call.
func (n *Node) Children() []*Node {
	if n.childrenOverride != nil {
		return n.childrenOverride()
	}
	if !n.hasChildren {
		var children []*Node
		for _, el := range n.elementChildren() {
			child := newNode(el, n.style)
			n.cascade(child)
			children = append(children, child)
		}
		n.children, n.hasChildren = children, true
	}
	return n.children
}

// SetChildren replaces the children of the node.
func (n *Node) SetChildren(children []*Node) {
	n.childrenOverride = nil
	n.children = children
	n.hasChildren = true
}

// OverrideChildren makes the node report the children given by f.
func (n *Node) OverrideChildren(f func() []*Node) { n.childrenOverride = f }

// textCascade fixes the text of text, textPath and a nodes during the
// cascade. It is set by the text support.
var textCascade func(child *Node)

// cascade applies the cascade and related operations to child.
func (n *Node) cascade(child *Node) {
	for key, value := range n.Attrib {
		if !notInheritedAttributes[key] {
			if _, ok := child.Attrib[key]; !ok {
				child.Attrib[key] = value
			}
		}
	}

	var normalAttr, importantAttr []declaration
	if styleAttr := child.Get("style", ""); styleAttr != "" {
		normalAttr, importantAttr = parseDeclarations(styleAttr)
	}
	var normal, important [][]declaration
	if n.style != nil {
		normal = n.style.normal.match(child.el)
		important = n.style.important.match(child.el)
	}
	for _, list := range [][][]declaration{normal, {normalAttr}, important, {importantAttr}} {
		for _, declarations := range list {
			for _, d := range declarations {
				child.Attrib[d.name] = strings.TrimSpace(d.value)
			}
		}
	}

	if font, ok := child.Attrib["font"]; ok {
		delete(child.Attrib, "font")
		if parts := splitMax(strings.TrimSpace(font), 2); len(parts) == 2 {
			child.Attrib["font-size"] = parts[0]
			child.Attrib["font-family"] = parts[1]
		}
	}

	for _, key := range colorAttributes {
		if child.Get(key, "") == "currentColor" {
			child.Attrib[key] = child.Get("color", "black")
		}
	}

	for key, value := range child.Attrib {
		if value == "inherit" {
			if v, ok := n.Attrib[key]; ok {
				child.Attrib[key] = v
			} else {
				delete(child.Attrib, key)
			}
		}
	}

	if textCascade != nil {
		switch child.Tag() {
		case "text", "textPath", "a":
			textCascade(child)
		}
	}
}

var pyWhitespace = regexp.MustCompile(`[\s\x1c-\x1f\x85]+`)

// splitMax splits s at runs of white space into at most n fields, the last
// one keeping the rest of s.
func splitMax(s string, n int) []string {
	s = strings.TrimLeftFunc(s, isSpace)
	var out []string
	for s != "" && len(out) < n-1 {
		loc := pyWhitespace.FindStringIndex(s)
		if loc == nil {
			break
		}
		out = append(out, s[:loc[0]])
		s = strings.TrimLeftFunc(s[loc[1]:], isSpace)
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}

func isSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x1f, 0x85, 0xa0:
		return true
	}
	return r > 0x7f && strings.ContainsRune("                　", r)
}

// Viewbox returns the viewBox attribute as numbers, or nil when it is
// missing or empty.
func (n *Node) Viewbox() []float64 {
	v := n.Get("viewBox", "")
	if v == "" {
		return nil
	}
	var out []float64
	for _, s := range strings.Fields(normalize(v)) {
		out = append(out, mustFloat(s))
	}
	return out
}

// Href returns the href attribute, with or without the XLink namespace,
// resolved against baseURL.
func (n *Node) Href(baseURL string) string {
	for _, key := range []string{xlinkHref, "href"} {
		if url := resolveURL(n.Get(key, ""), baseURL); url != "" {
			return url
		}
	}
	return ""
}

// DeleteHref removes the href attributes.
func (n *Node) DeleteHref() {
	delete(n.Attrib, xlinkHref)
	delete(n.Attrib, "href")
}

// Child returns the descendant node with the given id.
func (n *Node) Child(id string) *Node {
	if !n.el.findID(id) {
		return nil
	}
	for _, child := range n.Children() {
		if child.Get("id", "") == id {
			return child
		}
		if grandchild := child.Child(id); grandchild != nil {
			return grandchild
		}
	}
	return nil
}

// HasElementChildren reports whether the node's element has child elements.
func (n *Node) HasElementChildren() bool { return len(n.el.children) > 0 }

func (n *Node) String() string { return fmt.Sprintf("<%s>", n.Tag()) }
