package svg

import (
	"context"
	"errors"
	"github.com/tomasweigenast/pdfgen/internal/urls"
	"io"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/selector"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/css/validation"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// declaration is a CSS declaration with a lower-case name and a serialized
// value.
type declaration struct {
	name, value string
}

// ruleMatcher finds the declarations of the rules that match an element.
type ruleMatcher struct {
	m selector.Matcher
}

func (r *ruleMatcher) match(el *element) [][]declaration {
	matches := r.m.Match(el)
	out := make([][]declaration, len(matches))
	for i, m := range matches {
		out[i] = m.Payload.([]declaration)
	}
	return out
}

// styleRules holds the rules of the style sheets of a document, split by
// importance.
type styleRules struct {
	normal, important ruleMatcher
}

// errImport is returned for style sheets with an @import rule, which make
// the whole document fail to load.
var errImport = errors.New("@import rules are not supported in SVG style sheets")

// parseDeclarations parses the content of a style attribute or of a rule.
func parseDeclarations[T syntax.Input](input T) (normal, important []declaration) {
	for _, node := range syntax.ParseBlocksContents(input, false, false) {
		d, ok := node.(*syntax.Declaration)
		if !ok || strings.HasPrefix(d.Name, "-") {
			continue
		}
		value := strings.TrimSpace(syntax.Serialize(d.Value))
		if d.Important {
			important = append(important, declaration{d.LowerName, value})
		} else {
			normal = append(normal, declaration{d.LowerName, value})
		}
	}
	return normal, important
}

// stylesheetRules calls yield with the qualified rules of a style sheet,
// in order, until yield returns false. Rules are read lazily: an @import
// rule with a URL is an error only when it is reached, and the fonts of
// @font-face rules are added to the font configuration of env, their URLs
// resolved against url, only when they are reached.
func stylesheetRules(rules []syntax.Node, url string, env Env, yield func(*syntax.QualifiedRule) bool) error {
	for _, rule := range rules {
		switch r := rule.(type) {
		case *syntax.AtRule:
			if r.LowerAtKeyword == "import" && r.Content == nil {
				switch syntax.ParseOneComponentValue(r.Prelude, false).(type) {
				case *syntax.StringToken, *syntax.URLToken:
					return errImport
				}
			} else if r.LowerAtKeyword == "font-face" {
				addFontFace(r, url, env)
			}
		case *syntax.QualifiedRule:
			if !yield(r) {
				return nil
			}
		}
	}
	return nil
}

// parseStylesheets collects the rules of the style elements of a document.
// An invalid selector stops reading the rest of its style sheet.
func parseStylesheets(root *element, url string, env Env) (*styleRules, error) {
	rules := &styleRules{}
	var sheets [][]syntax.Node
	root.iter(func(e *element) bool {
		if e.Tag() == "{"+svgNamespace+"}style" && e.Text != "" {
			if t, ok := e.get("type"); !ok || t == "text/css" {
				sheets = append(sheets, syntax.ParseStylesheet(e.Text, true, true))
			}
		}
		return true
	})

	for _, sheet := range sheets {
		err := stylesheetRules(sheet, url, env, func(rule *syntax.QualifiedRule) bool {
			normal, important := parseDeclarations(rule.Content)
			selectors, err := selector.Compile(rule.Prelude, nil)
			if err != nil {
				logging.Warnf(env.Logger, "Failed to apply CSS rule in SVG rule: %s", err)
				return false
			}
			for _, sel := range selectors {
				if sel.PseudoElement != "" || sel.NeverMatches() {
					continue
				}
				if len(normal) > 0 {
					rules.normal.m.Add(sel, normal)
				}
				if len(important) > 0 {
					rules.important.m.Add(sel, important)
				}
			}
			return true
		})
		if err != nil {
			return nil, err
		}
	}
	return rules, nil
}

// addFontFace adds the font of an @font-face rule to the font configuration
// of env, when there is one and a fetcher to load the font.
func addFontFace(rule *syntax.AtRule, url string, env Env) {
	if env.FontConfig == nil || env.Fetcher == nil {
		return
	}
	content := syntax.ParseBlocksContents(rule.Content, false, false)
	descriptors := map[string]any{}
	for _, d := range validation.PreprocessDescriptors(env.Logger, "font-face", url, content) {
		descriptors[d.Name] = d.Value
	}
	for _, key := range []string{"src", "font-family"} {
		if _, ok := descriptors[key]; !ok {
			line, column := rule.Pos()
			logging.Warnf(env.Logger, "Missing %s descriptor in '@font-face' rule at %d:%d", key, line, column)
			return
		}
	}
	face := cascade.FontFaceRule(descriptors)
	fetch := func(url string) ([]byte, error) {
		ctx := env.Context
		if ctx == nil {
			ctx = context.Background()
		}
		resp, err := env.Fetcher.Fetch(ctx, url, nil)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		return io.ReadAll(resp.Body)
	}
	if err := env.FontConfig.AddFontFaceWith(face, fetch, urls.CacheIdentity(env.Fetcher)); err != nil {
		logging.Warnf(env.Logger, "Font-face %s cannot be loaded", logging.Repr(face.Family))
	}
}
