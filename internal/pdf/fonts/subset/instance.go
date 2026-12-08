package subset

import (
	"encoding/binary"
	"fmt"
	"maps"
)

// ErrVariations is wrapped by the errors for variation data that cannot be
// instanced. The font can still be read without its variations: see
// [Parse] and [Full].
var ErrVariations = fmt.Errorf("%w: variation data", ErrUnsupported)

// variable is a font whose outlines are instanced before they are subset:
// a variable font, or a font with CFF2 outlines.
type variable struct {
	tables map[string][]byte
	axes   []axis // nil for the default instance of a static CFF2 font
	cff2   *cff2Table
	hvar   *metricsVariations
	mvar   *metricsVariations
}

// metricsVariations is an HVAR or MVAR table: an item variation store, and
// how glyphs or metrics index it.
type metricsVariations struct {
	store   *itemStore
	advance *deltaSetIndexMap // HVAR only
	records map[string][2]int // MVAR only: tag -> outer, inner
}

// newVariable returns the instancer of a font at coords, or nil when the
// outlines need no instancing: a static font, or a variable TrueType font
// read without its variations (static). A static CFF2 font is still
// converted, at its default instance.
func newVariable(tables map[string][]byte, coords []Coord, static bool) (*variable, error) {
	_, hasCFF2 := tables["CFF2"]
	_, hasFvar := tables["fvar"]
	if !hasCFF2 && (static || !hasFvar) {
		return nil, nil
	}
	v := &variable{tables: tables}
	var err error
	if hasFvar && !static {
		if v.axes, err = parseDesignSpace(tables, coords); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrVariations, err)
		}
	}
	if hasCFF2 {
		if v.cff2, err = parseCFF2(tables["CFF2"], v.axes); err != nil {
			return nil, fmt.Errorf("%w: CFF2: %v", ErrVariations, err)
		}
		if b, ok := tables["HVAR"]; ok && v.axes != nil {
			if v.hvar, err = parseHVAR(b, v.axes); err != nil {
				return nil, fmt.Errorf("%w: HVAR: %v", ErrVariations, err)
			}
		}
	} else if b, ok := tables["gvar"]; ok {
		if _, err := parseGvar(b, v.axes); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrVariations, err)
		}
	}
	if b, ok := tables["MVAR"]; ok && v.axes != nil {
		if v.mvar, err = parseMVAR(b, v.axes); err != nil {
			return nil, fmt.Errorf("%w: MVAR: %v", ErrVariations, err)
		}
	}
	return v, nil
}

// instance returns the tables of the static instance, with the outlines of
// keep, or of all glyphs with all. The outlines of the other glyphs are
// empty. The variation tables are dropped.
func (v *variable) instance(keep []uint16, all bool) (_ map[string][]byte, _ uint32, err error) {
	// Glyphs recover from what their own data breaks; this is the bound for
	// what is left, so that a broken font never stops the rendering.
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%w: %v", ErrVariations, r)
		}
	}()
	t := maps.Clone(v.tables)
	version := uint32(0x00010000)
	switch {
	case v.cff2 != nil:
		if v.hvar != nil {
			if err := v.hvar.applyAdvances(t); err != nil {
				return nil, 0, fmt.Errorf("%w: HVAR: %v", ErrVariations, err)
			}
		}
		advances, _, err := readHmtx(t["hhea"], t["hmtx"], len(v.cff2.charStrings))
		if err != nil {
			advances = nil
		}
		cid, err := v.cff2.toCID(keep, all, advances)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: CFF2: %v", ErrUnsupported, err)
		}
		glyphs := make([]uint16, len(cid.charStrings))
		for i := range glyphs {
			glyphs[i] = uint16(i)
		}
		table, err := cid.write(glyphs, Options{KeepCharStrings: true, KeepNotdef: true}, nil, len(glyphs))
		if err != nil {
			return nil, 0, fmt.Errorf("%w: CFF2: %v", ErrUnsupported, err)
		}
		delete(t, "CFF2")
		t["CFF "], version = table, tagOTTO
		if post := t["post"]; len(post) >= 32 {
			// Fonts with CFF outlines name their glyphs in the CFF table
			// (OpenType "post", version 3.0).
			post = append([]byte(nil), post[:32]...)
			binary.BigEndian.PutUint32(post, 0x00030000)
			t["post"] = post
		}
	case v.axes != nil:
		if _, ok := t["glyf"]; ok {
			if err := instanceGlyf(t, v.axes, keep, all); err != nil {
				return nil, 0, fmt.Errorf("%w: %v", ErrVariations, err)
			}
		}
	}
	if v.mvar != nil {
		v.mvar.applyMetrics(t)
	}
	for _, tag := range varTables {
		delete(t, tag)
	}
	return t, version, nil
}

