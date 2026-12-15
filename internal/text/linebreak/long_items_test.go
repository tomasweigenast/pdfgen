package linebreak

import (
	"math"
	"testing"
	"unicode/utf8"
)

// Items longer than the limit are split into consecutive parts of at most
// the limit that keep the other fields; shorter ones are kept as they are.
func TestSplitLongItems(t *testing.T) {
	short := &item{start: 0, end: 3, script: 1}
	long := &item{start: 3, end: 13, script: 2, spacing: 5}
	items := splitLongItems([]*item{short, long}, 4)
	want := [][2]int{{0, 3}, {3, 7}, {7, 11}, {11, 13}}
	if len(items) != len(want) {
		t.Fatalf("%d items, want %d", len(items), len(want))
	}
	if items[0] != short {
		t.Error("the short item was replaced")
	}
	for i, it := range items {
		if [2]int{it.start, it.end} != want[i] {
			t.Errorf("item %d spans %d:%d, want %v", i, it.start, it.end, want[i])
		}
		if i > 0 && (it.script != 2 || it.spacing != 5) {
			t.Errorf("item %d lost the fields of the long item", i)
		}
	}
	if long.start != 3 || long.end != 13 {
		t.Error("the long item was changed")
	}
	if same := splitLongItems([]*item{short}, 4); len(same) != 1 || same[0] != short {
		t.Error("items within the limit were copied")
	}
}

// Every item fits the 32-bit byte offsets of shaped clusters, with half of
// the range left for the context and language HarfBuzz is given with it.
func TestMaxItemRunesFitClusters(t *testing.T) {
	if int64(maxItemRunes)*utf8.UTFMax > math.MaxInt32/2+1 {
		t.Fatalf("%d characters may take more than 1 GiB", maxItemRunes)
	}
}
