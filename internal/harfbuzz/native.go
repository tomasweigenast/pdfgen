//go:build cgo

package harfbuzz

/*
#cgo CXXFLAGS: -std=c++17 -O2 -g0 -DNDEBUG -fno-exceptions -fno-rtti -I${SRCDIR} -I${SRCDIR}/hb/src
#cgo linux LDFLAGS: -Wl,--as-needed
#cgo linux windows LDFLAGS: -static-libgcc
#cgo noescape pdf_hb_shape
#cgo nocallback pdf_hb_shape
#cgo noescape pdf_hb_add_v_origins
#cgo nocallback pdf_hb_add_v_origins
#include "bridge.h"
*/
import "C"

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"sync"
	"unicode/utf8"
	"unsafe"
)

// Available reports whether the native implementation is present.
func Available() bool { return true }

// managed ties cleanup to the shared handle, including when a Go wrapper is
// copied. The state passed to the cleanup must never reference the handle.
type managed[T any] struct {
	state   *T
	cleanup runtime.Cleanup
}

func manage[T any](state *T, close func(*T)) *managed[T] {
	h := &managed[T]{state: state}
	h.cleanup = runtime.AddCleanup(h, close, state)
	return h
}

func (h *managed[T]) close(closeState func(*T)) {
	h.cleanup.Stop()
	closeState(h.state)
	runtime.KeepAlive(h)
}

// Face is an immutable SFNT face. Fonts created from the face continue to
// work after its Close.
type Face struct{ handle *managed[faceState] }

type faceState struct {
	mu           sync.RWMutex
	ptr          *C.hb_face_t
	pin          runtime.Pinner
	release      func()
	refs         int
	closed       bool
	upem, glyphs uint32
	axes         uint32
}

// NewFace opens a face without copying the font. Keep data immutable until
// the face and every font created from it are closed. When data is backed by
// a mapping, use NewFaceWithRelease to tie its lifetime to the native face.
func NewFace(data []byte, index uint32) (*Face, error) {
	return NewFaceWithRelease(data, index, nil)
}

// NewFaceWithRelease works like NewFace and takes ownership of one reference
// to the backing storage on success. It calls release once when the face
// and every font created from it are closed. On failure the caller retains
// ownership. A release triggered by cleanup can run on a background goroutine.
func NewFaceWithRelease(data []byte, index uint32, release func()) (*Face, error) {
	if !validSFNT(data, index) {
		return nil, ErrInvalidFont
	}
	s := new(faceState)
	// Pinner pins Go memory and accepts pointers to non-Go memory as well.
	s.pin.Pin(unsafe.SliceData(data))
	s.ptr = C.pdf_hb_face_create((*C.char)(unsafe.Pointer(unsafe.SliceData(data))), C.uint32_t(len(data)), C.uint32_t(index))
	if s.ptr == nil {
		s.pin.Unpin()
		return nil, ErrNative
	}
	s.upem = uint32(C.hb_face_get_upem(s.ptr))
	s.glyphs = uint32(C.hb_face_get_glyph_count(s.ptr))
	if s.glyphs == 0 {
		C.hb_face_destroy(s.ptr)
		s.pin.Unpin()
		return nil, ErrInvalidFont
	}
	s.axes = uint32(C.hb_ot_var_get_axis_count(s.ptr))
	s.refs = 1
	s.release = release
	return &Face{handle: manage(s, closeFace)}, nil
}

// Upem returns the face's units per em, or zero for an uninitialized face.
func (f *Face) Upem() uint32 {
	if f == nil || f.handle == nil {
		return 0
	}
	return f.handle.state.upem
}

// GlyphCount returns the number of glyph IDs in the face.
func (f *Face) GlyphCount() uint32 {
	if f == nil || f.handle == nil {
		return 0
	}
	return f.handle.state.glyphs
}