func parseHVAR(b []byte, axes []axis) (*metricsVariations, error) {
	if len(b) < 20 || binary.BigEndian.Uint16(b) != 1 {
		return nil, fmt.Errorf("version")
	}
	storeAt := int(binary.BigEndian.Uint32(b[4:]))
	mapAt := int(binary.BigEndian.Uint32(b[8:]))
	if storeAt <= 0 || storeAt >= len(b) || mapAt >= len(b) {
		return nil, fmt.Errorf("offsets outside the table")
	}
	m := &metricsVariations{}
	var err error
	if m.store, err = parseItemStore(b[storeAt:], axes); err != nil {
		return nil, err
	}
	if mapAt > 0 {
		if m.advance, err = parseDeltaSetIndexMap(b[mapAt:]); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// applyAdvances moves the advance of every glyph by its rounded delta.
// Side bearings stay, as fontTools leaves them for CFF2
// fonts.
func (m *metricsVariations) applyAdvances(t map[string][]byte) error {
	n, err := glyphCountOf(t)
	if err != nil {
		return err
	}
	advances, lsbs, err := readHmtx(t["hhea"], t["hmtx"], n)
	if err != nil {
		return err
	}
	// Each delta set is interpolated once: glyphs may share one of many
	// regions, and the work is then that of the delta sets the table holds,
	// not of the glyphs times their regions.
	deltas := map[[2]int]float64{}
	var hmtx []byte
	for g := 0; g < n; g++ {
		outer, inner := m.advance.lookup(g)
		delta, ok := deltas[[2]int{outer, inner}]
		if !ok {
			delta = m.store.delta(outer, inner)
			deltas[[2]int{outer, inner}] = delta
		}
		adv := min(max(advances[g]+int(otRound(delta)), 0), 0xFFFF)
		hmtx = binary.BigEndian.AppendUint16(hmtx, uint16(adv))
		hmtx = binary.BigEndian.AppendUint16(hmtx, uint16(int16(lsbs[g])))
	}
	hhea := append([]byte(nil), t["hhea"]...)
	binary.BigEndian.PutUint16(hhea[34:], uint16(n))
	t["hmtx"], t["hhea"] = hmtx, hhea
	return nil
}

func parseMVAR(b []byte, axes []axis) (*metricsVariations, error) {
	if len(b) < 12 || binary.BigEndian.Uint16(b) != 1 {
		return nil, fmt.Errorf("version")
	}
	size := int(binary.BigEndian.Uint16(b[6:]))
	count := int(binary.BigEndian.Uint16(b[8:]))
	storeAt := int(binary.BigEndian.Uint16(b[10:]))
	if size < 8 || 12+size*count > len(b) {
		return nil, fmt.Errorf("truncated value records")
	}
	m := &metricsVariations{records: make(map[string][2]int, count)}
	if storeAt == 0 {
		return m, nil
	}
	if storeAt >= len(b) {
		return nil, fmt.Errorf("item variation store outside the table")
	}
	var err error
	if m.store, err = parseItemStore(b[storeAt:], axes); err != nil {
		return nil, err
	}
	for i := 0; i < count; i++ {
		rec := b[12+i*size:]
		m.records[string(rec[:4])] = [2]int{int(binary.BigEndian.Uint16(rec[4:])), int(binary.BigEndian.Uint16(rec[6:]))}
	}
	return m, nil
}

// mvarFields are the metrics MVAR tags move (OpenType "MVAR", "Value
// tags"): the table and the offset of each, a signed or unsigned 16-bit
// value.
var mvarFields = map[string]struct {
	table  string
	at     int
	signed bool
}{
	"hasc": {"OS/2", 68, true}, "hdsc": {"OS/2", 70, true}, "hlgp": {"OS/2", 72, true},
	"hcla": {"OS/2", 74, false}, "hcld": {"OS/2", 76, false},
	"xhgt": {"OS/2", 86, true}, "cpht": {"OS/2", 88, true},
	"sbxs": {"OS/2", 10, true}, "sbys": {"OS/2", 12, true}, "sbxo": {"OS/2", 14, true}, "sbyo": {"OS/2", 16, true},
	"spxs": {"OS/2", 18, true}, "spys": {"OS/2", 20, true}, "spxo": {"OS/2", 22, true}, "spyo": {"OS/2", 24, true},
	"strs": {"OS/2", 26, true}, "stro": {"OS/2", 28, true},
	"undo": {"post", 8, true}, "unds": {"post", 10, true},
	"hcrs": {"hhea", 18, true}, "hcrn": {"hhea", 20, true}, "hcof": {"hhea", 22, true},
}

// applyMetrics moves the metrics of OS/2, hhea and post by their rounded
// deltas. The ascender, descender and line gap of hhea follow those of OS/2
// when they were the same, as in fontTools.
func (m *metricsVariations) applyMetrics(t map[string][]byte) {
	if m.store == nil {
		return
	}
	hhea, os2 := t["hhea"], t["OS/2"]
	synced := len(hhea) >= 10 && len(os2) >= 74 && string(hhea[4:10]) == string(os2[68:74])
	copied := map[string]bool{}
	for tag, idx := range m.records {
		f, ok := mvarFields[tag]
		if !ok || len(t[f.table]) < f.at+2 {
			continue
		}
		if !copied[f.table] {
			t[f.table] = append([]byte(nil), t[f.table]...)
			copied[f.table] = true
		}
		b := t[f.table][f.at:]
		v := int(binary.BigEndian.Uint16(b))
		if f.signed {
			v = int(int16(v))
		}
		v += int(otRound(m.store.delta(idx[0], idx[1])))
		if f.signed {
			v = min(max(v, -0x8000), 0x7FFF)
		} else {
			v = min(max(v, 0), 0xFFFF)
		}
		binary.BigEndian.PutUint16(b, uint16(v))
	}
	if synced && copied["OS/2"] {
		hhea = append([]byte(nil), t["hhea"]...)
		copy(hhea[4:10], t["OS/2"][68:74])
		t["hhea"] = hhea
	}
}
