package fonts

import (
	"bytes"
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/fontscan"
	"github.com/tomasweigenast/pdfgen/internal/gotext/language"

	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// The installed fonts tried for a character that the requested families
// lack are ranked as fontconfig ranks them for a text layout:
//
//  1. the requested families and their strong substitutes, in list order;
//  2. the first font that supports the language of the text (fontconfig
//     gives a language score to that font only, so it comes before every
//     other substitute);
//  3. the weak substitutes, such as the fonts of a generic family, in list
//     order;
//  4. within a family, the faces closest in style, then weight, then
//     stretch.
//
// The family comes before the style and weight, so a family without a
// regular face is not passed over for a later one that has it. Installed
// fonts outside the substitution lists are left to fontscan, which ranks
// them by script.

// fallbackKey is what the ranking of fallback fonts depends on.
type fallbackKey struct {
	families string
	aspect   font.Aspect
	lang     language.LangID
}

// fallbackLanguage returns the language the fallback fonts of a character
// of the given script are ranked for: lang when it is written with the
// script, otherwise a language representative of the script, or 0 when
// there is none.
func fallbackLanguage(lang string, script language.Script) language.LangID {
	if id := lookupLanguage(lang); id != 0 && id.UseScript(script) {
		return id
	}
	return language.ScriptToLang[script]
}

// lookupLanguage returns the known language of a language tag: the tag
// itself, or failing that a variant of its primary language, such as zh-cn
// for zh. It returns 0 for unknown languages.
func lookupLanguage(tag string) language.LangID {
	if tag == "" {
		return 0
	}
	l := language.NewLanguage(tag)
	if id, ok := language.NewLangID(l); ok {
		return id
	}
	if ids := languageVariants(l.Primary()); len(ids) > 0 {
		return ids[0]
	}
	return 0
}

// languageVariants returns the known languages whose primary language is
// primary.
func languageVariants(primary language.Language) []language.LangID {
	var ids []language.LangID
	// LangSet holds 512 languages.
	for id := language.LangID(1); id < 512; id++ {
		l := id.Language()
		if l == "<invalid language>" {
			break
		}
		if l.Primary() == primary {
			ids = append(ids, id)
		}
	}
	return ids
}

// closestKey identifies a closestFace query.
type closestKey struct {
	family string
	aspect font.Aspect
}

// closestFace returns the index of the installed face of a family, given
// by its normalized name, that matches the description best, following CSS
// Fonts 4 §5.2: stretch first, then style, then weight. It returns -1 when
// the family is not installed.
func (fc *FontConfiguration) closestFace(family string, d Description) int {
	want := d.aspect()
	key := closestKey{family, want}
	if i, ok := fc.closest[key]; ok {
		return i
	}
	best := -1
	var bestStyle, bestWeight, bestStretch float64
	for i, fp := range fc.footprints {
		if fp.Family != family {
			continue
		}
		style, weight, stretch := aspectDistance(want, fp.Aspect)
		if best < 0 || cmp.Or(cmp.Compare(stretch, bestStretch), cmp.Compare(style, bestStyle), cmp.Compare(weight, bestWeight)) < 0 {
			best, bestStyle, bestWeight, bestStretch = i, style, weight, stretch
		}
	}
	fc.closest[key] = best
	return best
}

// genericFamily returns the installed family a generic family stands for:
// its first substitute that is installed, strong ones first. It returns ""
// when none is.
func (fc *FontConfiguration) genericFamily(generic string) string {
	key := font.NormalizeFamily(generic)
	if family, ok := fc.generics[key]; ok {
		return family
	}
	ranks := substitutedFamilies([]string{key}, 0)
	var family string
	best := familyRank{strong: math.MaxInt, weak: math.MaxInt}
	for _, fp := range fc.footprints {
		r, ok := ranks[fp.Family]
		if !ok || fp.Family == key {
			continue
		}
		strong, weak := math.MaxInt, math.MaxInt
		if r.strong >= 0 {
			strong = r.strong
		}
		if r.weak >= 0 {
			weak = r.weak
		}
		if cmp.Or(cmp.Compare(strong, best.strong), cmp.Compare(weak, best.weak)) < 0 {
			family, best = fp.Family, familyRank{strong: strong, weak: weak}
		}
	}
	fc.generics[key] = family
	return family
}

// fallbackCandidates returns the indices of the installed faces of the
// families substituted for d, best first.
func (fc *FontConfiguration) fallbackCandidates(d Description, lang language.LangID) []int {
	key := fallbackKey{families: strings.Join(d.Families, "\x00"), aspect: d.aspect(), lang: lang}
	if c, ok := fc.fallbacks[key]; ok {
		return c
	}

	type candidate struct {
		index                  int
		strong, weak           int
		style, weight, stretch float64
		inLanguage, promoted   bool
	}
	ranks := substitutedFamilies(d.Families, lang)
	speaks := languageMatcher(lang)
	want := key.aspect
	var cands []candidate
	for i, fp := range fc.footprints {
		r, ok := ranks[fp.Family]
		if !ok {
			continue
		}
		c := candidate{index: i, strong: math.MaxInt, weak: math.MaxInt, inLanguage: speaks(fp.Langs)}
		if r.strong >= 0 {
			c.strong = r.strong
		}
		if r.weak >= 0 {
			c.weak = r.weak
		}
		c.style, c.weight, c.stretch = aspectDistance(want, fp.Aspect)
		cands = append(cands, c)
	}

	byFamilyThenAspect := func(a, b candidate) int {
		return cmp.Or(
			cmp.Compare(a.weak, b.weak),
			cmp.Compare(a.style, b.style),
			cmp.Compare(a.weight, b.weight),
			cmp.Compare(a.stretch, b.stretch),
			cmp.Compare(a.index, b.index),
		)
	}
	best := -1
	for i, c := range cands {
		if !c.inLanguage {
			continue
		}
		if best < 0 || cmp.Or(cmp.Compare(c.strong, cands[best].strong), byFamilyThenAspect(c, cands[best])) < 0 {
			best = i
		}
	}
	if best >= 0 {
		cands[best].promoted = true
	}
	slices.SortFunc(cands, func(a, b candidate) int {
		return cmp.Or(
			cmp.Compare(a.strong, b.strong),
			-compareBool(a.promoted, b.promoted),
			byFamilyThenAspect(a, b),
		)
	})

	out := make([]int, len(cands))
	for i, c := range cands {
		out[i] = c.index
	}
	fc.fallbacks[key] = out
	return out
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// languageMatcher returns whether a set of languages supports lang, in the
// way fontconfig compares languages: a variant of the same language with
// another territory, such as zh-tw for zh-cn, is enough.
func languageMatcher(lang language.LangID) func(fontscan.LangSet) bool {
	if lang == 0 {
		return func(fontscan.LangSet) bool { return false }
	}
	ids := languageVariants(lang.Language().Primary())
	return func(set fontscan.LangSet) bool {
		return slices.ContainsFunc(ids, set.Contains)
	}
}

// aspectDistance ranks how far a face is from the wanted style, weight and
// stretch, smaller being closer, in the order of preference of the font
// matching algorithm of CSS Fonts 4 §5.2.
func aspectDistance(want, got font.Aspect) (style, weight, stretch float64) {
	want.SetDefaults()
	got.SetDefaults()
	if got.Style != want.Style {
		style = 1
	}

	w, g := float64(want.Weight), float64(got.Weight)
	const tier = 10000
	switch {
	case w >= 400 && w <= 500:
		// Weights up to 500 first, then lighter ones, then heavier ones.
		switch {
		case g >= w && g <= 500:
			weight = g - w
		case g < w:
			weight = tier + w - g
		default:
			weight = 2*tier + g - w
		}
	case w < 400:
		if g <= w {
			weight = w - g
		} else {
			weight = tier + g - w
		}
	default:
		if g >= w {
			weight = g - w
		} else {
			weight = tier + w - g
		}
	}

	s, h := float64(want.Stretch), float64(got.Stretch)
	if h == s || s <= float64(font.StretchNormal) == (h < s) {
		stretch = math.Abs(s - h)
	} else {
		stretch = tier + math.Abs(s-h)
	}
	return style, weight, stretch
}

// systemAt returns the installed face at loc, or nil when it cannot be
// read.
func (fc *FontConfiguration) systemAt(loc fontscan.Location) *Face {
	if face, ok := fc.systemSet[loc]; ok {
		return face
	}
	data, err := fc.fileData(loc.File)
	if err != nil {
		logging.Or(fc.logger()).Debug("Failed to load font", "source", loc.File, "error", err)
		return nil
	}
	loaders, err := opentype.NewLoaders(bytes.NewReader(data))
	if err != nil || int(loc.Index) >= len(loaders) {
		logging.Or(fc.logger()).Debug("Failed to load font", "source", loc.File, "index", loc.Index, "error", err)
		return nil
	}
	ld := loaders[loc.Index]
	ft, err := parseFont(ld)
	if err != nil {
		logging.Or(fc.logger()).Debug("Failed to load font", "source", loc.File, "index", loc.Index, "error", err)
		return nil
	}
	face := newFace(data, int(loc.Index), ld, ft)
	fc.systemSet[loc] = face
	return face
}
