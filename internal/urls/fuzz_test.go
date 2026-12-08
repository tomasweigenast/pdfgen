package urls

import (
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func FuzzDataURL(f *testing.F) {
	for _, s := range []string{
		",hello", "text/plain;charset=utf-8,caf%C3%A9", ";base64,aGVsbG8=", "image/png;BASE64,iVBO%0ARw0K",
		"text/css;base64,!!!", ";base64,a", "", "no comma", "%2C,%", "x/y;a=\"b,c\";base64,QUJD",
		";base64,=====", "TEXT/HTML;Charset=\"latin1\",%E9", "/;,", "text/plain;charset=,x",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		url := "data:" + s
		resp, err := fetchData(url)
		if err != nil {
			return
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if len(body) > len(s) {
			t.Fatalf("decoded %d bytes from a %d byte URL", len(body), len(s))
		}
		if n, err := strconv.Atoi(resp.Header.Get("Content-Length")); err != nil || n != len(body) {
			t.Fatalf("Content-Length %q for %d bytes", resp.Header.Get("Content-Length"), len(body))
		}
		if !strings.Contains(resp.MIMEType, "/") || resp.MIMEType != strings.ToLower(resp.MIMEType) {
			t.Fatalf("MIMEType = %q", resp.MIMEType)
		}
		if resp.URL != url || resp.Status != 200 {
			t.Fatalf("URL %q status %d", resp.URL, resp.Status)
		}
	})
}

func FuzzJoin(f *testing.F) {
	for _, s := range [][2]string{
		{"http://example.com/a/b/c", "../d"}, {"http://example.com/a/", "//other/x?y#z"},
		{"file:///tmp/dir/", "img.png"}, {"https://h/a?q", "?r"}, {"http://h", "#f"},
		{"http://h/a/b", "../../../../x"}, {"http://[::1/", "x"}, {"data:,x", "y"},
		{"file:///C:/dir/a.html", "b/./c/.."}, {"mailto:a@b", "x"}, {" \thttp://h/a", "b"},
		{"http://h/a", "https:x"}, {"http://h/é", "ü%zz"}, {"custom:a/b", "c"}, {"http://h/a", " https:x"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, base, ref string) {
		joined, err := resolve(base, ref)
		if got := Join(base, ref); err == nil && got != joined || err != nil && got != ref {
			t.Fatalf("Join = %q, resolve = %q, %v", got, joined, err)
		}
		// Resolving against an absolute hierarchical base gives an absolute
		// URL, unless the reference has a scheme of its own and is returned
		// as is.
		if err == nil && Scheme(base) != "" && base == strings.TrimSpace(base) && usesRelative(Scheme(base)) &&
			!(joined == ref && hasOwnScheme(ref)) && !IsAbsolute(joined) {
			t.Fatalf("Join(%q, %q) = %q is not absolute", base, ref, joined)
		}
		if len(joined) > len(base)+len(ref)+4 {
			t.Fatalf("Join(%q, %q) grew to %d bytes", base, ref, len(joined))
		}
		uri := IRIToURI(joined)
		if again := IRIToURI(uri); again != uri {
			t.Fatalf("IRIToURI not idempotent: %q then %q", uri, again)
		}
		if !strings.HasPrefix(joined, "data:") {
			for i := 0; i < len(uri); i++ {
				if !isURISafe(uri[i]) {
					t.Fatalf("IRIToURI(%q) = %q keeps byte %#x", joined, uri, uri[i])
				}
			}
		}
		// Escapes decode to valid UTF-8; raw bytes of the input are kept.
		if u := Unquote(joined); utf8.ValidString(joined) && !utf8.ValidString(u) {
			t.Fatalf("Unquote(%q) is not UTF-8", joined)
		}
	})
}

func FuzzGetLink(f *testing.F) {
	for _, s := range [][2]string{
		{"#top", ""}, {"#", "http://h/a"}, {"http://h/a#x", "http://h/a"}, {"b.html#x", "http://h/a.html"},
		{"rel", ""}, {"", "http://h/a"}, {"#%C3%A9%zz", ""}, {"http://[x", "http://h/"},
		{"file:///a#b", "file:///a"}, {"javascript:alert(1)", "http://h/"},
	} {
		f.Add(s[0], s[1])
	}
	logger := slog.New(slog.DiscardHandler)
	f.Fuzz(func(t *testing.T, url, base string) {
		link := GetLink(logger, url, base)
		if link == nil {
			return
		}
		switch link.Kind {
		case LinkInternal:
			if utf8.ValidString(url) && !utf8.ValidString(link.Target) {
				t.Fatalf("internal target %q is not UTF-8", link.Target)
			}
		case LinkExternal:
			if link.Target == "" {
				t.Fatal("empty external target")
			}
			if !strings.HasPrefix(link.Target, "data:") {
				for i := 0; i < len(link.Target); i++ {
					if !isURISafe(link.Target[i]) {
						t.Fatalf("external target %q is not ASCII-safe", link.Target)
					}
				}
			}
		default:
			t.Fatalf("kind %d", link.Kind)
		}
	})
}

func hasOwnScheme(ref string) bool {
	r, err := split(ref)
	return err == nil && r.scheme != ""
}
