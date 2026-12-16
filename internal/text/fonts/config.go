package fonts

import (
	"bytes"
	"cmp"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
	"github.com/tomasweigenast/pdfgen/internal/gotext/fontscan"
	"github.com/tomasweigenast/pdfgen/internal/gotext/language"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/text/fontfile"
)

// Fetcher returns the content of a URL.
type Fetcher func(url string) ([]byte, error)

// ErrFontFaceUnavailable is returned by AddFontFace when none of the sources
// of a rule could be loaded.
var ErrFontFaceUnavailable = errors.New("font-face cannot be loaded")

// Option configures a FontConfiguration.
type Option func(*FontConfiguration)

// WithCacheDir sets the directory holding the index of system fonts. The
// default is the pdfgen directory inside os.UserCacheDir.
func WithCacheDir(dir string) Option {
	return func(fc *FontConfiguration) { fc.cacheDir = dir }
}

// WithoutSystemFonts disables the lookup of installed fonts, so that only
// @font-face rules provide fonts.
func WithoutSystemFonts() Option {
	return func(fc *FontConfiguration) { fc.noSystem = true }
}

// FontConfiguration holds the fonts available to a document: the installed
// fonts and the fonts declared by @font-face rules.
//
// A FontConfiguration is not safe for concurrent use: code that may use it
// while other goroutines do holds its lock (see Lock).
type FontConfiguration struct {
	cacheDir string
	noSystem bool

	// parent is the configuration that a snapshot was taken of, nil for
	// others (see Snapshot).
	parent *FontConfiguration

	// use is the lock of Lock, and order the rank of the configuration in
	// LockAll.
	use   sync.Mutex
	order uint64

	// held counts the documents laid out with the configuration that may
	// still draw with it, and generation the times Trim forgot the
	// @font-face fonts (see Hold and Generation).
	held       atomic.Int64
	generation uint64

	// log receives the messages of the rendering or writing using the
	// configuration; nil means logging.Logger.
	log atomic.Pointer[slog.Logger]

	systemOnce sync.Once
	fontMap    *fontscan.FontMap
	footprints []fontscan.Footprint

	faces map[string][]*registered
	rules map[[16]byte]bool
	// ledger counts the @font-face fonts of the current rendering.
	ledger    *ledger
	systemSet map[fontscan.Location]*Face
	instances map[string]*Face
	// resolved keeps the faces that resolve found, by description and
	// language and then by character.
	resolved map[resolveKey]*resolvedFaces
	// files pins one file revision per installed font path for all faces
	// and document snapshots, even when Trim evicts a parsed face.
	files map[string]fontData
	// fallbacks keeps the installed faces tried for characters that the
	// requested families lack (see fallbackCandidates).
	fallbacks map[fallbackKey][]int
	// generics keeps the installed family each generic family stands for.
	generics map[string]string
	// closest keeps the face closestFace picked, by family and aspect:
	// resolve asks for it for every character it has not seen yet.
	closest map[closestKey]int

	// metrics and ratios keep the measures of Strut and CharacterRatio.
	metrics map[string]Metrics
	ratios  map[string]float64
}

// registered is a face declared by an @font-face rule.
type registered struct {
	face   *Face
	rule   FontFaceRule
	aspect faceAspect
}

// NewFontConfiguration returns a configuration that has no @font-face fonts
// yet. System fonts are indexed on first use.
func NewFontConfiguration(opts ...Option) *FontConfiguration {
	fc := &FontConfiguration{
		faces:     map[string][]*registered{},
		rules:     map[[16]byte]bool{},
		ledger:    &ledger{sources: map[sourceKey]*loadedSource{}},
		systemSet: map[fontscan.Location]*Face{},
		instances: map[string]*Face{},
		resolved:  map[resolveKey]*resolvedFaces{},
		files:     map[string]fontData{},
		fallbacks: map[fallbackKey][]int{},
		generics:  map[string]string{},
		closest:   map[closestKey]int{},
		metrics:   map[string]Metrics{},
		ratios:    map[string]float64{},
		order:     configurations.Add(1),
	}
	for _, o := range opts {
		o(fc)
	}
	return fc
}

// configurations counts the configurations made, to rank them.
var configurations atomic.Uint64

// Lock gives the caller the use of the configuration until Unlock. Its
// faces cache what they measure, and the documents laid out with it keep
// styles, text layouts and SVG images whose state changes as they are
// drawn, so the goroutines that draw them at the same time, such as those
// writing the same document, take turns with the lock.
func (fc *FontConfiguration) Lock() { fc.root().use.Lock() }

