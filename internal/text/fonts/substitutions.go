package fonts

import (
	"slices"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/language"
)

//go:generate go run gen_substitutions.go

// The family substitutions of familySubstitution reproduce the aliases of
// the default fontconfig configuration: each rule tests the family list of
// a query and inserts substitute families in it. A family is strong when it
// ranks before the language of the text, as the requested families do, and
// weak when it ranks after it, as the generic fallbacks do.

func init() {
	for i := range familySubstitution {
		s := &familySubstitution[i]
		s.test = s.test.normalize()
		for j, f := range s.additionalFamilies {
			s.additionalFamilies[j] = font.NormalizeFamily(f)
		}
	}
}

type weightedFamily struct {
	family string
	strong bool
}

type familyList []weightedFamily

func (fl familyList) indexEqual(family string) int {
	return slices.IndexFunc(fl, func(f weightedFamily) bool { return f.family == family })
}

func (fl familyList) indexContaining(family string) int {
	return slices.IndexFunc(fl, func(f weightedFamily) bool { return strings.Contains(f.family, family) })
}

type substitutionOp uint8

const (
	opAppend substitutionOp = iota
	opAppendLast
	opPrepend
	opPrependFirst
	opReplace
)

// substitutionTest reports the index of the family a rule applies to, or
// -1 when it does not apply.
type substitutionTest interface {
	test(list familyList, lang language.LangID) int
	normalize() substitutionTest
}

// familyEquals applies to the family with this name.
type familyEquals string

func (f familyEquals) test(list familyList, _ language.LangID) int {
	return list.indexEqual(string(f))
}

func (f familyEquals) normalize() substitutionTest {
	return familyEquals(font.NormalizeFamily(string(f)))
}

// familyContains applies to the first family whose name contains this one.
type familyContains string

func (f familyContains) test(list familyList, _ language.LangID) int {
	return list.indexContaining(string(f))
}

func (f familyContains) normalize() substitutionTest {
	return familyContains(font.NormalizeFamily(string(f)))
}

// noGenericFamily applies when the list has no serif, sans-serif or
// monospace family.
type noGenericFamily struct{}

func (noGenericFamily) test(list familyList, _ language.LangID) int {
	if len(list) == 0 {
		return -1
	}
	for _, f := range list {
		switch f.family {
		case "serif", "sans-serif", "monospace":
			return -1
		}
	}
	return 0
}

func (noGenericFamily) normalize() substitutionTest { return noGenericFamily{} }

// langAndFamilyEqual applies to the family with this name when the text is
// in this language.
type langAndFamilyEqual struct {
	lang   language.LangID
	family string
}

func (t langAndFamilyEqual) test(list familyList, lang language.LangID) int {
	if t.lang != lang {
		return -1
	}
	return list.indexEqual(t.family)
}

func (t langAndFamilyEqual) normalize() substitutionTest {
	t.family = font.NormalizeFamily(t.family)
	return t
}

// langEqualsAndNoFamily applies when the text is in this language and no
// family has this name.
type langEqualsAndNoFamily struct {
	lang   language.LangID
	family string
}

func (t langEqualsAndNoFamily) test(list familyList, lang language.LangID) int {
	if t.lang != lang || list.indexEqual(t.family) >= 0 {
		return -1
	}
	return 0
}

func (t langEqualsAndNoFamily) normalize() substitutionTest {
	t.family = font.NormalizeFamily(t.family)
	return t
}

type substitution struct {
	test               substitutionTest
	additionalFamilies []string
	op                 substitutionOp
	// importance is 's' for strong families, 'w' for weak ones and 'e'
	// for the binding of the family the rule applies to.
	importance byte
}

func (fl familyList) apply(s substitution, lang language.LangID) familyList {
	at := s.test.test(fl, lang)
	if at < 0 {
		return fl
	}
	strong := s.importance == 's' || s.importance == 'e' && fl[at].strong
	added := make(familyList, len(s.additionalFamilies))
	for i, f := range s.additionalFamilies {
		added[i] = weightedFamily{family: f, strong: strong}
	}
	switch s.op {
	case opAppend:
		return slices.Insert(fl, at+1, added...)
	case opAppendLast:
		return append(fl, added...)
	case opPrepend:
		return slices.Insert(fl, at, added...)
	case opPrependFirst:
		return slices.Insert(fl, 0, added...)
	case opReplace:
		return slices.Replace(fl, at, at+1, added...)
	}
	return fl
}

// familyRank is the position of a family in the substituted list, among the
// strong and among the weak entries, or -1 when it has no such entry.
type familyRank struct {
	strong, weak int
}

// substitutedFamilies applies the substitution rules to the families of a
// query for a text in lang, and returns the rank of each resulting family.
func substitutedFamilies(families []string, lang language.LangID) map[string]familyRank {
	fl := make(familyList, len(families))
	for i, f := range families {
		fl[i] = weightedFamily{family: font.NormalizeFamily(f), strong: true}
	}
	for _, s := range familySubstitution {
		fl = fl.apply(s, lang)
	}
	ranks := make(map[string]familyRank, len(fl))
	for i, f := range fl {
		r, ok := ranks[f.family]
		if !ok {
			r = familyRank{strong: -1, weak: -1}
		}
		if f.strong && r.strong < 0 {
			r.strong = i
		} else if !f.strong && r.weak < 0 {
			r.weak = i
		}
		ranks[f.family] = r
	}
	return ranks
}
