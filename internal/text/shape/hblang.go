package shape

import (
	"math"
	"strings"
	"sync"
)

// HarfBuzz interns every language string it is given in a list that is never
// freed, so the languages passed to it are reduced to what it uses and their
// number is bounded.
//
// HarfBuzz picks the OpenType language system of a run from the primary
// language of its tag, the extended language, a few script, region and
// variant subtags, and an explicit "x-hbot" private-use tag. Fonts with an
// AAT "ltag" table match the language, script and region of a run. Every
// other subtag is replaced by a placeholder, so tags that select the same
// language system share a string.
//
// Once the languages with script and region reach their limit, a tag is
// reduced to the subtags OpenType uses. Once those reach theirs, a
// two-letter language keeps only the subtags that select a language system
// (so zh-Hant-TW stays traditional Chinese), and past a last limit a bare
// two-letter language is always passed, so a flood of regions or
// private-use tags does not take the ordinary languages away.

const (
	// hbMaxLanguages bounds the distinct languages with script and region,
	// and hbMaxReducedLanguages those reduced to the OpenType subtags, in the
	// life of the process. Past them a language is shaped as "und".
	hbMaxLanguages        = 4096
	hbMaxReducedLanguages = 4096
	// hbMaxSystemLanguages bounds the two-letter languages kept with the
	// subtags that select a language system once both tiers are full.
	hbMaxSystemLanguages = 1024
)

// hbSignificantSubtags are the subtags, after the primary language, that
// change the language system HarfBuzz selects.
var hbSignificantSubtags = map[string]bool{
	"hant": true, "hans": true, "hk": true, "mo": true, "md": true,
	"th": true, "tw": true, "latg": true,
	"fonnapa": true, "polyton": true, "arevmda": true, "provenc": true,
	"fonipa": true, "fonupa": true, "geok": true, "syre": true,
	"syrj": true, "syrn": true,
}

// hbWholeTags are the tags HarfBuzz matches as a whole.
var hbWholeTags = map[string]bool{
	"art-lojban": true, "i-navajo": true, "i-hak": true, "i-lux": true,
	"no-bok": true, "no-nyn": true, "zh-min-nan": true, "zh-min": true,
}

// hbLanguageSet is the set of languages passed to HarfBuzz.
type hbLanguageSet struct {
	mu                    sync.Mutex
	full, reduced, system map[string]struct{}
}

var hbLanguages hbLanguageSet

// hbLanguage returns the language to pass to HarfBuzz for lang: the empty
// language, which has no language-specific shaping, when HarfBuzz does not
// take it, and "und" when the limits on languages are reached.
func hbLanguage(lang string) string {
	return hbLanguages.pick(lang, hbMaxLanguages, hbMaxReducedLanguages)
}

func (s *hbLanguageSet) pick(lang string, fullLimit, reducedLimit int) string {
	full := hbCanonicalLanguage(lang, true)
	if full == "" || full == "und" {
		return full
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.admit(&s.full, full, fullLimit) {
		return full
	}
	reduced := hbCanonicalLanguage(lang, false)
	if reduced == "und" {
		return reduced
	}
	if s.admit(&s.reduced, reduced, reducedLimit) {
		return reduced
	}
	primary, rest, _ := strings.Cut(reduced, "-")
	if len(primary) != 2 {
		return "und"
	}
	if system := hbSystemLanguage(primary, rest); system != primary && s.admit(&s.system, system, hbMaxSystemLanguages) {
		return system
	}
	// Two-letter languages are at most 26*26 and never refused.
	s.admit(&s.reduced, primary, math.MaxInt)
	return primary
}

// hbSystemLanguage returns primary followed by the subtags of rest that
// select a language system, in their order.
func hbSystemLanguage(primary, rest string) string {
	out := primary
	for sub := range strings.SplitSeq(rest, "-") {
		if hbSignificantSubtags[sub] {
			out += "-" + sub
		}
	}
	return out
}

func (s *hbLanguageSet) admit(set *map[string]struct{}, lang string, limit int) bool {
	if _, ok := (*set)[lang]; ok {
		return true
	}
	if len(*set) >= limit {
		return false
	}
	if *set == nil {
		*set = map[string]struct{}{}
	}
	(*set)[lang] = struct{}{}
	return true
}

// hbCanonicalLanguage returns lang in lower case with the subtags HarfBuzz
// ignores replaced, or "" when HarfBuzz does not take lang. Without
// scriptRegion, the script and region subtags and the private use are
// dropped, and so are the other subtags AAT fonts may match.
func hbCanonicalLanguage(lang string, scriptRegion bool) string {
	if lang == "" || len(lang) > 63 {
		return ""
	}
	for i := range len(lang) {
		c := lang[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			return ""
		}
	}
	lang = strings.ToLower(lang)
	if hbWholeTags[lang] {
		return lang
	}
	subs := strings.Split(lang, "-")
	// The language ends at the first singleton, which is not the last
	// subtag, and a private-use section starts at the first "x" singleton.
	limit, private := len(subs), -1
	if subs[0] == "x" {
		limit, private = 0, 0
	}
	for i := 1; i < len(subs)-1; i++ {
		if len(subs[i]) != 1 {
			continue
		}
		limit = min(limit, i)
		if subs[i] == "x" {
			private = i
			break
		}
	}
	var out []string
	if limit > 0 {
		primary := subs[0]
		extlang := limit > 1 && len(lang) >= 6 && len(subs[1]) == 3 && isAlpha(subs[1])
		if len(primary) < 2 || len(primary) > 3 {
			if !extlang {
				primary = "und"
			}
		}
		out = append(out, primary)
		for i := 1; i < limit; i++ {
			switch {
			case i == 1 && extlang, hbSignificantSubtags[subs[i]]:
				out = append(out, subs[i])
			case scriptRegion && isScriptOrRegion(subs, i, extlang):
				out = append(out, subs[i])
			default:
				out = append(out, "00")
			}
		}
	} else {
		out = append(out, "und")
	}
	if private >= 0 && scriptRegion {
		var tags []string
		for i := private + 1; i < len(subs); i++ {
			if strings.HasPrefix(subs[i], "hbot") || strings.HasPrefix(subs[i], "hbsc") {
				tags = append(tags, subs[i:]...)
				break
			}
		}
		if tags != nil {
			out = append(out, "x")
			out = append(out, tags...)
		}
	}
	for len(out) > 1 && out[len(out)-1] == "00" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "-")
}

func isAlpha(s string) bool {
	for i := range len(s) {
		if !(s[i] >= 'a' && s[i] <= 'z') {
			return false
		}
	}
	return true
}

// isScriptOrRegion reports whether subs[i] is the script or the region of a
// tag, in the positions of BCP 47: after the language and extended language,
// a script of four letters, then a region of two letters or three digits.
func isScriptOrRegion(subs []string, i int, extlang bool) bool {
	next := 1
	if extlang {
		next = 2
	}
	if i < next {
		return false
	}
	if i == next && len(subs[i]) == 4 && isAlpha(subs[i]) {
		return true
	}
	if len(subs[next]) == 4 && isAlpha(subs[next]) {
		next++
	}
	if i != next {
		return false
	}
	s := subs[i]
	return len(s) == 2 && isAlpha(s) || len(s) == 3 && s[0] >= '0' && s[0] <= '9' &&
		s[1] >= '0' && s[1] <= '9' && s[2] >= '0' && s[2] <= '9'
}
