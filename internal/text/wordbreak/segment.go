package wordbreak

import (
	"sync"
	"unicode"

	"github.com/tomasweigenast/pdfgen/internal/logging"
)

const (
	// MaxRunes is the number of characters of a text that are examined;
	// the rest is left unsegmented. It bounds the time and the memory a
	// single paragraph can cost.
	MaxRunes = 1 << 16

	// minSpan is the shortest run that is segmented.
	minSpan = 4

	// maxCandidates bounds the words tried at a position.
	maxCandidates = 20

	// rootCombineThreshold is the length under which a word followed by
	// text that is not in the dictionary absorbs that text, and
	// prefixCombineThreshold the number of characters the unknown text
	// has to share with a dictionary word to be kept apart.
	rootCombineThreshold   = 3
	prefixCombineThreshold = 3

	// lookupsPerRune bounds the dictionary lookups of the lookahead; past
	// it the longest word is taken without comparing alternatives.
	lookupsPerRune = 16
)

// scriptOf returns the script of r and whether it has dictionary
// segmentation. Only letters and marks are segmented (the characters of
// line break class SA): the digits, currency signs and punctuation of the
// same blocks end a run, so that UAX #14 keeps deciding around them.
func scriptOf(r rune) (Script, bool) {
	if r >= 0xe00 && !unicode.In(r, unicode.L, unicode.M) {
		return 0, false
	}
	switch {
	case r < 0xe00:
		return 0, false
	case r <= 0xe7f:
		return Thai, true
	case r <= 0xeff:
		return Lao, true
	case r >= 0x1000 && r <= 0x109f, r >= 0xa9e0 && r <= 0xa9ff, r >= 0xaa60 && r <= 0xaa7f:
		return Burmese, true
	case r >= 0x1780 && r <= 0x17ff, r >= 0x19e0 && r <= 0x19ff:
		return Khmer, true
	}
	return 0, false
}

// tooLongOnce limits the warning to one per process: the same long text is
// segmented again by every query on it. Being process-wide, the warning
// goes to the global logger.
var tooLongOnce sync.Once

func containsDictionaryScript(text []rune) bool {
	for _, r := range text {
		if _, ok := scriptOf(r); ok {
			return true
		}
	}
	return false
}

func isMark(r rune) bool { return unicode.Is(unicode.M, r) }

// rules are the character sets that decide where a word may end and begin
// when the text between two dictionary words has to be resynchronised.
type rules struct {
	// canEnd reports whether a word may end after r, canBegin whether a
	// word may start with r.
	canEnd, canBegin func(r rune) bool
	// suffix reports the characters that repeat or abbreviate the word
	// before them and are kept with it.
	suffix func(r rune) bool
}

func between(r, lo, hi rune) bool { return r >= lo && r <= hi }

var scriptRules = [numScripts]rules{
	Thai: {
		// A word does not end after MAI HAN-AKAT or a leading vowel, and
		// starts with a consonant or a leading vowel.
		canEnd: func(r rune) bool {
			return between(r, 0xe01, 0xe3a) && r != 0xe31 && !between(r, 0xe40, 0xe44) || between(r, 0xe45, 0xe4e)
		},
		canBegin: func(r rune) bool { return between(r, 0xe01, 0xe2e) || between(r, 0xe40, 0xe44) },
		suffix:   func(r rune) bool { return r == 0xe2f || r == 0xe46 },
	},
	Lao: {
		canEnd: func(r rune) bool {
			return between(r, 0xe81, 0xebd) && !between(r, 0xec0, 0xec4) || between(r, 0xec8, 0xecd) || between(r, 0xedc, 0xedf)
		},
		canBegin: func(r rune) bool {
			return between(r, 0xe81, 0xeae) || between(r, 0xedc, 0xedd) || between(r, 0xec0, 0xec4)
		},
		suffix: func(r rune) bool { return r == 0xec6 },
	},
	Khmer: {
		// COENG subscripts the next consonant, so a word cannot end
		// after it.
		canEnd: func(r rune) bool {
			return between(r, 0x1780, 0x17d3) && r != 0x17d2 || between(r, 0x17dd, 0x17dd)
		},
		canBegin: func(r rune) bool { return between(r, 0x1780, 0x17b3) },
		suffix:   func(r rune) bool { return r == 0x17d7 },
	},
	Burmese: {
		// A word does not end after a virama, which stacks the next
		// consonant.
		canEnd: func(r rune) bool {
			return (between(r, 0x1000, 0x103f) || between(r, 0x1050, 0x1059)) && r != 0x1039
		},
		canBegin: func(r rune) bool {
			return between(r, 0x1000, 0x102a) || r == 0x103f || between(r, 0x1050, 0x1055)
		},
		suffix: func(r rune) bool { return false },
	},
}

