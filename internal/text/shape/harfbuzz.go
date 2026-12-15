package shape

import (
	"container/list"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"

	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// HarfBuzz shapes with the HarfBuzz library linked through cgo, with the
// same output as GoText: the font is scaled to int(size*1024), clusters are
// computed per character, runs are flagged as the beginning and end of a
// text, the five characters around a run are its context, and upright runs
// are converted to the frame of their line.
//
// The HarfBuzz faces and fonts it opens are kept in a cache bounded by
// [HarfBuzzLimits], shared by every goroutine: a HarfBuzz is safe for
// concurrent use. The zero value uses a cache shared by all zero values.
//
// A face HarfBuzz cannot open, such as a font in a container it does not
// read (a dfont), is shaped with GoText, which reads what the font loader
// accepted. Without cgo, HarfBuzz shapes with GoText.
type HarfBuzz struct{ cache *hbCache }

// HarfBuzzLimits bound the HarfBuzz faces and fonts a [HarfBuzz] keeps
// open. A face holds the font data it was opened over, and a font is a face
// at one size and point of its variation space. The least recently used are
// closed first, and the ones in use are kept. Zero values use defaults.
type HarfBuzzLimits struct {
	// Faces and FaceBytes bound the faces and the bytes of their data.
	Faces     int
	FaceBytes int64
	// Fonts and FontBytes bound the fonts and an estimate of their memory.
	Fonts     int
	FontBytes int64
}

const (
	defaultHBFaces     = 64
	defaultHBFaceBytes = 256 << 20
	defaultHBFonts     = 1024
	defaultHBFontBytes = 32 << 20
	// hbFontCost estimates the memory of a font with its caches.
	hbFontCost = 16 << 10
	// hbCoordsLimit bounds the variation coordinates kept for runs with
	// Variations.
	hbCoordsLimit = 1024
	// hbPlanCost estimates the memory of a shaping plan, which HarfBuzz
	// keeps in the face for each language, script, direction, feature set
	// and set of coordinates it shapes with. Measured plans take 1 to 2.5 KiB.
	hbPlanCost = 4 << 10
	// hbPlansPerFace bounds the plans of a face: a face with more is closed
	// and reopened, which frees them.
	hbPlansPerFace = 256
)

// NewHarfBuzz returns a HarfBuzz shaper with its own cache.
func NewHarfBuzz(limits HarfBuzzLimits) HarfBuzz {
	return HarfBuzz{cache: newHBCache(limits)}
}

var defaultHBCache = sync.OnceValue(func() *hbCache { return newHBCache(HarfBuzzLimits{}) })

func (h HarfBuzz) c() *hbCache {
	if h.cache != nil {
		return h.cache
	}
	return defaultHBCache()
}

// Shape implements Shaper.
func (h HarfBuzz) Shape(r Run) []Glyph { return h.shapeReporting(r, warnRun) }

// shapeReporting is Shape telling report of a run HarfBuzz failed on, which
// GoText then shapes.
func (h HarfBuzz) shapeReporting(r Run, report func(Run, error)) []Glyph {
	if !shapeable(&r) {
		return nil
	}
	if !harfbuzz.Available() {
		return GoText{}.Shape(r)
	}
	ctx := getHBContext()
	defer putHBContext(ctx)
	ctx.one[0] = r
	h.c().shape(ctx, ctx.one[:], ctx.oneOut[:], report)
	return ctx.oneOut[0]
}

// ShapeBatch implements BatchShaper. All the runs are shaped in one call to
// HarfBuzz, whatever their faces, sizes, variations and orientations. When
// the call fails the runs are shaped one at a time, and only the runs that
// fail are shaped by GoText, with a warning that names them.
func (h HarfBuzz) ShapeBatch(runs []Run, out [][]Glyph) {
	h.shapeBatchReporting(runs, out, warnRun)
}

func (h HarfBuzz) shapeBatchReporting(runs []Run, out [][]Glyph, report func(Run, error)) {
	out = out[:len(runs)]
	if !harfbuzz.Available() {
		for i, r := range runs {
			out[i] = GoText{}.Shape(r)
		}
		return
	}
	ctx := getHBContext()
	defer putHBContext(ctx)
	for len(runs) > 0 {
		n := batchLength(runs, maxBatchText)
		h.c().shape(ctx, runs[:n], out[:n], report)
		runs, out = runs[n:], out[n:]
	}
}

// warnRun is the report of a HarfBuzz used without a guard.
func warnRun(r Run, err error) {
	family := ""
	if r.Face != nil {
		family = r.Face.Family
	}
	logging.Warnf(nil, "Text shaping failed for font %q, the run %s falls back from HarfBuzz: %v", family, describeRun(r), err)
}

// maxBatchText bounds the UTF-8 text of the runs shaped in one call, which
// HarfBuzz takes up to 2 GiB with the languages of the runs.
const maxBatchText = 1 << 30

// batchLength returns how many of the first runs to shape in one call: at
// least one, and no more than fit in limit bytes of text with their context,
// counting 4 bytes a character.
func batchLength(runs []Run, limit int) int {
	total := 0
	for i := range runs {
		r := &runs[i]
		size := 0
		if shapeable(r) {
			size = (r.End - r.Start + 2*contextLength + 1) * utf8.UTFMax
		}
		if i > 0 && size > limit-total {
			return i
		}
		total += size
	}
	return len(runs)
}

func shapeable(r *Run) bool {
	return r.Face != nil && r.Start >= 0 && r.Start < r.End && r.End <= len(r.Text)
}

// hbContext is the scratch space of one shaping call.
type hbContext struct {
	shaper   *harfbuzz.Shaper
	glyphs   []harfbuzz.Glyph
	counts   []int
	text     []byte
	features []harfbuzz.Feature
	runs     []harfbuzz.Run
	// fonts and shaped are the fonts and runs given to HarfBuzz: those of
	// the runs that have glyphs to shape.
	fonts  []*harfbuzz.Font
	shaped []harfbuzz.Run
	meta   []hbRunMeta
	key    []byte
	// nativeCalls counts the calls into HarfBuzz, for tests.
	nativeCalls int
	coords      []int32

	one    [1]Run
	oneOut [1][]Glyph
}

// hbRunMeta tells how to read back the glyphs of a run.
type hbRunMeta struct {
	font *hbFontEntry
	// text and features locate the run in the scratch space.
	text, textEnd, features, featuresEnd int
	// start is the byte offset of the run in its text, and end that of
	// the hyphen or of the text after the run. Glyphs of clusters at end
	// or after belong to last, the cluster of the last character.
	start, end, last int
	upright, zero    bool
	// fallback is set for a run whose font HarfBuzz cannot open: GoText
	// shapes it.
	fallback bool
	// hyphen is the hyphen appended to the run, or zero.
	hyphen rune
	// glyphs and count locate the glyphs of the run in the scratch space.
	glyphs, count int
}

var hbContexts = sync.Pool{New: func() any { return new(hbContext) }}

func getHBContext() *hbContext { return hbContexts.Get().(*hbContext) }

func putHBContext(ctx *hbContext) {
	ctx.one[0] = Run{}
	ctx.oneOut[0] = nil
	clear(ctx.meta)
	ctx.meta = ctx.meta[:0]
	clear(ctx.runs)
	ctx.runs = ctx.runs[:0]
	clear(ctx.fonts)
	ctx.fonts = ctx.fonts[:0]
	clear(ctx.shaped)
	ctx.shaped = ctx.shaped[:0]
	hbContexts.Put(ctx)
}

// shape sets out[i] to the glyphs of runs[i].
func (c *hbCache) shape(ctx *hbContext, runs []Run, out [][]Glyph, report func(Run, error)) {
	if ctx.shaper == nil {
		s, err := harfbuzz.NewShaper()
		if err != nil {
			panic(fmt.Errorf("creating a HarfBuzz shaper: %w", err))
		}
		ctx.shaper = s
	}
	ctx.text = ctx.text[:0]
	ctx.features = ctx.features[:0]
	ctx.meta = ctx.meta[:0]
	defer func() {
		for i := range ctx.meta {
			if f := ctx.meta[i].font; f != nil {
				c.release(f)
				ctx.meta[i].font = nil
			}
		}
	}()

	estimate := 0
	for i := range runs {
		r := &runs[i]
		out[i] = nil
		var m hbRunMeta
		if shapeable(r) {
			m = c.prepare(ctx, r)
			estimate += m.textEnd - m.text
		}
		ctx.meta = append(ctx.meta, m)
	}

	// The runs refer to the scratch space once it is filled.
	ctx.runs = ctx.runs[:0]
	for i := range runs {
		m := &ctx.meta[i]
		if m.font == nil {
			ctx.runs = append(ctx.runs, harfbuzz.Run{})
			continue
		}
		r := &runs[i]
		hr := harfbuzz.Run{
			Text:         unsafe.String(&ctx.text[m.text], m.textEnd-m.text),
			Offset:       m.start,
			Length:       m.end - m.start,
			Direction:    harfbuzz.LTR,
			Script:       uint32(r.Script),
			Language:     hbLanguage(string(r.Lang)),
			Features:     ctx.features[m.features:m.featuresEnd:m.featuresEnd],
			Flags:        harfbuzz.BeginningOfText | harfbuzz.EndOfText,
			ClusterLevel: harfbuzz.MonotoneCharacters,
			// Shaping from top to bottom subtracts the vertical origins,
			// which the frame of the line keeps.
			VerticalOrigins: m.upright,
		}
		if m.hyphen != 0 {
			hr.Length = m.textEnd - m.text - m.start
		}
		switch {
		case m.upright:
			hr.Direction = harfbuzz.TTB
		case r.RTL:
			hr.Direction = harfbuzz.RTL
		}
		if hr.Script == 0 {
			hr.Script = uint32(detectScript(r.Text[r.Start:r.End]))
		}
		c.notePlan(ctx, m.font, &hr)
		ctx.runs = append(ctx.runs, hr)
	}

	if cap(ctx.glyphs) < estimate+8 {
		ctx.glyphs = make([]harfbuzz.Glyph, estimate+estimate/4+8)
	}
	ctx.glyphs = ctx.glyphs[:cap(ctx.glyphs)]
	if cap(ctx.counts) < len(runs) {
		ctx.counts = make([]int, len(runs))
	}
	ctx.counts = ctx.counts[:len(runs)]

	// All runs are shaped in one call, each with its font.
	ctx.fonts = ctx.fonts[:0]
	ctx.shaped = ctx.shaped[:0]
	for i := range runs {
		if f := ctx.meta[i].font; f != nil {
			ctx.fonts = append(ctx.fonts, f.font)
			ctx.shaped = append(ctx.shaped, ctx.runs[i])
		}
	}
	total := 0
	var errs []error
	if len(ctx.shaped) > 0 {
		ctx.nativeCalls++
		n, err := c.shapeEach(ctx, ctx.fonts, ctx.shaped, ctx.glyphs, ctx.counts)
		if errors.Is(err, harfbuzz.ErrShortBuffer) {
			ctx.glyphs = make([]harfbuzz.Glyph, n+n/4)
			ctx.nativeCalls++
			_, err = c.shapeEach(ctx, ctx.fonts, ctx.shaped, ctx.glyphs, ctx.counts)
		}
		if err != nil {
			// Find the runs HarfBuzz fails on: they go to GoText.
			errs = c.retryEach(ctx, runs)
		}
	}
	shaped := 0
	for i := range runs {
		m := &ctx.meta[i]
		if m.font == nil {
			continue
		}
		m.glyphs, m.count = total, ctx.counts[shaped]
		total += m.count
		shaped++
	}

	backing := make([]Glyph, total)
	for i := range runs {
		m := &ctx.meta[i]
		n := m.count
		if m.font == nil || n == 0 {
			continue
		}
		dst := backing[:n:n]
		backing = backing[n:]
		for j, g := range ctx.glyphs[m.glyphs : m.glyphs+n] {
			cluster := int(g.Cluster)
			if cluster >= m.end {
				cluster = m.last
			} else {
				cluster = max(cluster-m.start, 0)
			}
			out := Glyph{ID: g.ID, Cluster: clusterOffset(cluster)}
			switch {
			case m.zero:
			case m.upright:
				// The frame of the line: the line turned 90°
				// counterclockwise (see Glyph).
				out.XAdvance, out.YAdvance = -g.YAdvance, g.XAdvance
				out.XOffset, out.YOffset = -g.YOffset, g.XOffset
			default:
				out.XAdvance, out.YAdvance = g.XAdvance, g.YAdvance
				out.XOffset, out.YOffset = g.XOffset, g.YOffset
			}
			dst[j] = out
		}
		out[i] = dst
	}
	// The runs whose font HarfBuzz cannot open go to GoText.
	for i := range runs {
		if ctx.meta[i].fallback {
			var err error
			if errs != nil {
				err = errs[i]
			}
			out[i] = fallbackShape(runs[i], err, report)
		}
	}
}

// goTextFallback serializes the runs shaped by GoText in place of HarfBuzz:
// GoText keeps caches in the face that its callers otherwise own for the
// length of a layout, and two renderings can fall back on the same face
// at once.
var goTextFallback sync.Mutex

// fallbackShape shapes r with GoText, because HarfBuzz failed on it with err
// (nil when it cannot open the face). When GoText fails too the run is laid
// out as .notdef glyphs. Either failure is told to report, once for the run;
// without a report a GoText panic goes on.
func fallbackShape(r Run, err error, report func(Run, error)) (glyphs []Glyph) {
	goTextFallback.Lock()
	defer goTextFallback.Unlock()
	defer func() {
		if p := recover(); p != nil {
			if report == nil {
				panic(p)
			}
			if err != nil {
				err = fmt.Errorf("%w; the GoText fallback failed too: %v", err, p)
			} else {
				err = fmt.Errorf("the GoText fallback failed: %v", p)
			}
			glyphs = notdefGlyphs(r)
		}
		if err != nil && report != nil {
			report(r, err)
		}
	}()
	return goTextShape(r)
}

// goTextShape is GoText{}.Shape, replaced in tests.
var goTextShape = func(r Run) []Glyph { return GoText{}.Shape(r) }

// shapeEach calls HarfBuzz to shape runs, each with its font.
func (c *hbCache) shapeEach(ctx *hbContext, fonts []*harfbuzz.Font, runs []harfbuzz.Run, dst []harfbuzz.Glyph, counts []int) (int, error) {
	if c.shapeEachHook != nil {
		return c.shapeEachHook(ctx.shaper, fonts, runs, dst, counts)
	}
	return ctx.shaper.ShapeEach(fonts, runs, dst, counts)
}

// retryEach shapes the runs of a failed batch one by one, and marks those
// that fail, with their errors, to be shaped by GoText. It leaves in ctx the
// glyphs and counts of the others, in the order of the batch.
func (c *hbCache) retryEach(ctx *hbContext, runs []Run) (errs []error) {
	errs = make([]error, len(runs))
	pos, k := 0, 0
	for i := range runs {
		if ctx.meta[i].font == nil {
			continue
		}
		fonts, shaped, counts := ctx.fonts[k:k+1], ctx.shaped[k:k+1], ctx.counts[k:k+1]
		ctx.nativeCalls++
		n, err := c.shapeEach(ctx, fonts, shaped, ctx.glyphs[pos:], counts)
		if errors.Is(err, harfbuzz.ErrShortBuffer) {
			grown := make([]harfbuzz.Glyph, pos+n+n/4+8)
			copy(grown, ctx.glyphs[:pos])
			ctx.glyphs = grown
			ctx.nativeCalls++
			_, err = c.shapeEach(ctx, fonts, shaped, ctx.glyphs[pos:], counts)
		}
		if err != nil {
			counts[0] = 0
			ctx.meta[i].fallback = true
			errs[i] = fmt.Errorf("shaping with HarfBuzz: %w", err)
		}
		pos += counts[0]
		k++
	}
	return errs
}

// prepare writes the text and features of r to the scratch space and opens
// its font.
func (c *hbCache) prepare(ctx *hbContext, r *Run) hbRunMeta {
	face := r.Face
	units := fonts.ToUnits(r.Size)
	coords := face.GoText.Coords()
	if len(r.Variations) > 0 {
		coords = c.coordsFor(ctx, face, r.Variations)
	}
	m := hbRunMeta{
		font:    c.font(ctx, face, units, coords),
		upright: r.Orientation == Upright,
		zero:    units == 0,
	}
	if m.font == nil {
		// HarfBuzz cannot open the face: shape wraps the run for GoText.
		return hbRunMeta{fallback: true}
	}

	m.text = len(ctx.text)
	from, to := max(r.Start-contextLength, 0), min(r.End+contextLength, len(r.Text))
	for _, ch := range r.Text[from:r.Start] {
		ctx.text = utf8.AppendRune(ctx.text, ch)
	}
	m.start = len(ctx.text) - m.text
	for _, ch := range r.Text[r.Start:r.End] {
		m.last = len(ctx.text) - m.text - m.start
		ctx.text = utf8.AppendRune(ctx.text, ch)
	}
	m.end = len(ctx.text) - m.text
	if r.Hyphen {
		m.hyphen = m.font.face.hyphen
	}
	if m.hyphen != 0 {
		// As with go-text, the text after the run is no context for the
		// hyphen.
		ctx.text = utf8.AppendRune(ctx.text, m.hyphen)
	} else {
		for _, ch := range r.Text[r.End:to] {
			ctx.text = utf8.AppendRune(ctx.text, ch)
		}
	}
	m.textEnd = len(ctx.text)

	m.features = len(ctx.features)
	ctx.features = appendHBFeatures(ctx.features, face.Features)
	ctx.features = appendHBFeatures(ctx.features, r.Features)
	m.featuresEnd = len(ctx.features)
	return m
}

// appendHBFeatures converts features like fonts.HBFeatures.
func appendHBFeatures(dst []harfbuzz.Feature, features []fonts.Feature) []harfbuzz.Feature {
	for _, f := range features {
		if len(f.Tag) != 4 {
			continue
		}
		dst = append(dst, harfbuzz.Feature{
			Tag:   harfbuzz.Tag(f.Tag),
			Value: uint32(min(max(int64(f.Value), 0), math.MaxUint32)),
			End:   harfbuzz.GlobalEnd,
		})
	}
	return dst
}

// hbLanguage returns lang when HarfBuzz takes it, and otherwise the empty
// language, which has no language-specific shaping, as for an unknown
// language.
func hbLanguage(lang string) string {
	if len(lang) > 63 {
		return ""
	}
	for i := range len(lang) {
		c := lang[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			return ""
		}
	}
	return lang
}

// hbCache keeps the HarfBuzz faces and fonts of a HarfBuzz shaper.
type hbCache struct {
	limits HarfBuzzLimits
	// shapeEachHook replaces the native call, for tests.
	shapeEachHook func(*harfbuzz.Shaper, []*harfbuzz.Font, []harfbuzz.Run, []harfbuzz.Glyph, []int) (int, error)

	mu         sync.Mutex
	faces      map[string]*hbFaceEntry
	fonts      map[string]*hbFontEntry
	faceLRU    list.List
	fontLRU    list.List
	faceBytes  int64
	fontBytes  int64
	coords     map[string][]tables.Coord
	liveFaces  int
	liveFonts  int
	failedFace int
	plans      int
}

type hbFaceEntry struct {
	key   string
	face  *harfbuzz.Face
	err   error
	bytes int64
	elem  *list.Element
	fonts map[*hbFontEntry]struct{}
	// hyphen is the hyphen appended to runs with Hyphen: U+2010, or '-'
	// when the face lacks it, or zero for none. It is read from the
	// HarfBuzz face, which is safe to share, unlike the go-text one.
	hyphen rune
	// plans are the keys of the shaping plans HarfBuzz keeps in the
	// face, which bytes counts.
	plans   map[string]struct{}
	evicted bool
}

type hbFontEntry struct {
	key string
	// coords is the part of key with the coordinates of the font.
	coords  string
	font    *harfbuzz.Font
	face    *hbFaceEntry
	elem    *list.Element
	refs    int
	evicted bool
}

func newHBCache(l HarfBuzzLimits) *hbCache {
	if l.Faces <= 0 {
		l.Faces = defaultHBFaces
	}
	if l.FaceBytes <= 0 {
		l.FaceBytes = defaultHBFaceBytes
	}
	if l.Fonts <= 0 {
		l.Fonts = defaultHBFonts
	}
	if l.FontBytes <= 0 {
		l.FontBytes = defaultHBFontBytes
	}
	return &hbCache{
		limits: l,
		faces:  map[string]*hbFaceEntry{},
		fonts:  map[string]*hbFontEntry{},
		coords: map[string][]tables.Coord{},
	}
}

// faceKey identifies the font data of a face: faces with the same key
// differ only in their variation coordinates.
func faceKey(f *fonts.Face) string {
	if i := strings.IndexByte(f.ID, '@'); i >= 0 {
		return f.ID[:i]
	}
	return f.ID
}

// coordsFor returns the normalized coordinates of face at vars, which are
// those of its instance.
func (c *hbCache) coordsFor(ctx *hbContext, face *fonts.Face, vars []font.Variation) []tables.Coord {
	key := append(ctx.key[:0], face.ID...)
	key = append(key, 0)
	for _, v := range vars {
		key = binary.LittleEndian.AppendUint32(key, uint32(v.Tag))
		key = binary.LittleEndian.AppendUint32(key, math.Float32bits(v.Value))
	}
	ctx.key = key
	c.mu.Lock()
	coords, ok := c.coords[string(key)]
	c.mu.Unlock()
	if ok {
		return coords
	}
	coords = face.Instance(vars).GoText.Coords()
	c.mu.Lock()
	if len(c.coords) >= hbCoordsLimit {
		clear(c.coords)
	}
	c.coords[string(key)] = coords
	c.mu.Unlock()
	return coords
}

// font returns the font of face at units and coords, opening it when it
// is not kept, with one more reference to give back with release. It is nil
// when HarfBuzz cannot open the font.
func (c *hbCache) font(ctx *hbContext, face *fonts.Face, units int32, coords []tables.Coord) *hbFontEntry {
	fk := faceKey(face)
	key := append(ctx.key[:0], fk...)
	key = append(key, 0)
	key = binary.LittleEndian.AppendUint32(key, uint32(units))
	ctx.coords = ctx.coords[:0]
	for _, v := range coords {
		ctx.coords = append(ctx.coords, int32(v))
	}
	if !nonZero(ctx.coords) {
		ctx.coords = ctx.coords[:0]
	}
	for _, v := range ctx.coords {
		key = binary.LittleEndian.AppendUint16(key, uint16(v))
	}
	ctx.key = key

	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.fonts[string(key)]; e != nil {
		e.refs++
		c.fontLRU.MoveToFront(e.elem)
		return e
	}
	fe := c.faceLocked(fk, face)
	if fe.err != nil {
		return nil
	}
	var coords32 []int32
	if len(ctx.coords) > 0 {
		coords32 = ctx.coords
	}
	hf, err := harfbuzz.NewFont(fe.face, units, units, coords32)
	if err != nil {
		return nil
	}
	e := &hbFontEntry{key: string(key), font: hf, face: fe, refs: 1}
	e.coords = e.key[len(fk)+5:]
	e.elem = c.fontLRU.PushFront(e)
	c.fonts[e.key] = e
	fe.fonts[e] = struct{}{}
	c.fontBytes += hbFontCost
	c.liveFonts++
	for c.fontLRU.Len() > 1 && (c.fontLRU.Len() > c.limits.Fonts || c.fontBytes > c.limits.FontBytes) {
		c.evictFontLocked(c.fontLRU.Back().Value.(*hbFontEntry))
	}
	return e
}

func nonZero(coords []int32) bool {
	for _, v := range coords {
		if v != 0 {
			return true
		}
	}
	return false
}

// faceLocked returns the face entry for the font data of face, opening it
// when it is not kept. A face HarfBuzz cannot open is kept with its error.
func (c *hbCache) faceLocked(key string, face *fonts.Face) *hbFaceEntry {
	if e := c.faces[key]; e != nil {
		c.faceLRU.MoveToFront(e.elem)
		return e
	}
	e := &hbFaceEntry{key: key, fonts: map[*hbFontEntry]struct{}{}}
	if face.Index < 0 || int64(face.Index) > math.MaxUint32 {
		e.err = harfbuzz.ErrInvalidFont
	} else {
		var release func()
		if face.RawIsMapped() {
			// The face holds the mapping of the font file. HarfBuzz
			// reads the mapping until its face is destroyed, which can
			// be after the cache drops it.
			release = func() { runtime.KeepAlive(face) }
		}
		e.face, e.err = harfbuzz.NewFaceWithRelease(face.Raw, uint32(face.Index), release)
	}
	if e.err != nil {
		e.err = fmt.Errorf("opening the font %q with HarfBuzz: %w", face.Family, e.err)
		c.failedFace++
	} else {
		switch {
		case e.face.HasGlyph('‐'):
			e.hyphen = '‐'
		case e.face.HasGlyph('-'):
			e.hyphen = '-'
		}
		e.bytes = int64(len(face.Raw))
		c.faceBytes += e.bytes
		c.liveFaces++
	}
	e.elem = c.faceLRU.PushFront(e)
	c.faces[key] = e
	for c.faceLRU.Len() > 1 && (c.faceLRU.Len() > c.limits.Faces || c.faceBytes > c.limits.FaceBytes) {
		c.evictFaceLocked(c.faceLRU.Back().Value.(*hbFaceEntry))
	}
	return e
}

// evictFaceLocked closes a face and evicts its fonts, so that its data is
// no longer held.
func (c *hbCache) evictFaceLocked(e *hbFaceEntry) {
	for f := range e.fonts {
		c.evictFontLocked(f)
	}
	c.faceLRU.Remove(e.elem)
	delete(c.faces, e.key)
	e.evicted = true
	c.plans -= len(e.plans)
	if e.face != nil {
		e.face.Close()
		c.faceBytes -= e.bytes
		c.liveFaces--
	} else {
		c.failedFace--
	}
}

// evictFontLocked removes a font from the cache, and closes it unless it
// is in use; release closes it then.
func (c *hbCache) evictFontLocked(e *hbFontEntry) {
	if e.evicted {
		return
	}
	e.evicted = true
	c.fontLRU.Remove(e.elem)
	delete(c.fonts, e.key)
	delete(e.face.fonts, e)
	c.fontBytes -= hbFontCost
	if e.refs == 0 {
		e.font.Close()
		c.liveFonts--
	}
}

// notePlan counts the shaping plan HarfBuzz keeps in the face of f to shape
// r. Plans are counted in the bytes of the face, and a face with too many
// is evicted, which frees them once the runs that use it are shaped. The
// key holds everything HarfBuzz keys plans by, and may tell apart plans
// HarfBuzz shares.
func (c *hbCache) notePlan(ctx *hbContext, f *hbFontEntry, r *harfbuzz.Run) {
	key := append(ctx.key[:0], byte(r.Direction))
	key = binary.LittleEndian.AppendUint32(key, r.Script)
	key = append(key, r.Language...)
	key = append(key, 0)
	key = binary.LittleEndian.AppendUint32(key, uint32(len(r.Features)))
	for _, ft := range r.Features {
		key = binary.LittleEndian.AppendUint32(key, ft.Tag)
		key = binary.LittleEndian.AppendUint32(key, ft.Value)
		key = binary.LittleEndian.AppendUint32(key, ft.Start)
		key = binary.LittleEndian.AppendUint32(key, ft.End)
	}
	key = append(key, f.coords...)
	ctx.key = key

	c.mu.Lock()
	defer c.mu.Unlock()
	fe := f.face
	if fe.evicted {
		return
	}
	if _, ok := fe.plans[string(key)]; ok {
		return
	}
	if fe.plans == nil {
		fe.plans = map[string]struct{}{}
	}
	fe.plans[string(key)] = struct{}{}
	fe.bytes += hbPlanCost
	c.faceBytes += hbPlanCost
	c.plans++
	if len(fe.plans) > hbPlansPerFace || fe.bytes > c.limits.FaceBytes {
		c.evictFaceLocked(fe)
	}
	for c.faceLRU.Len() > 1 && c.faceBytes > c.limits.FaceBytes {
		c.evictFaceLocked(c.faceLRU.Back().Value.(*hbFaceEntry))
	}
}

// release gives back a reference returned by font.
func (c *hbCache) release(e *hbFontEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e.refs--
	if e.refs == 0 && e.evicted {
		e.font.Close()
		c.liveFonts--
	}
}

type hbCacheStats struct {
	faces, fonts, failedFaces int
	plans                     int
	liveFaces, liveFonts      int
}

func (c *hbCache) stats() hbCacheStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return hbCacheStats{
		faces: c.faceLRU.Len() - c.failedFace, fonts: c.fontLRU.Len(), failedFaces: c.failedFace,
		liveFaces: c.liveFaces, liveFonts: c.liveFonts, plans: c.plans,
	}
}
