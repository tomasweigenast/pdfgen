package svg

import (
	"strings"
	"testing"
	"time"
)

// Text split by comments or CDATA sections into many pieces is joined in
// linear time: with an entity of 1 kB, 10000 pieces make 10 MB of text.
func TestTextInManyPiecesIsParsedInLinearTime(t *testing.T) {
	value := strings.Repeat("x", 1000)
	var b strings.Builder
	b.WriteString(`<!DOCTYPE svg [<!ENTITY e "` + value + `">]><svg xmlns="http://www.w3.org/2000/svg"><text>`)
	for range 10000 {
		b.WriteString(`&e;<!---->`)
	}
	b.WriteString(`</text><g/>`)
	for range 10000 {
		b.WriteString(`&e;<![CDATA[]]>`)
	}
	b.WriteString(`</svg>`)
	start := time.Now()
	root, err := parseXML([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("parsing took %s", elapsed)
	}
	if got := len(root.children[0].Text); got != 10000*len(value) {
		t.Errorf("text length = %d, want %d", got, 10000*len(value))
	}
	if got := len(root.children[1].Tail); got != 10000*len(value) {
		t.Errorf("tail length = %d, want %d", got, 10000*len(value))
	}
}