// Unlock ends the use that Lock gave.
func (fc *FontConfiguration) Unlock() { fc.root().use.Unlock() }

// root returns the configuration that fc is a snapshot of, or fc.
func (fc *FontConfiguration) root() *FontConfiguration {
	if fc.parent != nil {
		return fc.parent
	}
	return fc
}

// Snapshot returns a configuration that has the @font-face fonts registered
// in fc so far, and not those registered later. It shares the lock of fc,
// its installed fonts and what it found of them. The text of an SVG image
// is laid out when the image is drawn: a snapshot taken when its document is
// laid out keeps the fonts of later documents sharing fc out of it.
func (fc *FontConfiguration) Snapshot() *FontConfiguration {
	root := fc.root()
	s := &FontConfiguration{
		cacheDir:  fc.cacheDir,
		noSystem:  fc.noSystem,
		parent:    root,
		faces:     make(map[string][]*registered, len(fc.faces)),
		rules:     maps.Clone(fc.rules),
		ledger:    root.ledger,
		systemSet: fc.systemSet,
		instances: fc.instances,
		resolved:  map[resolveKey]*resolvedFaces{},
		files:     fc.files,
		fallbacks: fc.fallbacks,
		generics:  fc.generics,
		closest:   fc.closest,
		metrics:   map[string]Metrics{},
		ratios:    map[string]float64{},
		order:     root.order,
	}
	for family, faces := range fc.faces {
		s.faces[family] = slices.Clone(faces)
	}
	return s
}

// LockAll locks each distinct configuration of fcs, ignoring nil ones, and
// returns the function that unlocks them. Configurations are always locked
// in the same order, so that goroutines locking overlapping sets do not wait
// for each other forever.
func LockAll(fcs []*FontConfiguration) (unlock func()) {
	fcs = slices.DeleteFunc(slices.Clone(fcs), func(fc *FontConfiguration) bool { return fc == nil })
	for i, fc := range fcs {
		fcs[i] = fc.root()
	}
	slices.SortFunc(fcs, func(a, b *FontConfiguration) int { return cmp.Compare(a.order, b.order) })
	fcs = slices.Compact(fcs)
	for _, fc := range fcs {
		fc.Lock()
	}
	return func() {
		for _, fc := range slices.Backward(fcs) {
			fc.Unlock()
		}
	}
}

type debugLogger struct{ l *slog.Logger }

func (d debugLogger) Printf(format string, args ...any) {
	logging.Debugf(d.l, format, args...)
}

// system indexes the installed fonts once. It returns nil when there are
// none or when the index cannot be built, which is logged.
func (fc *FontConfiguration) system() *fontscan.FontMap {
	fc.systemOnce.Do(func() {
		if fc.parent != nil {
			fc.fontMap = fc.parent.system()
			fc.footprints = fc.parent.footprints
			return
		}
		if fc.noSystem {
			return
		}
		dir := fc.cacheDirectory()
		fm := fontscan.NewFontMap(debugLogger{fc.logger()})
		fm.SetSystemFontLoader(fc.loadSystemForScan)
		if err := fm.UseSystemFonts(dir); err != nil {
			logging.Warnf(fc.logger(), "No system fonts available: %v", err)
			return
		}
		fp, err := fontscan.SystemFonts(debugLogger{fc.logger()}, dir)
		if err != nil {
			logging.Warnf(fc.logger(), "No system fonts available: %v", err)
			return
		}
		fc.fontMap, fc.footprints = fm, fp
	})
	return fc.fontMap
}

// cacheDirectory returns the directory to keep the index of system fonts
// in: the configured one, else the pdfgen directory of the user cache, else
// one in the temporary directory. The index fails as a whole when it cannot
// be written, and only once per process, so a directory that cannot be
// written is passed over for the next one, with a warning.
func (fc *FontConfiguration) cacheDirectory() string {
	var dirs []string
	if fc.cacheDir != "" {
		dirs = append(dirs, fc.cacheDir)
	}
	if base, err := os.UserCacheDir(); err == nil {
		dirs = append(dirs, filepath.Join(base, "pdfgen"))
	}
	dirs = append(dirs, filepath.Join(os.TempDir(), "pdfgen"))
	for _, dir := range dirs {
		err := writable(dir)
		if err == nil {
			return dir
		}
		logging.Warnf(fc.logger(), "Cannot keep the font index in %q: %v", dir, err)
	}
	return dirs[0]
}

// writable reports whether files can be created in dir, creating it if
// needed.
func writable(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "probe-*")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}

// SetLogger sends the messages of the configuration to l, or to
// logging.Logger when l is nil. Each rendering and writing sets the logger
// of its options before using the configuration, which they never share
// with another one running at the same time.
func (fc *FontConfiguration) SetLogger(l *slog.Logger) { fc.log.Store(l) }

