package html

import (
	"strings"

	nethtml "golang.org/x/net/html"
)

const doctypeSpace = " \t\n\f\r"

// normalizeDoctype replaces the doctype of a document with one that makes
// the parser choose the compatibility mode the HTML standard gives to the
// original: <!DOCTYPE html> when the document is not in quirks mode, and
// <!DOCTYPE> when it is. The parser gets some doctypes wrong: it compares
// the name to "html" with regard to case, and it puts a document with a
// public identifier and no system identifier in quirks mode.
func normalizeDoctype(s string) string {
	z := nethtml.NewTokenizer(strings.NewReader(s))
	offset := 0
	for {
		switch z.Next() {
		case nethtml.CommentToken:
		case nethtml.TextToken:
			if strings.Trim(string(z.Raw()), doctypeSpace) != "" {
				return s
			}
		case nethtml.DoctypeToken:
			raw := string(z.Raw())
			const keyword = "<!doctype"
			if len(raw) < len(keyword) || asciiLower(raw[:len(keyword)]) != keyword {
				return s
			}
			replacement := "<!DOCTYPE html>"
			if doctypeIsQuirks(strings.TrimSuffix(raw[len(keyword):], ">")) {
				replacement = "<!DOCTYPE>"
			}
			return s[:offset] + replacement + s[offset+len(raw):]
		default:
			return s
		}
		offset += len(z.Raw())
	}
}

// doctypeIsQuirks reports whether a doctype puts a document in quirks mode
// (the limited quirks mode does not count). The argument is the text of the
// doctype after the doctype keyword.
func doctypeIsQuirks(s string) bool {
	s = strings.TrimLeft(s, doctypeSpace)
	end := strings.IndexAny(s, doctypeSpace)
	if end < 0 {
		end = len(s)
	}
	if asciiLower(s[:end]) != "html" {
		return true
	}
	s = strings.TrimLeft(s[end:], doctypeSpace)
	if s == "" {
		return false
	}
	if len(s) < len("public") {
		return true
	}
	keyword := asciiLower(s[:len("public")])
	s = strings.TrimLeft(s[len("public"):], doctypeSpace)
	var public, system string
	var hasPublic, hasSystem, ok bool
	switch keyword {
	case "public":
		if public, s, ok = doctypeIdentifier(s); !ok {
			return true
		}
		hasPublic = true
		s = strings.TrimLeft(s, doctypeSpace)
		if s != "" {
			if system, _, ok = doctypeIdentifier(s); !ok {
				return true
			}
			hasSystem = true
		}
	case "system":
		if system, _, ok = doctypeIdentifier(s); !ok {
			return true
		}
		hasSystem = true
	default:
		return true
	}
	if hasSystem && asciiLower(system) == "http://www.ibm.com/data/dtd/v11/ibmxhtml1-transitional.dtd" {
		return true
	}
	if !hasPublic {
		return false
	}
	lower := asciiLower(public)
	switch lower {
	case "-//w3o//dtd w3 html strict 3.0//en//", "-/w3c/dtd html 4.0 transitional/en", "html":
		return true
	}
	for _, prefix := range quirksPublicIDs {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	if !hasSystem {
		for _, prefix := range quirksWithoutSystemIDs {
			if strings.HasPrefix(lower, prefix) {
				return true
			}
		}
	}
	return false
}

// doctypeIdentifier reads a quoted public or system identifier at the start
// of s, and returns it with the text after it. ok is false when s does not
// start with a quote or the identifier is not closed.
func doctypeIdentifier(s string) (id, rest string, ok bool) {
	if s == "" || (s[0] != '"' && s[0] != '\'') {
		return "", s, false
	}
	end := strings.IndexByte(s[1:], s[0])
	if end < 0 {
		return "", "", false
	}
	return s[1 : 1+end], s[2+end:], true
}

// quirksWithoutSystemIDs holds, in lower case, the prefixes of the public
// identifiers that put a document in quirks mode only when the doctype has
// no system identifier.
var quirksWithoutSystemIDs = []string{
	"-//w3c//dtd html 4.01 frameset//",
	"-//w3c//dtd html 4.01 transitional//",
}

// quirksPublicIDs holds, in lower case, the prefixes of the public
// identifiers that put a document in quirks mode.
var quirksPublicIDs = []string{
	"+//silmaril//dtd html pro v0r11 19970101//",
	"-//as//dtd html 3.0 aswedit + extensions//",
	"-//advasoft ltd//dtd html 3.0 aswedit + extensions//",
	"-//ietf//dtd html 2.0 level 1//",
	"-//ietf//dtd html 2.0 level 2//",
	"-//ietf//dtd html 2.0 strict level 1//",
	"-//ietf//dtd html 2.0 strict level 2//",
	"-//ietf//dtd html 2.0 strict//",
	"-//ietf//dtd html 2.0//",
	"-//ietf//dtd html 2.1e//",
	"-//ietf//dtd html 3.0//",
	"-//ietf//dtd html 3.2 final//",
	"-//ietf//dtd html 3.2//",
	"-//ietf//dtd html 3//",
	"-//ietf//dtd html level 0//",
	"-//ietf//dtd html level 1//",
	"-//ietf//dtd html level 2//",
	"-//ietf//dtd html level 3//",
	"-//ietf//dtd html strict level 0//",
	"-//ietf//dtd html strict level 1//",
	"-//ietf//dtd html strict level 2//",
	"-//ietf//dtd html strict level 3//",
	"-//ietf//dtd html strict//",
	"-//ietf//dtd html//",
	"-//metrius//dtd metrius presentational//",
	"-//microsoft//dtd internet explorer 2.0 html strict//",
	"-//microsoft//dtd internet explorer 2.0 html//",
	"-//microsoft//dtd internet explorer 2.0 tables//",
	"-//microsoft//dtd internet explorer 3.0 html strict//",
	"-//microsoft//dtd internet explorer 3.0 html//",
	"-//microsoft//dtd internet explorer 3.0 tables//",
	"-//netscape comm. corp.//dtd html//",
	"-//netscape comm. corp.//dtd strict html//",
	"-//o'reilly and associates//dtd html 2.0//",
	"-//o'reilly and associates//dtd html extended 1.0//",
	"-//o'reilly and associates//dtd html extended relaxed 1.0//",
	"-//sq//dtd html 2.0 hotmetal + extensions//",
	"-//softquad software//dtd hotmetal pro 6.0::19990601::extensions to html 4.0//",
	"-//softquad//dtd hotmetal pro 4.0::19971010::extensions to html 4.0//",
	"-//spyglass//dtd html 2.0 extended//",
	"-//sun microsystems corp.//dtd hotjava html//",
	"-//sun microsystems corp.//dtd hotjava strict html//",
	"-//w3c//dtd html 3 1995-03-24//",
	"-//w3c//dtd html 3.2 draft//",
	"-//w3c//dtd html 3.2 final//",
	"-//w3c//dtd html 3.2//",
	"-//w3c//dtd html 3.2s draft//",
	"-//w3c//dtd html 4.0 frameset//",
	"-//w3c//dtd html 4.0 transitional//",
	"-//w3c//dtd html experimental 19960712//",
	"-//w3c//dtd html experimental 970421//",
	"-//w3c//dtd w3 html//",
	"-//w3o//dtd w3 html 3.0//",
	"-//webtechs//dtd mozilla html 2.0//",
	"-//webtechs//dtd mozilla html//",
}

// asciiLower lowercases only the ASCII letters of s: the HTML standard
// compares doctype keywords and identifiers ASCII case-insensitively.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}