// AxisCount returns the number of variation axes in the face.
func (f *Face) AxisCount() uint32 {
	if f == nil || f.handle == nil {
		return 0
	}
	return f.handle.state.axes
}

// HasGlyph reports whether the face's cmap maps r to a glyph. It is false
// for a closed face.
func (f *Face) HasGlyph(r rune) bool {
	if f == nil || f.handle == nil || r < 0 || r > utf8.MaxRune {
		return false
	}
	defer runtime.KeepAlive(f.handle)
	s := f.handle.state
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed || s.ptr == nil {
		return false
	}
	return C.pdf_hb_face_has_glyph(s.ptr, C.uint32_t(r)) != 0
}

// Close releases the face's reference to its backing font. It is idempotent.
func (f *Face) Close() {
	if f != nil && f.handle != nil {
		f.handle.close(closeFace)
	}
}

func closeFace(s *faceState) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.mu.Unlock()
	s.releaseRef()
}

func (s *faceState) releaseRef() {
	s.mu.Lock()
	s.refs--
	if s.refs != 0 {
		s.mu.Unlock()
		return
	}
	C.hb_face_destroy(s.ptr)
	s.ptr = nil
	s.pin.Unpin()
	release := s.release
	s.release = nil
	s.mu.Unlock()
	if release != nil {
		release()
	}
}

// Font is an immutable scaled instance of a Face.
type Font struct{ handle *managed[fontState] }

type fontState struct {
	mu   sync.RWMutex
	ptr  *C.hb_font_t
	face *faceState
}

// NewFont opens an instance. A scale of zero uses the face's units per em
// on that axis. Coordinates are normalized 2.14 values in fvar axis order,
// with avar already applied. Supply one per axis, or nil for the default.
func NewFont(face *Face, xScale, yScale int32, coords []int32) (*Font, error) {
	if face == nil || face.handle == nil {
		return nil, ErrClosed
	}
	defer runtime.KeepAlive(face.handle)
	f := face.handle.state
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil, ErrClosed
	}
	if len(coords) != 0 && len(coords) != int(f.axes) {
		return nil, ErrInvalidInput
	}
	for _, coord := range coords {
		if coord < -16384 || coord > 16384 {
			return nil, ErrInvalidInput
		}
	}
	if xScale == 0 {
		xScale = int32(f.upem)
	}
	if yScale == 0 {
		yScale = int32(f.upem)
	}
	ptr := C.pdf_hb_font_create(f.ptr, C.int32_t(xScale), C.int32_t(yScale),
		(*C.int32_t)(unsafe.Pointer(unsafe.SliceData(coords))), C.uint32_t(len(coords)))
	if ptr == nil {
		return nil, ErrNative
	}
	f.refs++
	return &Font{handle: manage(&fontState{ptr: ptr, face: f}, closeFont)}, nil
}

// Close releases the font. It is safe to call concurrently with Shape.
func (f *Font) Close() {
	if f != nil && f.handle != nil {
		f.handle.close(closeFont)
	}
}

func closeFont(s *fontState) {
	s.mu.Lock()
	if s.ptr == nil {
		s.mu.Unlock()
		return
	}
	C.hb_font_destroy(s.ptr)
	s.ptr = nil
	face := s.face
	s.face = nil
	s.mu.Unlock()
	face.releaseRef()
}

// Shaper reuses a native buffer and Go staging storage across batches.
type Shaper struct{ handle *managed[shaperState] }

type shaperState struct {
	ptr      *C.hb_buffer_t
	runs     []C.pdf_hb_run
	fonts    []*C.hb_font_t
	locked   []*fontState
	data     []byte
	features []C.hb_feature_t
}

// NewShaper creates a shaping context for one worker.
func NewShaper() (*Shaper, error) {
	ptr := C.pdf_hb_buffer_create()
	if ptr == nil {
		return nil, ErrNative
	}
	return &Shaper{handle: manage(&shaperState{ptr: ptr}, closeShaper)}, nil
}