// Logger returns the logger set with SetLogger, nil for logging.Logger. It
// is read at each call, so that a configuration reused by another rendering
// follows its logger.
func (fc *FontConfiguration) Logger() *slog.Logger { return fc.logger() }

// logger returns the logger set with SetLogger.
func (fc *FontConfiguration) logger() *slog.Logger {
	if l := fc.log.Load(); l != nil || fc.parent == nil {
		return l
	}
	return fc.parent.logger()
}

// AddFontFace registers the font of an @font-face rule. The sources are tried
// in order and the first one that loads is used. It returns an error wrapping
// ErrFontFaceUnavailable when none does.
func (fc *FontConfiguration) AddFontFace(rule FontFaceRule, fetch Fetcher) error {
	return fc.AddFontFaceWith(rule, fetch, nil)
}

// AddFontFaceWith works like AddFontFace. fetcherID is the identity of the
// fetcher behind fetch (see urls.CacheIdentity): the rules of a rendering
// whose sources are the same URL loaded by the same fetcher, or the same
// installed font, share the data, loaded and decompressed once. A nil
// fetcherID shares nothing loaded through fetch.
func (fc *FontConfiguration) AddFontFaceWith(rule FontFaceRule, fetch Fetcher, fetcherID any) error {
	digest := md5.Sum(fmt.Appendf(nil, "%+v", rule))
	if fc.rules[digest] {
		return nil
	}
	l := fc.ledger
	if l.rules >= maxDocumentFontRules {
		fc.overBudget(fmt.Sprintf("more than %d @font-face rules", maxDocumentFontRules))
		return fmt.Errorf("%w: %q: %w", ErrFontFaceUnavailable, rule.Family, errFontBudget)
	}
	for _, src := range rule.Src {
		if src.Value == "" {
			continue
		}
		loaded := fc.source(src, fetch, fetcherID)
		if loaded.err != nil {
			logging.Or(fc.logger()).Debug("Failed to load font", "source", src.Value, "error", loaded.err)
			continue
		}
		face := loaded.ruleFace()
		l.rules++
		// Each rule embeds its own font, named after its family, even when
		// several rules share a file.
		face.ID += "#" + hex.EncodeToString(digest[:6])
		fc.register(face, rule)
		fc.rules[digest] = true
		return nil
	}
	return fmt.Errorf("%w: %q", ErrFontFaceUnavailable, rule.Family)
}

func (fc *FontConfiguration) load(src Source, fetch Fetcher) ([]byte, error) {
	if src.Kind == SourceLocal {
		return fc.loadLocal(src.Value)
	}
	if fetch == nil {
		return nil, errors.New("no fetcher")
	}
	return fetch(src.Value)
}

func (fc *FontConfiguration) register(face *Face, rule FontFaceRule) {
	face.Features = rule.features()
	face.Family = rule.Family

	own := face.GoText.Font.Describe().Aspect
	a := faceAspect{style: "normal", weight: int(own.Weight), stretch: own.Stretch}
	if own.Style == font.StyleItalic {
		a.style = "italic"
	}
	if rule.Weight != 0 {
		a.weight = rule.Weight
	}
	if rule.Style != "" {
		a.style = rule.Style
	}
	if rule.Stretch != "" {
		a.stretch = stretchOf(rule.Stretch)
	}
	key := font.NormalizeFamily(rule.Family)
	fc.faces[key] = append(fc.faces[key], &registered{face: face, rule: rule, aspect: a})

	// A new face can take over the family of measures and characters
	// already resolved.
	clear(fc.resolved)
	clear(fc.metrics)
	clear(fc.ratios)
}

// loadLocal returns the data of an installed font whose full name or
// PostScript name is name, compared without regard to case.
func (fc *FontConfiguration) loadLocal(name string) ([]byte, error) {
	if fc.system() == nil {
		return nil, errors.New("no system fonts")
	}
	want := strings.ToLower(name)
	squashed := squash(want)
	for _, fp := range fc.footprints {
		// Full names start with the family and PostScript names with the
		// family without its spaces, so other families can be skipped
		// without opening their file.
		if !strings.HasPrefix(squashed, squash(fp.Family)) {
			continue
		}
		if data := localFontBytes(fp.Location, want); data != nil {
			return data, nil
		}
	}
	return nil, fmt.Errorf("no local font named %q", name)
}

