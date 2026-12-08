package metadata

import (
	"bytes"
	"encoding/xml"
	"io"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/html"
)

// xmlRunes is the set of characters that XML 1.0 allows (production [2]).
func xmlRune(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' ||
		0x20 <= r && r <= 0xD7FF || 0xE000 <= r && r <= 0xFFFD || 0x10000 <= r && r <= 0x10FFFF
}

// wantXML returns the text that an XML parser must give back for s: the
// characters that XML cannot carry come back as U+FFFD, and a literal
// carriage return survives because it is written as a character reference.
func wantXML(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 || !xmlRune(r) {
			r = '�'
		}
		b.WriteRune(r)
		i += size
	}
	return b.String()
}

// parseRDF parses the RDF fragment with encoding/xml, strictly, and returns
// the text of its elements keyed by their path of local names, such as
// "RDF/Description/title/Alt/li". The texts of repeated paths are appended
// to a list, in document order.
func parseRDF(t testing.TB, data []byte) map[string][]string {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	var path []string
	text := map[string][]string{}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return text
		}
		if err != nil {
			t.Fatalf("RDF is not well-formed XML: %v\n%q", err, data)
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			path = append(path, tok.Name.Local)
			key := strings.Join(path, "/")
			text[key] = append(text[key], "")
		case xml.EndElement:
			path = path[:len(path)-1]
		case xml.CharData:
			key := strings.Join(path, "/")
			list := text[key]
			list[len(list)-1] += string(tok)
		}
	}
}

// checkRDF writes the RDF of a document with these metadata and checks that
// it is well-formed XML that holds every value.
func checkRDF(t testing.TB, title, description, generator, created, modified string, authors, keywords []string) {
	t.Helper()
	m := &html.Metadata{
		Title: &title, Description: &description, Generator: &generator,
		Created: &created, Modified: &modified,
		Authors: authors, Keywords: keywords,
	}
	text := parseRDF(t, RDF(m, nil))
	const d = "RDF/Description/"
	check := func(path string, want ...string) {
		t.Helper()
		for i := range want {
			want[i] = wantXML(want[i])
		}
		if got := text[path]; !slices.Equal(got, want) {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if title != "" {
		check(d+"title/Alt/li", title)
	}
	check(d+"creator/Seq/li", authors...)
	if description != "" {
		check(d+"description/Alt/li", description)
	}
	if len(keywords) > 0 {
		check(d+"Keywords", strings.Join(keywords, ", "))
	}
	if generator != "" {
		check(d+"CreatorTool", generator)
	}
	if created != "" {
		check(d+"CreateDate", created)
	}
	if modified != "" {
		check(d+"ModifyDate", modified)
	}
}

func FuzzXMP(f *testing.F) {
	f.Add("Title", "Author", "Desc", "kw1", "Tool", "2011-04", "2012")
	f.Add("a < b & c ]]> d", "\"quoted\" 'x'", "tab\tnl\ncr\r", "k,]]>", "</x:xmpmeta>", "<!--", "-->")
	f.Add("nul\x00char", "\x01\x02\x1f", "\x7f\x80\x9f", "\xff\xfe", "\ufffe\uffff", "\U0001F600", "\xed\xa0\x80")
	f.Add("<?xpacket end=\"r\"?>", "<rdf:li>", "&amp;&lt;&#0;", "&#x1;", "<![CDATA[x]]>", "]]>", "\r\n")
	f.Fuzz(func(t *testing.T, title, author, description, keyword, generator, created, modified string) {
		checkRDF(t, title, description, generator, created, modified,
			[]string{author, author + "2"}, []string{keyword, keyword + "2"})
	})
}