// Close releases the context and its scratch storage. It is idempotent.
func (s *Shaper) Close() {
	if s != nil && s.handle != nil {
		s.handle.close(closeShaper)
	}
}

func closeShaper(state *shaperState) {
	if state.ptr != nil {
		C.hb_buffer_destroy(state.ptr)
		*state = shaperState{}
	}
}

// Shape writes one font's batch into dst, concatenating glyphs in run order.
// counts must have one slot per run. Shape returns the total glyph count and
// fills counts even on ErrShortBuffer. In that case grow dst to the returned
// length and retry. Glyph contents are only valid on success. Scratch storage
// grows as needed and can be reused without Go allocations on later calls.
func (s *Shaper) Shape(font *Font, runs []Run, dst []Glyph, counts []int) (int, error) {
	if font == nil || font.handle == nil {
		return 0, ErrClosed
	}
	return s.shape(font, nil, true, runs, dst, counts)
}

// ShapeEach works like Shape, and shapes runs[i] with fonts[i], all in one
// native call.
func (s *Shaper) ShapeEach(fonts []*Font, runs []Run, dst []Glyph, counts []int) (int, error) {
	if len(fonts) != len(runs) {
		return 0, ErrInvalidInput
	}
	for _, font := range fonts {
		if font == nil || font.handle == nil {
			return 0, ErrClosed
		}
	}
	return s.shape(nil, fonts, false, runs, dst, counts)
}

// shape shapes runs[i] with font when single is set, or with fonts[i].
func (s *Shaper) shape(font *Font, fonts []*Font, single bool, runs []Run, dst []Glyph, counts []int) (int, error) {
	if s == nil || s.handle == nil {
		return 0, ErrClosed
	}
	defer runtime.KeepAlive(s.handle)
	defer runtime.KeepAlive(font)
	defer runtime.KeepAlive(fonts)
	state := s.handle.state
	if state.ptr == nil {
		return 0, ErrClosed
	}
	if len(counts) < len(runs) || len(runs) > math.MaxInt32 || len(dst) > math.MaxInt32 {
		return 0, ErrInvalidInput
	}

	// Each font is read-locked once, in address order, so that two batches
	// never wait on each other behind a pending Close.
	state.fonts = slices.Grow(state.fonts[:0], len(runs))[:len(runs)]
	state.locked = state.locked[:0]
	if single {
		state.locked = append(state.locked, font.handle.state)
	} else {
		for _, f := range fonts {
			state.locked = append(state.locked, f.handle.state)
		}
		slices.SortFunc(state.locked, func(a, b *fontState) int {
			return cmp.Compare(uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)))
		})
		state.locked = slices.Compact(state.locked)
	}
	for _, f := range state.locked {
		f.mu.RLock()
	}
	defer func() {
		for _, f := range state.locked {
			f.mu.RUnlock()
		}
		clear(state.locked)
		clear(state.fonts)
	}()
	for _, f := range state.locked {
		if f.ptr == nil {
			return 0, ErrClosed
		}
	}
	for i := range runs {
		if single {
			state.fonts[i] = font.handle.state.ptr
		} else {
			state.fonts[i] = fonts[i].handle.state.ptr
		}
	}

	state.runs = slices.Grow(state.runs[:0], len(runs))[:len(runs)]
	state.data = state.data[:0]
	state.features = state.features[:0]
	var previous string
	var textOffset int
	for i := range runs {
		run := &runs[i]
		if !validRun(run) {
			return 0, ErrInvalidInput
		}
		// Adjacent items often point at the same paragraph.
		if run.Text != previous {
			if len(run.Text) > math.MaxInt32-len(state.data) {
				return 0, ErrInvalidInput
			}
			textOffset = len(state.data)
			state.data = append(state.data, run.Text...)
			previous = run.Text
		}
		languageOffset := len(state.data)
		if len(run.Language) > math.MaxInt32-languageOffset ||
			len(run.Features) > math.MaxInt32-len(state.features) {
			return 0, ErrInvalidInput
		}
		state.data = append(state.data, run.Language...)
		featureOffset := len(state.features)
		for _, feature := range run.Features {
			if feature.Start > feature.End {
				return 0, ErrInvalidInput
			}
			state.features = append(state.features, C.hb_feature_t{
				tag: C.hb_tag_t(feature.Tag), value: C.uint32_t(feature.Value),
				start: C.uint(feature.Start), end: C.uint(feature.End),
			})
		}
		state.runs[i] = C.pdf_hb_run{
			text: C.uint32_t(textOffset), text_len: C.uint32_t(len(run.Text)),
			offset: C.uint32_t(run.Offset), len: C.uint32_t(run.Length),
			language: C.uint32_t(languageOffset), language_len: C.uint32_t(len(run.Language)),
			features: C.uint32_t(featureOffset), feature_count: C.uint32_t(len(run.Features)),
			direction: C.uint32_t(run.Direction), script: C.uint32_t(run.Script),
			flags: C.uint32_t(run.Flags), cluster_level: C.uint32_t(run.ClusterLevel),
		}
		if run.VerticalOrigins {
			state.runs[i].v_origins = 1
		}
	}

	n := int(C.pdf_hb_shape(unsafe.SliceData(state.fonts), state.ptr,
		(*C.char)(unsafe.Pointer(unsafe.SliceData(state.data))), unsafe.SliceData(state.features),
		unsafe.SliceData(state.runs), C.uint32_t(len(runs)),
		(*C.pdf_hb_glyph)(unsafe.Pointer(unsafe.SliceData(dst))), C.uint32_t(len(dst))))
	if n < 0 {
		return 0, ErrNative
	}
	for i := range state.runs {
		counts[i] = int(state.runs[i].count)
	}
	if n > len(dst) {
		return n, ErrShortBuffer
	}
	return n, nil
}