// Breaks returns the offsets in text, in increasing order, where a word
// ends and the next one starts. Offsets 0 and len(text) are never
// returned. Text in a script without a dictionary yields no breaks.
func Breaks(text []rune) []int {
	if !registered.Load() {
		return nil
	}
	if len(text) > MaxRunes {
		if containsDictionaryScript(text[MaxRunes:]) {
			tooLongOnce.Do(func() {
				logging.Warnf(nil, "Text in a script that needs a word dictionary is longer than %d characters: the rest of the paragraph is not broken between words", MaxRunes)
			})
		}
		text = text[:MaxRunes]
	}
	var out []int
	for i := 0; i < len(text); {
		script, ok := scriptOf(text[i])
		if !ok {
			i++
			continue
		}
		j := i + 1
		for j < len(text) {
			if s, ok := scriptOf(text[j]); !ok || s != script {
				break
			}
			j++
		}
		if j-i >= minSpan {
			if dict := dictionaryOf(script); dict != nil {
				out = segment(out, text, i, j, dict, &scriptRules[script])
			}
		}
		i = j
	}
	return out
}

// segmenter holds the state of the segmentation of one run.
type segmenter struct {
	dict    *Dictionary
	rules   *rules
	text    []rune   // the whole text, for character classes
	units   []uint16 // the run, for dictionary lookups
	base    int      // offset of the run in text
	lookups int
	budget  int

	c1, c2, c3 []int
}

func segment(out []int, text []rune, start, end int, dict *Dictionary, r *rules) []int {
	s := &segmenter{
		dict:   dict,
		rules:  r,
		text:   text,
		units:  make([]uint16, end-start),
		base:   start,
		budget: lookupsPerRune * (end - start),
		c1:     make([]int, 0, maxCandidates),
		c2:     make([]int, 0, maxCandidates),
		c3:     make([]int, 0, maxCandidates),
	}
	for i, ch := range text[start:end] {
		if ch > 0xfffe {
			ch = outsideBMP
		}
		s.units[i] = uint16(ch)
	}
	n := end - start
	for pos := 0; pos < n; {
		length := s.word(pos, n)
		if length <= 0 {
			length = 1
		}
		pos += length
		if pos < n {
			out = append(out, s.base+pos)
		}
	}
	return out
}

// candidates fills buf with the lengths of the words that start at pos, up
// to maxCandidates of them, and returns them with the longest prefix of a
// word that the text shares.
func (s *segmenter) candidates(buf []int, pos int) ([]int, int) {
	s.lookups++
	lens, prefix := s.dict.prefixes(s.units[pos:], buf)
	if len(lens) > maxCandidates {
		lens = lens[len(lens)-maxCandidates:]
	}
	return lens, prefix
}

func (s *segmenter) char(pos int) rune { return s.text[s.base+pos] }

// word returns the length of the word that starts at pos.
func (s *segmenter) word(pos, end int) int {
	var length int
	s.c1, _ = s.candidates(s.c1, pos)
	switch n := len(s.c1); {
	case n == 1:
		length = s.c1[0]
	case n > 1:
		length = s.bestCandidate(pos, end)
	}

	// Text that is not a word is absorbed by a short preceding word, or
	// scanned for the next place where a dictionary word starts.
	if next := pos + length; next < end && length < rootCombineThreshold {
		s.c2, _ = s.candidates(s.c2, next)
		var prefix int
		if len(s.c2) == 0 {
			_, prefix = s.candidates(s.c3, next)
		}
		if len(s.c2) == 0 && (length == 0 || prefix < prefixCombineThreshold) {
			length += s.skipUnknown(next, end)
		}
	}

	// A word never ends before a combining mark.
	for pos+length < end && isMark(s.char(pos+length)) {
		length++
	}

	// Repetition and abbreviation marks belong to the word before them.
	// A mark is absorbed once, so a run of the same mark is not joined.
	for next := pos + length; length > 0 && next < end && s.rules.suffix(s.char(next)) && s.char(next) != s.char(next-1); next = pos + length {
		length++
	}
	// Nor before a mark following an absorbed suffix.
	for pos+length < end && isMark(s.char(pos+length)) {
		length++
	}
	return length
}

// bestCandidate picks among the several words that start at pos the one
// that lets the text continue with the most dictionary words, looking up to
// two words ahead. Candidates are tried from the longest; the longest one
// followed by two more words wins at once, otherwise the last one followed
// by a word does, and the longest one when none is.
func (s *segmenter) bestCandidate(pos, end int) int {
	first := s.c1
	best := first[len(first)-1]
	if pos+best >= end || s.lookups > s.budget {
		return best
	}
	for i := len(first) - 1; i >= 0; i-- {
		p2 := pos + first[i]
		s.c2, _ = s.candidates(s.c2, p2)
		if len(s.c2) == 0 {
			continue
		}
		best = first[i]
		if s.lookups > s.budget {
			return best
		}
		if p2+s.c2[len(s.c2)-1] >= end {
			return best
		}
		for j := len(s.c2) - 1; j >= 0; j-- {
			var third []int
			third, _ = s.candidates(s.c3, p2+s.c2[j])
			if len(third) > 0 {
				return first[i]
			}
			if s.lookups > s.budget {
				return best
			}
		}
	}
	return best
}

// skipUnknown returns how many characters from pos on belong to text that
// is not in the dictionary: it stops at the first place where a word may
// end, another may begin and the dictionary knows a word.
func (s *segmenter) skipUnknown(pos, end int) int {
	chars := 0
	for {
		chars++
		if pos+chars >= end {
			return chars
		}
		if s.rules.canEnd(s.char(pos+chars-1)) && s.rules.canBegin(s.char(pos+chars)) {
			lens, _ := s.candidates(s.c3, pos+chars)
			if len(lens) > 0 {
				return chars
			}
		}
	}
}
