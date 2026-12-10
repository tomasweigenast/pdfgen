package svg

import (
	"strings"
	"testing"
)

// A document has at most one document type declaration, before its root
// element (XML 1.0 §2.8), and no other markup declaration outside of it:
// each declaration made the whole document be searched again for entity
// references.
func TestMisplacedDeclarationsFailTheDocument(t *testing.T) {
	for _, doc := range []string{
		`<!DOCTYPE svg [<!ENTITY e "x">]><!DOCTYPE a><svg>&e;</svg>`,
		`<!DOCTYPE a><!DOCTYPE b><svg/>`,
		`<svg/><!DOCTYPE a>`,
		`<svg><!DOCTYPE a></svg>`,
		`<!ELEMENT svg ANY><svg/>`,
		`<!DOCTYPE svg [<!ENTITY e "x">]>` + strings.Repeat(`<!DOCTYPE a>`, 5000) + `<svg>` + strings.Repeat("&e;", 5000) + `</svg>`,
	} {
		if _, err := parseXML([]byte(doc)); err == nil {
			t.Errorf("%.60q parsed", doc)
		}
	}
	for _, doc := range []string{
		`<?xml version="1.0"?><!-- c --><!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd"><!-- c --><svg/>`,
		`<!DOCTYPE svg [<!ENTITY e "x">]><svg>&e;</svg><!-- c -->`,
	} {
		if _, err := parseXML([]byte(doc)); err != nil {
			t.Errorf("%.60q: %v", doc, err)
		}
	}
}
