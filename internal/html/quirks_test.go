package html

import "testing"

func TestDoctypeSelectsTheCompatibilityMode(t *testing.T) {
	const w3c = "-//W3C//DTD "
	tests := []struct {
		name, doctype string
		quirks        bool
	}{
		{"html5", `<!DOCTYPE html>`, false},
		{"uppercase name", `<!DOCTYPE HTML>`, false},
		{"mixed case name", `<!doctype Html>`, false},
		{"no doctype", ``, true},
		{"other name", `<!DOCTYPE svg>`, true},
		{"no name", `<!DOCTYPE>`, true},
		{"strict 4.01 without system id", `<!DOCTYPE HTML PUBLIC "` + w3c + `HTML 4.01//EN">`, false},
		{"non-ASCII capital in a quirks prefix", "<!DOCTYPE html PUBLIC \"-//\u0130ETF//DTD HTML//EN\">", false},
		{"non-ASCII long s in a system id", "<!DOCTYPE html SYSTEM \"http://www.ibm.com/data/dtd/v11/ibmxhtml1-tran\u017fitional.dtd\">", false},
		{"strict 4.01 with system id", `<!DOCTYPE HTML PUBLIC "` + w3c + `HTML 4.01//EN" "http://www.w3.org/TR/html4/strict.dtd">`, false},
		{"xhtml strict", `<!DOCTYPE html PUBLIC "` + w3c + `XHTML 1.0 Strict//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-strict.dtd">`, false},
		{"4.01 transitional without system id", `<!DOCTYPE HTML PUBLIC "` + w3c + `HTML 4.01 Transitional//EN">`, true},
		{"4.01 frameset without system id", `<!DOCTYPE HTML PUBLIC "` + w3c + `HTML 4.01 Frameset//EN">`, true},
		{"4.01 transitional with system id", `<!DOCTYPE HTML PUBLIC "` + w3c + `HTML 4.01 Transitional//EN" "http://www.w3.org/TR/html4/loose.dtd">`, false},
		{"4.01 frameset with system id", `<!DOCTYPE HTML PUBLIC "` + w3c + `HTML 4.01 Frameset//EN" "http://www.w3.org/TR/html4/frameset.dtd">`, false},
		{"xhtml transitional", `<!DOCTYPE html PUBLIC "` + w3c + `XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">`, false},
		{"xhtml frameset", `<!DOCTYPE html PUBLIC "` + w3c + `XHTML 1.0 Frameset//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-frameset.dtd">`, false},
		{"4.0 transitional", `<!DOCTYPE HTML PUBLIC "` + w3c + `HTML 4.0 Transitional//EN">`, true},
		{"html 3.2", `<!DOCTYPE HTML PUBLIC "` + w3c + `HTML 3.2 Final//EN">`, true},
		{"html 2.0", `<!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">`, true},
		{"public id html", `<!DOCTYPE html PUBLIC "HTML">`, true},
		{"w3 html strict 3.0", `<!DOCTYPE html PUBLIC "-//W3O//DTD W3 HTML Strict 3.0//EN//">`, true},
		{"4.0 transitional slashes", `<!DOCTYPE html PUBLIC "-/W3C/DTD HTML 4.0 Transitional/EN">`, true},
		{"ibm system id", `<!DOCTYPE html SYSTEM "http://www.ibm.com/data/dtd/v11/ibmxhtml1-transitional.dtd">`, true},
		{"about legacy compat", `<!DOCTYPE html SYSTEM "about:legacy-compat">`, false},
		{"bogus identifiers", `<!DOCTYPE html bogus>`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := ParseString(tt.doctype+`<p>a<table></table>`, "")
			if err != nil {
				t.Fatal(err)
			}
			table := findElement(doc.Root, "table")
			if table == nil {
				t.Fatal("no table element")
			}
			inParagraph := table.ParentElement().LocalName() == "p"
			if inParagraph != tt.quirks {
				t.Errorf("table in paragraph = %v, want quirks mode %v", inParagraph, tt.quirks)
			}
		})
	}
}

func TestDoctypeNormalizationKeepsTheRestOfTheSource(t *testing.T) {
	doc, err := ParseString("<!-- c -->\n<!DOCTYPE HTML>\n<html lang=fr><body><p id=a>x<table></table>", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.Root.Get("lang"); got != "fr" {
		t.Errorf("lang = %q, want fr", got)
	}
	table := findElement(doc.Root, "table")
	if table == nil || table.ParentElement().LocalName() != "body" {
		t.Errorf("table is not a child of body in no-quirks mode")
	}
}

func findElement(e *Element, name string) *Element {
	if e.LocalName() == name {
		return e
	}
	for _, c := range e.Children() {
		if f := findElement(c, name); f != nil {
			return f
		}
	}
	return nil
}
