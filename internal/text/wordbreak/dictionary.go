package wordbreak

import (
	"bufio"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// maxWordRunes bounds the length of the words looked up. The longest entry
// of the dictionaries in use has 60 characters.
const maxWordRunes = 64

// outsideBMP stands for the characters that cannot be part of a word.
const outsideBMP = 0xffff

// Dictionary is a set of words. It is immutable and safe for concurrent
// use.
//
// The words are kept sorted in one array of UTF-16 code units, so a lookup
// narrows an index range character by character and finds every word that
// is a prefix of a text in one pass. The scripts covered live in the Basic
// Multilingual Plane, which halves the memory of a rune array.
type Dictionary struct {
	chars []uint16
	offs  []uint32 // word i is chars[offs[i]:offs[i+1]]
}

// NewDictionary returns the dictionary of words. Blank words, duplicates and
// words with characters outside the Basic Multilingual Plane are dropped.
func NewDictionary(words []string) *Dictionary {
	clean := make([]string, 0, len(words))
	for _, w := range words {
		w = strings.TrimSpace(w)
		if w == "" || utf8.RuneCountInString(w) > maxWordRunes {
			continue
		}
		if strings.ContainsFunc(w, func(r rune) bool { return r > 0xfffe || r == utf8.RuneError }) {
			continue
		}
		clean = append(clean, w)
	}
	// UTF-8 preserves code point order, which for the Basic Multilingual
	// Plane is the order of the UTF-16 code units.
	slices.Sort(clean)
	clean = slices.Compact(clean)

	d := &Dictionary{offs: make([]uint32, 1, len(clean)+1)}
	for _, w := range clean {
		for _, r := range w {
			d.chars = append(d.chars, uint16(r))
		}
		d.offs = append(d.offs, uint32(len(d.chars)))
	}
	d.chars = slices.Clip(d.chars)
	return d
}

// ParseDictionary reads a word list with one word per line. Lines that
// start with '#' after optional white space are comments, and a byte order
// mark at the start is ignored.
func ParseDictionary(r io.Reader) (*Dictionary, error) {
	var words []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	first := true
	for sc.Scan() {
		line := sc.Text()
		if first {
			line = strings.TrimPrefix(line, "\xef\xbb\xbf")
			first = false
		}
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		words = append(words, line)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return NewDictionary(words), nil
}

// Len returns the number of words.
func (d *Dictionary) Len() int { return len(d.offs) - 1 }

func (d *Dictionary) wordLen(i int) int { return int(d.offs[i+1] - d.offs[i]) }

func (d *Dictionary) at(i, k int) uint16 { return d.chars[int(d.offs[i])+k] }

// prefixes appends to out the lengths, in characters and in increasing
// order, of the words that are a prefix of text. It also returns how many
// characters of text are a prefix of some word, whether or not it is a
// whole word.
func (d *Dictionary) prefixes(text []uint16, out []int) ([]int, int) {
	out = out[:0]
	lo, hi := 0, d.Len()
	matched := 0
	for k := 0; lo < hi; k++ {
		matched = k
		// The word equal to text[:k], if any, sorts before the longer
		// words that share it.
		if k > 0 && d.wordLen(lo) == k {
			out = append(out, k)
			lo++
			if lo >= hi {
				break
			}
		}
		if k >= len(text) || k >= maxWordRunes {
			break
		}
		c := text[k]
		start := lo
		first := start + searchFrom(hi-start, func(i int) bool { return d.at(start+i, k) >= c })
		last := first + searchFrom(hi-first, func(i int) bool { return d.at(first+i, k) > c })
		lo, hi = first, last
	}
	return out, matched
}

// searchFrom returns the smallest i in [0, n) for which pred is true, or n.
func searchFrom(n int, pred func(int) bool) int {
	lo, hi := 0, n
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if pred(mid) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return lo
}