// AddVerticalOrigins adds the top-to-bottom origin of each glyph, at the
// font's scale and coordinates, to its offsets. Shaping in the TTB or BTT
// direction subtracts that origin, so the offsets that remain are only the
// font's own adjustments. Glyph IDs outside the face get HarfBuzz's empty
// metrics.
func (f *Font) AddVerticalOrigins(glyphs []Glyph) error {
	if f == nil || f.handle == nil {
		return ErrClosed
	}
	defer runtime.KeepAlive(f.handle)
	s := f.handle.state
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.ptr == nil {
		return ErrClosed
	}
	if len(glyphs) > math.MaxInt32 {
		return ErrInvalidInput
	}
	if len(glyphs) == 0 {
		return nil
	}
	C.pdf_hb_add_v_origins(s.ptr, (*C.pdf_hb_glyph)(unsafe.Pointer(unsafe.SliceData(glyphs))), C.uint32_t(len(glyphs)))
	return nil
}

func validRun(run *Run) bool {
	const flags = BeginningOfText | EndOfText | PreserveDefaultIgnorables |
		RemoveDefaultIgnorables | NoDottedCircle | ProduceUnsafeToConcat
	const ignorableFlags = PreserveDefaultIgnorables | RemoveDefaultIgnorables
	if run.Offset < 0 || run.Offset > len(run.Text) || run.Length < 0 ||
		run.Length > len(run.Text)-run.Offset || run.Direction < LTR || run.Direction > BTT ||
		run.ClusterLevel > Graphemes || run.Flags & ^flags != 0 || run.Flags&ignorableFlags == ignorableFlags ||
		len(run.Language) > 63 {
		return false
	}
	end := run.Offset + run.Length
	if run.Offset > 0 && run.Offset < len(run.Text) && !utf8.RuneStart(run.Text[run.Offset]) ||
		end > 0 && end < len(run.Text) && !utf8.RuneStart(run.Text[end]) {
		return false
	}
	for i := range len(run.Language) {
		c := run.Language[i]
		valid := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-'
		if !valid {
			return false
		}
	}
	return true
}

