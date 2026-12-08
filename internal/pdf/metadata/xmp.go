package metadata

import (
	"bytes"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// namespaces maps the prefixes that the XMP packet may use to their
// namespace names.
var namespaces = map[string]string{
	"rdf":     "http://www.w3.org/1999/02/22-rdf-syntax-ns#",
	"dc":      "http://purl.org/dc/elements/1.1/",
	"xmp":     "http://ns.adobe.com/xap/1.0/",
	"xmpMM":   "http://ns.adobe.com/xap/1.0/mm/",
	"pdf":     "http://ns.adobe.com/pdf/1.3/",
	"pdfaid":  "http://www.aiim.org/pdfa/ns/id/",
	"pdfuaid": "http://www.aiim.org/pdfua/ns/id/",
	"pdfxid":  "http://www.npes.org/pdfx/ns/id/",
	"pdfx":    "http://ns.adobe.com/pdfx/1.3/",
}

// Property is an XMP property: its qualified name, such as "pdfaid:part",
// and its value. The prefix is one of rdf, dc, xmp, xmpMM, pdf, pdfaid,
// pdfuaid, pdfxid and pdfx.
type Property struct {
	Name, Value string
}

// Identification describes the standard that a file conforms to, in the
// first rdf:Description of the XMP packet: Attributes are written as
// attributes of the description, such as pdfaid:part and
// pdfaid:conformance, and Elements as its child elements, such as
// pdfaid:rev.
type Identification struct {
	Attributes []Property
	Elements   []Property
}

// Packet is the content of an XMP metadata stream.
type Packet struct {
	// Metadata is the metadata of the document; nil is none.
	Metadata *html.Metadata
	// Identification, when not nil, describes the standard the file
	// conforms to.
	Identification *Identification
	// RDF replaces the RDF metadata generated from Metadata and
	// Identification when it is not nil.
	RDF []byte
	// Extra holds XML fragments added to the packet after the RDF metadata.
	Extra [][]byte
}

const (
	packetHeader = `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>` + "\n" +
		`<x:xmpmeta xmlns:x="adobe:ns:meta/">`
	packetFooter = "</x:xmpmeta>\n" + `<?xpacket end="r"?>`
)

// AddXMP adds the metadata stream of p to file and sets it as the /Metadata
// of the catalog (ISO 32000-1 §14.3.2).
func AddXMP(file *writer.PDF, p Packet, compress bool) {
	rdf := p.RDF
	if rdf == nil {
		rdf = RDF(p.Metadata, p.Identification)
	}
	parts := append([][]byte{[]byte(packetHeader), rdf}, p.Extra...)
	parts = append(parts, []byte(packetFooter))
	ref := file.Add(&writer.Stream{
		Dict:     writer.NewDict("Type", writer.Name("Metadata"), "Subtype", writer.Name("XML")),
		Data:     bytes.Join(parts, []byte("\n")),
		Compress: &compress,
	})
	file.Catalog().Set("Metadata", ref)
}

// RDF returns the RDF metadata of the XMP packet: the identification, if
// any, the producer, and the metadata of m, which may be nil. It holds the
// same values as the document information dictionary, with the dates kept
// as W3C date-times (XMP Specification Part 1 §8.2.1.5).
func RDF(m *html.Metadata, id *Identification) []byte {
	root := &element{name: "rdf:RDF"}
	description := func() *element {
		return root.add(&element{name: "rdf:Description", attrs: []Property{{"rdf:about", ""}}})
	}

	if id != nil {
		e := description()
		e.attrs = append(e.attrs, id.Attributes...)
		for _, p := range id.Elements {
			e.add(&element{name: p.Name, text: p.Value})
		}
	}
	producerDescription := description()
	producerDescription.attrs = append(producerDescription.attrs, Property{"pdf:Producer", producer()})

	if m == nil {
		return root.marshal()
	}
	alternative := func(name, text string) {
		li := &element{name: "rdf:li", attrs: []Property{{"xml:lang", "x-default"}}, text: text}
		description().add(&element{name: name}).add(&element{name: "rdf:Alt"}).add(li)
	}
	simple := func(name, text string) {
		description().add(&element{name: name, text: text})
	}
	if m.Title != nil && *m.Title != "" {
		alternative("dc:title", *m.Title)
	}
	if len(m.Authors) > 0 {
		seq := description().add(&element{name: "dc:creator"}).add(&element{name: "rdf:Seq"})
		for _, author := range m.Authors {
			seq.add(&element{name: "rdf:li", text: author})
		}
	}
	if m.Description != nil && *m.Description != "" {
		alternative("dc:description", *m.Description)
	}
	if len(m.Keywords) > 0 {
		simple("pdf:Keywords", strings.Join(m.Keywords, ", "))
	}
	if m.Generator != nil && *m.Generator != "" {
		simple("xmp:CreatorTool", *m.Generator)
	}
	if m.Created != nil && *m.Created != "" {
		simple("xmp:CreateDate", *m.Created)
	}
	if m.Modified != nil && *m.Modified != "" {
		simple("xmp:ModifyDate", *m.Modified)
	}
	return root.marshal()
}

// element is an XML element whose name and attribute names are qualified
// with the prefixes of namespaces.
type element struct {
	name     string
	attrs    []Property
	text     string
	children []*element
}

func (e *element) add(child *element) *element {
	e.children = append(e.children, child)
	return child
}

// marshal serializes e as the root of an XML document fragment, declaring
// on it the namespaces of every prefix used, sorted by prefix.
func (e *element) marshal() []byte {
	used := map[string]bool{}
	e.prefixes(used)
	prefixes := make([]string, 0, len(used))
	for prefix := range used {
		if _, ok := namespaces[prefix]; ok {
			prefixes = append(prefixes, prefix)
		}
	}
	sort.Strings(prefixes)
	declarations := make([]Property, len(prefixes))
	for i, prefix := range prefixes {
		declarations[i] = Property{"xmlns:" + prefix, namespaces[prefix]}
	}

	var b bytes.Buffer
	e.write(&b, declarations)
	return b.Bytes()
}

func (e *element) prefixes(used map[string]bool) {
	mark := func(name string) {
		if prefix, _, ok := strings.Cut(name, ":"); ok {
			used[prefix] = true
		}
	}
	mark(e.name)
	for _, a := range e.attrs {
		mark(a.Name)
	}
	for _, c := range e.children {
		c.prefixes(used)
	}
}

func (e *element) write(b *bytes.Buffer, declarations []Property) {
	b.WriteString("<" + e.name)
	for _, a := range append(declarations, e.attrs...) {
		b.WriteString(" " + a.Name + `="`)
		escapeXML(b, a.Value, true)
		b.WriteString(`"`)
	}
	if e.text == "" && len(e.children) == 0 {
		b.WriteString(" />")
		return
	}
	b.WriteString(">")
	escapeXML(b, e.text, false)
	for _, c := range e.children {
		c.write(b, nil)
	}
	b.WriteString("</" + e.name + ">")
}

// escapeXML writes s as XML character data, or as an attribute value when
// attr is set. Characters that XML 1.0 cannot carry (production [2]: most
// control characters, U+FFFE and U+FFFF) and invalid UTF-8 are written as
// U+FFFD, so that a title with a stray control character cannot make the
// packet ill-formed. Carriage returns, which a parser would turn into line
// feeds, are written as character references, as are the white space
// characters that attribute value normalization would turn into spaces.
func escapeXML(b *bytes.Buffer, s string, attr bool) {
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '\r':
			b.WriteString("&#13;")
		case attr && r == '"':
			b.WriteString("&quot;")
		case attr && r == '\n':
			b.WriteString("&#10;")
		case attr && r == '\t':
			b.WriteString("&#09;")
		case r == '\t' || r == '\n' || 0x20 <= r && r <= 0xD7FF || 0xE000 <= r && r <= 0xFFFD || 0x10000 <= r:
			// r is U+FFFD for invalid UTF-8, which the range allows.
			b.WriteRune(r)
		default:
			b.WriteRune(utf8.RuneError)
		}
	}
}
