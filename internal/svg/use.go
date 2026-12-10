package svg

import "strings"

func init() {
	tags["use"] = drawUse
}

// maxDrawDepth is the nesting depth of drawn nodes at which the drawing of
// the document stops. Elements that directly or indirectly reference
// themselves, such as use elements, clip paths, masks and markers, would
// otherwise be expanded until the stack is exhausted. Documents nested a
// little less than a thousand levels deep still draw.
const maxDrawDepth = 975

// maxExpandedNodes is the number of nodes, drawn or measured, beyond the
// number of elements of a document at which its drawing stops. Use elements
// referencing groups of use elements expand exponentially, and markers are
// drawn again at each vertex: a document of a few lines would otherwise
// exhaust the memory of the process.
const maxExpandedNodes = 1 << 17

// urlParts are the components of a URL that identify a document, and its
// fragment.
type urlParts struct {
	scheme, netloc, path, fragment string
}

// splitURL splits a URL into its scheme, network location, path and
// fragment, without validating or decoding them. The query is dropped.
func splitURL(url string) urlParts {
	var p urlParts
	url, p.fragment, _ = strings.Cut(url, "#")
	url, _, _ = strings.Cut(url, "?")
	if i := strings.IndexByte(url, ':'); i > 0 && isSchemeStart(url[0]) &&
		strings.IndexFunc(url[:i], func(r rune) bool { return !isSchemeChar(r) }) < 0 {
		p.scheme, url = strings.ToLower(url[:i]), url[i+1:]
	}
	if rest, ok := strings.CutPrefix(url, "//"); ok {
		end := strings.IndexByte(rest, '/')
		if end < 0 {
			end = len(rest)
		}
		p.netloc, url = rest[:end], rest[end:]
	}
	p.path = url
	return p
}

func isSchemeStart(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' }

func isSchemeChar(r rune) bool {
	return r < 0x80 && (isSchemeStart(byte(r)) || isDigit(byte(r)) || r == '+' || r == '-' || r == '.')
}

// useTree returns a fresh copy of the element referenced by a use element,
// or nil when it is missing or in another document.
func useTree(s *SVG, node *Node) *Node {
	parsed := splitURL(node.Href(s.url))
	svgURL := splitURL(s.url)
	if svgURL.scheme == "data" {
		svgURL = urlParts{}
	}
	document := urlParts{parsed.scheme, parsed.netloc, parsed.path, ""}
	sameOrigin := document == urlParts{} ||
		document == urlParts{svgURL.scheme, svgURL.netloc, svgURL.path, ""}
	if parsed.fragment == "" || !sameOrigin {
		return nil
	}
	if cached, ok := s.useCache[parsed.fragment]; ok {
		return cached.Copy()
	}
	child := s.tree.Child(parsed.fragment)
	if child == nil {
		return nil
	}
	// The cached copy is never drawn: the drawn one builds and keeps its
	// children.
	s.useCache[parsed.fragment] = child.Copy()
	return child.Copy()
}

func noChildren() []*Node { return nil }

// drawUse draws a use element: the referenced element becomes its only
// child, moved by x and y. Referenced svg and symbol elements are drawn as
// nested svg elements, sized by the use element or by their content.
func drawUse(s *SVG, node *Node, fontSize float64) {
	tree := useTree(s, node)
	if tree == nil {
		return
	}

	if tag := tree.Tag(); tag == "svg" || tag == "symbol" {
		width, hasWidth := node.Attrib["width"]
		height, hasHeight := node.Attrib["height"]
		if hasWidth && hasHeight {
			tree.Attrib["width"] = width
			tree.Attrib["height"] = height
		} else {
			box := emptyBoundingBox
			if boundingBox != nil {
				drawAsGroup(tree, func() { box = boundingBox(s, tree, fontSize, true) })
			}
			if box.Valid() {
				tree.Attrib["width"] = formatFloat(box[0] + box[2])
				tree.Attrib["height"] = formatFloat(box[1] + box[3])
			}
		}
		// The element is drawn as an svg element by this use element only:
		// symbols are never drawn on their own. SVG 2 §5.5.
		tag := tree.FullTag()
		tree.SetTag("svg")
		s.restores = append(s.restores, func() { tree.SetTag(tag) })
	}

	// Force the cascade to go through the children again.
	tree.children, tree.hasChildren, tree.childrenOverride = nil, false, nil
	node.cascade(tree)
	consumed := false
	node.OverrideChildren(func() []*Node {
		if consumed {
			return nil
		}
		consumed = true
		return []*Node{tree}
	})
	// The copy is drawn once; the use element would otherwise keep it,
	// with everything it expanded to, for as long as the document is kept.
	s.restores = append(s.restores, func() { node.OverrideChildren(noChildren) })
	x, y := s.point(node.Get("x", ""), node.Get("y", ""), fontSize)
	s.stream.Transform(1, 0, 0, 1, x, y)
}