// Subset owns a native blob containing one standalone SFNT.
type Subset struct{ handle *managed[subsetState] }

type subsetState struct {
	mu  sync.RWMutex
	ptr *C.hb_blob_t
}

// NewSubset retains the requested glyph IDs in the supplied order, with
// .notdef at zero. HarfBuzz appends any glyphs needed for closure. With
// RetainGIDs the original IDs determine order. Duplicate IDs are invalid.
func NewSubset(face *Face, glyphs []uint32, flags SubsetFlags) (*Subset, error) {
	return newSubset(face, glyphs, flags, false, nil)
}

// NewSubsetInstance works like NewSubset and also instances a variable face:
// every axis is pinned to its default, then each of axes to its value, so
// that the result is a static font without variation tables. Values are
// clamped to the axis range, and axes the face does not have are ignored.
// Values must be finite.
func NewSubsetInstance(face *Face, glyphs []uint32, flags SubsetFlags, axes []AxisValue) (*Subset, error) {
	return newSubset(face, glyphs, flags, true, axes)
}

func newSubset(face *Face, glyphs []uint32, flags SubsetFlags, instance bool, axes []AxisValue) (*Subset, error) {
	if face == nil || face.handle == nil {
		return nil, ErrClosed
	}
	defer runtime.KeepAlive(face.handle)
	f := face.handle.state
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.closed {
		return nil, ErrClosed
	}
	const validFlags = KeepHinting | DropLayout | RetainGIDs | DesubroutinizeCFF | KeepNotdefOutline
	if flags & ^validFlags != 0 || len(glyphs) > int(f.glyphs) || len(axes) > math.MaxUint16 {
		return nil, ErrInvalidInput
	}
	seen := make([]bool, f.glyphs)
	for _, id := range glyphs {
		if id >= f.glyphs || seen[id] {
			return nil, ErrInvalidInput
		}
		seen[id] = true
	}
	tags := make([]uint32, len(axes))
	values := make([]float32, len(axes))
	for i, a := range axes {
		v := float64(a.Value)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, ErrInvalidInput
		}
		tags[i], values[i] = a.Tag, a.Value
	}
	var pin C.int
	if instance {
		pin = 1
	}

	ptr := C.pdf_hb_subset(f.ptr, (*C.uint32_t)(unsafe.Pointer(unsafe.SliceData(glyphs))),
		C.uint32_t(len(glyphs)), C.uint32_t(flags), pin,
		(*C.uint32_t)(unsafe.Pointer(unsafe.SliceData(tags))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(values))), C.uint32_t(len(axes)))
	if ptr == nil {
		return nil, ErrNative
	}
	return &Subset{handle: manage(&subsetState{ptr: ptr}, closeSubset)}, nil
}

// Bytes copies the subset to Go memory. The copy remains valid after Close.
func (s *Subset) Bytes() ([]byte, error) {
	if s == nil || s.handle == nil {
		return nil, ErrClosed
	}
	defer runtime.KeepAlive(s.handle)
	state := s.handle.state
	state.mu.RLock()
	defer state.mu.RUnlock()
	if state.ptr == nil {
		return nil, ErrClosed
	}
	var size C.uint
	data := C.hb_blob_get_data(state.ptr, &size)
	if data == nil || size == 0 || size > math.MaxInt32 {
		return nil, ErrNative
	}
	return C.GoBytes(unsafe.Pointer(data), C.int(size)), nil
}

// Close releases the native subset. It is idempotent.
func (s *Subset) Close() {
	if s != nil && s.handle != nil {
		s.handle.close(closeSubset)
	}
}

func closeSubset(s *subsetState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ptr != nil {
		C.hb_blob_destroy(s.ptr)
		s.ptr = nil
	}
}
