package hyphen

import (
	"strconv"
	"strings"
	"testing"
)

// TestPositionCacheIsBounded hyphenates many distinct words with a shared
// dictionary: the dictionaries live as long as the process, so their cache
// of positions must not keep every word ever hyphenated.
func TestPositionCacheIsBounded(t *testing.T) {
	h := mustNew(t, "en", 2, 2)
	long := strings.Repeat("x", 500)
	for i := range 2500 {
		h.Positions(long + strconv.Itoa(i))
	}
	h.dict.mu.RLock()
	words, size := len(h.dict.cache), h.dict.cacheBytes
	h.dict.mu.RUnlock()
	if size > maxCacheBytes || words == 0 || words > maxCacheBytes/500 {
		t.Errorf("cache holds %d words, %d bytes", words, size)
	}
	if got, want := h.Positions("hyphenation"), mustNew(t, "en", 2, 2).Positions("hyphenation"); len(got) != len(want) || len(got) == 0 {
		t.Errorf("positions %v, want %v", got, want)
	}
}

// TestAliasResolves looks a new alias up through the case-insensitive
// lookup that New uses.
func TestAliasResolves(t *testing.T) {
	if err := Alias("xx_YY", "en"); err != nil {
		t.Fatal(err)
	}
	if _, err := New("xx-yy", 2, 2); err != nil {
		t.Fatal(err)
	}
}