func localFontBytes(loc fontscan.Location, want string) []byte {
	file, err := fontfile.Open(loc.File)
	if err != nil {
		return nil
	}
	defer file.Release()
	data := file.Bytes()
	loaders, err := opentype.NewLoaders(bytes.NewReader(data))
	if err != nil || int(loc.Index) >= len(loaders) {
		return nil
	}
	raw, err := loaders[loc.Index].RawTable(opentype.MustNewTag("name"))
	if err != nil {
		return nil
	}
	names, _, err := tables.ParseName(raw)
	if err != nil {
		return nil
	}
	const fullName, postscriptName = tables.NameID(4), tables.NameID(6)
	if strings.ToLower(names.Name(fullName)) == want || strings.ToLower(names.Name(postscriptName)) == want {
		// The @font-face rule owns its bytes like a fetched font.
		return bytes.Clone(data)
	}
	return nil
}

func squash(s string) string {
	return strings.NewReplacer(" ", "", "-", "", "\t", "").Replace(strings.ToLower(s))
}

// Query returns the face to draw the character r with: the face of the
// first family of the description that has a glyph for it, with the
// variations of the description applied. Families declared by @font-face
// take precedence over installed fonts of the same name. When no family has
// the character, installed fonts are searched for one that does, and
// failing that the face of the first family is returned.
//
// It returns nil only when there are no fonts at all.
func (fc *FontConfiguration) Query(d Description, lang string, r rune) *Face {
	base := fc.resolve(d, lang, r)
	if base == nil {
		return nil
	}
	return fc.instance(base, d)
}

// resolveKey is what resolve depends on besides the character.
type resolveKey struct {
	families             string
	weight               int
	style, stretch, lang string
}

// resolvedFaces keeps the faces found for the characters of one description
// and language. The characters below lowRunes, the common ones, are kept in
// an array, as a map lookup per character is costly while itemizing.
type resolvedFaces struct {
	low   [lowRunes]*Face
	known [lowRunes]bool
	other map[rune]*Face
	n     int
}

const lowRunes = 256

func (f *resolvedFaces) get(r rune) (*Face, bool) {
	if uint32(r) < lowRunes {
		return f.low[r], f.known[r]
	}
	face, ok := f.other[r]
	return face, ok
}

func (f *resolvedFaces) put(r rune, face *Face) {
	f.n++
	if uint32(r) < lowRunes {
		f.low[r], f.known[r] = face, true
		return
	}
	if f.other == nil {
		f.other = map[rune]*Face{}
	}
	f.other[r] = face
}

// Resolver looks up faces for one description and language.
type Resolver struct {
	config      *FontConfiguration
	description Description
	lang        string
	faces       *resolvedFaces
}

// Resolver returns a cached lookup with the same results as Query. Create
// a new resolver after adding a font face or trimming the configuration.
func (fc *FontConfiguration) Resolver(d Description, lang string) Resolver {
	key := resolveKey{
		families: strings.Join(d.Families, "\x00"),
		weight:   d.Weight, style: d.Style, stretch: d.Stretch, lang: lang,
	}
	faces := fc.resolved[key]
	if faces == nil {
		faces = &resolvedFaces{}
		fc.resolved[key] = faces
	}
	return Resolver{config: fc, description: d, lang: lang, faces: faces}
}

// Face returns the face for r, with the description's variations applied.
func (res Resolver) Face(r rune) *Face {
	base, ok := res.faces.get(r)
	if !ok {
		base = res.config.resolve(res.description, res.lang, r)
		res.faces.put(r, base)
	}
	if base == nil {
		return nil
	}
	return res.config.instance(base, res.description)
}

func (fc *FontConfiguration) instance(base *Face, d Description) *Face {
	if !base.IsVariable() {
		return base
	}
	vars := base.VariationsFor(d.weight(), d.Style, d.Size, d.Variations)
	key := base.ID + variationsKey(vars)
	if inst, ok := fc.instances[key]; ok {
		return inst
	}
	// Each instance is embedded on its own: a rendering makes a bounded
	// number of them.
	if inst := fc.closestInstance(base, key, vars); inst != nil {
		return inst
	}
	inst := base.Instance(vars)
	fc.instances[key] = inst
	fc.madeInstance(base, inst)
	return inst
}

func (fc *FontConfiguration) resolve(d Description, lang string, r rune) *Face {
	var primary *Face
	for _, family := range d.Families {
		if face := fc.registeredFace(family, d, r); face != nil {
			if face.HasGlyph(r) {
				return face
			}
			if primary == nil {
				primary = face
			}
			continue
		}
		if face := fc.systemFace(family, d, r); face != nil {
			if face.HasGlyph(r) {
				return face
			}
			if primary == nil {
				primary = face
			}
		}
	}
	if face := fc.fallback(d, lang, r); face != nil && (primary == nil || face.HasGlyph(r)) {
		return face
	}
	return primary
}

