package html

import (
	"strings"
	"sync"
	"testing"
)

// A parsed document is read by every rendering of it, so reading its
// elements must not write to them (run with -race).
func TestElementsAreReadOnly(t *testing.T) {
	doc := parseWithBase(t, `<html lang=FR><p class="a b">x<p lang=en>y<svg><text xml:lang=de>z</text></svg>`)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, e := range doc.Elements() {
				_ = e.Classes()
				_ = e.Lang()
			}
		}()
	}
	wg.Wait()
	var langs []string
	for _, e := range doc.Elements() {
		langs = append(langs, e.LocalName()+"="+e.Lang())
	}
	if got := strings.Join(langs, " "); got != "html=fr head=fr body=fr p=fr p=en svg=en text=de" {
		t.Errorf("langs: %s", got)
	}
	if c := find(t, doc, "p").Classes(); len(c) != 2 || c[1] != "b" {
		t.Errorf("classes %q", c)
	}
}
