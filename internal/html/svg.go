package html

import (
	"encoding/xml"
	"fmt"
	"strings"

	nethtml "golang.org/x/net/html"
)

// SVGMarkup serializes an element and its descendants as an XML document
// fragment, so that an inline svg can be handed to an SVG parser. The root
// declares the SVG and XLink namespaces, and an element that changes
// namespace, such as the HTML content of a foreignObject, declares its own.
// Comments are left out.
func (e *Element) SVGMarkup() string {
	var b strings.Builder
	writeXML(&b, e.node, "")
	return b.String()
}

func writeXML(b *strings.Builder, n *nethtml.Node, parentNS string) {
	switch n.Type {
	case nethtml.TextNode:
		escapeXML(b, n.Data, false)
		return
	case nethtml.ElementNode:
		// The tokenizer ends a tag name only at whitespace, "/" or ">", so
		// names such as x"y reach the tree. Written out they would make
		// the whole fragment unparseable; an element with such a name is
		// unknown to SVG anyway, so it is left out with its subtree.
		if !validXMLName(n.Data) {
			return
		}
	default:
		return
	}

	ns := elementNamespace(n.Namespace)
	b.WriteByte('<')
	b.WriteString(n.Data)
	declared := map[string]bool{}
	for _, a := range n.Attr {
		name := a.Key
		switch a.Namespace {
		case "xlink", "xml", "xmlns":
			name = a.Namespace + ":" + a.Key
		}
		if !validXMLName(name) {
			continue
		}
		declared[name] = true
		b.WriteByte(' ')
		b.WriteString(name)
		b.WriteString(`="`)
		escapeXML(b, a.Val, true)
		b.WriteByte('"')
	}
	if ns != parentNS && !declared["xmlns"] {
		b.WriteString(` xmlns="`)
		escapeXML(b, ns, true)
		b.WriteByte('"')
	}
	if parentNS == "" && !declared["xmlns:xlink"] {
		b.WriteString(` xmlns:xlink="` + XLinkNamespace + `"`)
	}

	if n.FirstChild == nil {
		b.WriteString("/>")
		return
	}
	b.WriteByte('>')
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		writeXML(b, c, ns)
	}
	b.WriteString("</" + n.Data + ">")
}

func escapeXML(b *strings.Builder, s string, attr bool) {
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case attr && r == '"':
			b.WriteString("&quot;")
		case attr && (r == '\t' || r == '\n' || r == '\r'):
			fmt.Fprintf(b, "&#%d;", r)
		case r < 0x20 && r != '\t' && r != '\n' && r != '\r', r == 0xFFFE, r == 0xFFFF:
		default:
			b.WriteRune(r)
		}
	}
}

// validXMLName reports whether s can be written as an element or attribute
// name. The HTML parser accepts names that XML does not, and one of them
// would make the whole fragment unparseable. A name is an NCName, or two
// NCNames joined by a colon (Namespaces in XML 1.0 §4, QName).
func validXMLName(s string) bool {
	prefix, local, found := strings.Cut(s, ":")
	if !found {
		return validNCName(s)
	}
	return validNCName(prefix) && validNCName(local)
}

// validNCName reports whether s is a non-empty XML name without colons. The
// character classes are those of encoding/xml, which the SVG parser uses: it
// follows XML 1.0 Appendix B, where combining marks may not start a name and
// some letters of later Unicode versions are not name characters.
func validNCName(s string) bool {
	if s == "" || strings.ContainsAny(s, ":") {
		return false
	}
	// ASCII names, nearly all of them, are checked without a decoder.
	ascii := true
	for i := 0; i < len(s) && ascii; i++ {
		c := s[i]
		switch {
		case c >= 0x80:
			ascii = false
		case c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z':
		case i > 0 && (c == '-' || c == '.' || '0' <= c && c <= '9'):
		default:
			return false
		}
	}
	if ascii {
		return true
	}
	tok, err := xml.NewDecoder(strings.NewReader("<" + s + "/>")).Token()
	start, ok := tok.(xml.StartElement)
	return err == nil && ok && start.Name.Space == "" && start.Name.Local == s
}