// registeredFace returns the @font-face face of a family that matches the
// description and whose unicode-range includes r.
func (fc *FontConfiguration) registeredFace(family string, d Description, r rune) *Face {
	var candidates []*registered
	for _, c := range fc.faces[font.NormalizeFamily(family)] {
		if c.rule.covers(r) {
			candidates = append(candidates, c)
		}
	}
	if c := bestMatch(candidates, d); c != nil {
		return c.face
	}
	return nil
}

var genericFamilies = map[string]bool{
	"serif": true, "sans-serif": true, "monospace": true, "cursive": true,
	"fantasy": true, "system-ui": true,
}

// systemFace returns the installed face of a family that best matches the
// description, when it has a glyph for r. A named family must match
// exactly, while a generic family stands for the first of its substitutes
// that is installed, or failing that whatever the system maps it to.
func (fc *FontConfiguration) systemFace(family string, d Description, r rune) *Face {
	fm := fc.system()
	if fm == nil {
		return nil
	}
	if genericFamilies[strings.ToLower(family)] {
		concrete := fc.genericFamily(family)
		if concrete == "" {
			fm.SetQuery(fontscan.Query{Families: []string{family}, Aspect: d.aspect()})
			fm.SetScript(language.LookupScript(r))
			if gt := fm.ResolveFace(r); gt != nil {
				return fc.systemAt(fm.FontLocation(gt.Font))
			}
			return nil
		}
		family = concrete
	}
	// The face is picked from the index rather than resolved by the font
	// map, which loads a fallback font of its own for a character the
	// family lacks.
	i := fc.closestFace(font.NormalizeFamily(family), d)
	if i < 0 || !fc.footprints[i].Runes.Contains(r) {
		return nil
	}
	return fc.systemAt(fc.footprints[i].Location)
}

// fallback searches the installed fonts for any face with a glyph for r:
// first the substitutes of the families of the description, ranked as
// fontconfig ranks them, then the fonts fontscan finds for the script of r.
// Only the face chosen is loaded.
func (fc *FontConfiguration) fallback(d Description, lang string, r rune) *Face {
	fm := fc.system()
	if fm == nil {
		return nil
	}
	script := language.LookupScript(r)
	for _, i := range fc.fallbackCandidates(d, fallbackLanguage(lang, script)) {
		if fp := &fc.footprints[i]; fp.Runes.Contains(r) {
			if face := fc.systemAt(fp.Location); face != nil && face.HasGlyph(r) {
				return face
			}
		}
	}
	fm.SetQuery(fontscan.Query{Families: d.Families, Aspect: d.aspect()})
	fm.SetScript(script)
	gt := fm.ResolveFace(r)
	if gt != nil && lang != "" && script == language.Han {
		if _, ok := gt.NominalGlyph(r); !ok {
			if id, ok := language.NewLangID(language.NewLanguage(lang)); ok {
				if byLang := fm.ResolveFaceForLang(id); byLang != nil {
					gt = byLang
				}
			}
		}
	}
	if gt == nil {
		return nil
	}
	// The scanner can still have a face cached after Trim evicts our face.
	// Reopen it from the retained file snapshot on a cache miss.
	return fc.systemAt(fm.FontLocation(gt.Font))
}

// loadSystemForScan keeps font selection, shaping and embedding on the same
// snapshot, including when the scanner resolves a fallback by script.
func (fc *FontConfiguration) loadSystemForScan(loc fontscan.Location) (*font.Face, error) {
	face, err := fc.loadSystem(loc)
	if err != nil {
		return nil, err
	}
	return face.GoText, nil
}

// fileData returns the mapped snapshot of an installed font.
func (fc *FontConfiguration) fileData(path string) (fontData, error) {
	if data, ok := fc.files[path]; ok {
		return data, nil
	}
	data, err := openFontData(path)
	if err != nil {
		return fontData{}, err
	}
	fc.files[path] = data
	return data, nil
}

func (fc *FontConfiguration) loadSystem(loc fontscan.Location) (*Face, error) {
	if face := fc.systemSet[loc]; face != nil {
		return face, nil
	}
	data, err := fc.fileData(loc.File)
	if err != nil {
		return nil, err
	}
	index := int(loc.Index)
	ld, err := loadFace(data.raw, index)
	if err != nil {
		return nil, err
	}
	ft, err := parseFont(ld)
	if err != nil {
		return nil, err
	}
	face := newFace(data, index, ld, ft)
	fc.systemSet[loc] = face
	return face, nil
}
