package layout

import (
	"cmp"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

// Limits that keep the layout of a grid bounded when a document asks for
// more than any page can show.
const (
	// maxGridTracks is the number of rows, and of columns, that the grid
	// may have past each of its ends: up to maxGridTracks before the first
	// line and up to maxGridTracks after the explicit tracks, so that a grid
	// has at most twice as many tracks along an axis. Items placed past
	// them are cut.
	maxGridTracks = 10000
	// maxPlacementWork bounds the probes of the placement algorithm, each one
	// counted with the cells and the items it compares to. Dense packing of
	// many items into one column is cubic, and a span of a named line that
	// never resolves would otherwise make no progress.
	maxPlacementWork = 5_000_000
)

// placementBudget counts the work of the placement algorithm and tells when it
// is spent. Items that are not placed by then are not laid out.
type placementBudget struct {
	left   int
	logger *slog.Logger
	warned bool
}

// spend takes n units of work, and reports false once the budget is gone.
func (b *placementBudget) spend(n int) bool {
	b.left -= n
	if b.left >= 0 {
		return true
	}
	if !b.warned {
		b.warned = true
		logging.Warnf(b.logger, "The grid has too many items to place; the rest are not laid out")
	}
	return false
}

// gridLine is a line of a grid item as grid-row-start and its siblings give
// it (CSS Grid 1 §8.3), or as placement builds it. A zero number and an empty
// ident are absent.
type gridLine struct {
	auto, span bool
	number     int
	ident      string
}

func gridLineOf(l props.GridLine) gridLine {
	return gridLine{auto: l.Auto, span: l.Span, number: l.N, ident: l.Ident}
}

// numberLine is the line with the given 1-based number.
func numberLine(n int) gridLine { return gridLine{number: n} }

// gridLinesOf returns the start and the end lines of an item along the rows
// or along the columns.
func gridLinesOf(style *computed.Style, row bool) (start, end gridLine) {
	if row {
		return gridLineOf(style.GridRowStart()), gridLineOf(style.GridRowEnd())
	}
	return gridLineOf(style.GridColumnStart()), gridLineOf(style.GridColumnEnd())
}

// spanOf returns the number of tracks that a span line asks for (CSS Grid 1
// §8.3).
func spanOf(line gridLine) int {
	if line.span {
		return orOne(line.number)
	}
	return 1
}

// orOne returns n, or 1 when n is absent.
func orOne(n int) int {
	if n == 0 {
		return 1
	}
	return n
}

// resolvedLine is a line placed among the lines of its axis. coord is the
// 0-based index of the line, and it is only set when the line is not a span.
type resolvedLine struct {
	span     bool
	number   int
	ident    string
	coord    int
	hasCoord bool
}

// resolveLine finds the line that a grid line refers to among lines, the
// names of each line of an axis (CSS Grid 1 §8.3, §8.4).
func resolveLine(line gridLine, lines [][]string, side string) resolvedLine {
	span, number, ident := line.span, line.number, line.ident
	coord := 0
	if ident != "" && !span && number == 0 {
		found := -1
		for c, names := range lines {
			if slices.Contains(names, ident+"-"+side) {
				found = c
				break
			}
		}
		if found >= 0 {
			coord = found
		} else {
			number = 1
		}
	}
	if number != 0 && !span {
		switch {
		case ident == "" && number > 0:
			coord = number - 1
		case ident == "":
			// A negative number counts the lines from the end, and the lines
			// before the first one are implicit.
			coord = len(lines) + number
		default:
			// The line is the nth one with the name, and a negative number
			// counts the lines from the end.
			step := 1
			if number < 0 {
				step = -1
			}
			n := len(lines)
			view := func(c int) []string {
				if step == 1 {
					return lines[c]
				}
				return lines[n-1-c]
			}
			left := absInt(number)
			c := 0
			for ; c < n; c++ {
				if slices.Contains(view(c), ident) {
					left--
					if left == 0 {
						break
					}
				}
			}
			if left != 0 {
				// Without enough lines of the name, every implicit line past
				// the explicit ones has it (CSS Grid 1 §8.3).
				c = n - 1 + left
			}
			coord = c
			if step == -1 {
				coord = n - 1 - coord
			}
		}
	}
	if span {
		return resolvedLine{span: true, number: number, ident: ident}
	}
	return resolvedLine{number: number, ident: ident, coord: coord, hasCoord: true}
}

// placeLines places an item along one axis from its start and end lines,
// and returns the 0-based index of its first track and its size in tracks
// (CSS Grid 1 §8.3, §8.4). It reports false when both lines are auto or
// spans, which leaves the item to auto placement.
func placeLines(start, end gridLine, lines [][]string) (coord, size int, ok bool) {
	if (start.auto || start.span) && (end.auto || end.span) {
		return 0, 0, false
	}
	var spanIdent string
	var hasCoord bool
	size = 1
	if !start.auto {
		s := resolveLine(start, lines, "start")
		if s.span {
			size = orOne(s.number)
			spanIdent = s.ident
		}
		coord, hasCoord = s.coord, s.hasCoord
	}
	if !end.auto {
		e := resolveLine(end, lines, "end")
		switch {
		case e.span:
			size = orOne(e.number)
			spanNumber := size
			spanIdent = e.ident
			if spanIdent != "" {
				size = namedLineAfter(lines, coord, spanIdent, spanNumber) - coord
			}
		case hasCoord:
			size = e.coord - coord
		}
		if !hasCoord {
			if spanIdent == "" {
				coord = e.coord - size
			} else {
				// The span starts at the nth line before the end line that has
				// the name, n being the count of the start span.
				coord = namedLineBefore(lines, e.coord, spanIdent, size)
			}
			size = e.coord - coord
		}
	}
	if size < 0 {
		size = -size
		coord -= size
	}
	if size == 0 {
		size = 1
	}
	return coord, size, true
}

// namedLineAfter returns the index of the nth line after the line at index
// from that has the name. Without enough of them, every implicit line after
// the explicit ones has the name (CSS Grid 1 §8.3).
func namedLineAfter(lines [][]string, from int, name string, n int) int {
	for c := max(from+1, 0); c < len(lines); c++ {
		if slices.Contains(lines[c], name) {
			n--
			if n == 0 {
				return c
			}
		}
	}
	return max(from, len(lines)-1) + n
}

// namedLineBefore returns the index of the nth line before the line at index
// from that has the name. Without enough of them, every implicit line before
// the explicit ones has the name (CSS Grid 1 §8.3).
func namedLineBefore(lines [][]string, from int, name string, n int) int {
	for c := min(from, len(lines)) - 1; c >= 0; c-- {
		if slices.Contains(lines[c], name) {
			n--
			if n == 0 {
				return c
			}
		}
	}
	return min(from, 0) - n
}

// placeAdvance places an item along an axis for the cursor of auto
// placement, which is at the line from (CSS Grid 1 §8.5). An auto start line
// is the line after the cursor, and a span starts after the cursor too.
func placeAdvance(start, end gridLine, from int, lines [][]string) (coord, size int) {
	if start.auto {
		coord, size, _ = placeLines(numberLine(from+1), end, lines)
		return coord, size
	}
	coord, size, _ = placeLines(start, numberLine(from+1+spanOf(start)), lines)
	return coord, size
}

// gridPlacement is the placement of an item: its column and row, and its size
// in columns and rows. Coordinates are 0-based, and they can be negative for
// implicit tracks before the explicit grid.
type gridPlacement struct {
	x, y, width, height int
}

// rectOf returns the placement of an item from its position and size along
// the first axis and along the second one.
func rectOf(firstRow bool, first, second, firstSize, secondSize int) gridPlacement {
	if firstRow {
		return gridPlacement{x: second, y: first, width: secondSize, height: firstSize}
	}
	return gridPlacement{x: first, y: second, width: firstSize, height: secondSize}
}

// secondPlacement places an item along the second axis, once it has its
// position along the first one (CSS Grid 1 §8.5, step 2). Its tracks must not
// hold the items placed before it, unless dense packing lets it go back to the
// first free tracks.
func secondPlacement(firstCoord, firstSize int, firstRow bool, start, end gridLine, tracks [][]string,
	placed *gridPlacements, dense bool, budget *placementBudget) (coord, size int, ok bool) {
	if !budget.spend(len(placed.order) + 1) {
		return 0, 0, false
	}
	occupied := map[int]bool{}
	placed.each(func(_ int, p gridPlacement) {
		pos, extent := p.x, p.width
		from, to := p.y, p.y+p.height
		if firstRow {
			pos, extent = p.y, p.height
			from, to = p.x, p.x+p.width
		}
		if !intersects(pos, extent, firstCoord, firstSize) {
			return
		}
		for t := from; t < to; t++ {
			occupied[t] = true
		}
	})
	if dense {
		maxTrack := 0
		if len(occupied) != 0 {
			maxTrack = maxKey(occupied)
		}
		for track := 0; track <= maxTrack+1; track++ {
			if !budget.spend(1) {
				return 0, 0, false
			}
			if occupied[track] {
				continue
			}
			var c, s int
			var placeOK bool
			if start.auto {
				c, s, placeOK = placeLines(numberLine(track+1), end, tracks)
			} else {
				c, s, placeOK = placeLines(start, numberLine(track+1+spanOf(start)), tracks)
			}
			if !placeOK {
				return 0, 0, false
			}
			free := true
			for t := c; t < c+s; t++ {
				if occupied[t] {
					free = false
					break
				}
			}
			if free {
				return c, s, true
			}
		}
		return 0, 0, false
	}
	// Sparse packing starts after the last occupied track.
	track := 1
	if len(occupied) != 0 {
		track = maxKey(occupied) + 1
	}
	if start.auto {
		return placeLines(numberLine(track+1), end, tracks)
	}
	for endTrack := track + 1; ; endTrack++ {
		if !budget.spend(1) {
			return 0, 0, false
		}
		c, s, placeOK := placeLines(start, numberLine(endTrack+1), tracks)
		if !placeOK {
			return 0, 0, false
		}
		if c >= track {
			return c, s, true
		}
	}
}

// maxKey returns the largest track of a set of occupied tracks.
func maxKey(tracks map[int]bool) int {
	largest := math.MinInt
	for t := range tracks {
		largest = max(largest, t)
	}
	return largest
}

func intersects(pos1, size1, pos2, size2 int) bool {
	return pos1 < pos2+size2 && pos2 < pos1+size1
}

// gridPlacements holds the placement of each child of a grid by its index
// among the children, and the order in which the children were placed.
type gridPlacements struct {
	slots []*gridPlacement
	order []int

	// cells and large index the placements for overlaps, once indexed is
	// set: the cells of the placements of at most maxIndexedCells cells, and
	// the indexes of the larger ones.
	cells   map[[2]int]struct{}
	large   []int
	indexed bool
}

// maxIndexedCells is the area of the largest placement indexed by its cells.
// Items of a grid cover a few cells, so that looking for a free area costs
// the cells it covers and not the items placed before it.
const maxIndexedCells = 256

func newGridPlacements(count int) *gridPlacements {
	return &gridPlacements{slots: make([]*gridPlacement, count)}
}

func (p *gridPlacements) set(index int, placement gridPlacement) {
	if p.slots[index] != nil {
		// The cells of the previous placement stay in the index: build it
		// again when it is needed.
		p.indexed = false
	} else {
		p.order = append(p.order, index)
	}
	p.slots[index] = &placement
	if p.indexed {
		p.add(index)
	}
}

// add indexes the placement of a child.
func (p *gridPlacements) add(index int) {
	q := p.slots[index]
	if q.width*q.height > maxIndexedCells {
		p.large = append(p.large, index)
		return
	}
	for x := q.x; x < q.x+q.width; x++ {
		for y := q.y; y < q.y+q.height; y++ {
			p.cells[[2]int{x, y}] = struct{}{}
		}
	}
}

func (p *gridPlacements) has(index int) bool { return p.slots[index] != nil }

// each calls fn for each placed child, in the order they were placed.
func (p *gridPlacements) each(fn func(index int, placement gridPlacement)) {
	for _, index := range p.order {
		fn(index, *p.slots[index])
	}
}

// clip keeps the placements inside the tracks from x1 to x2 and from y1 to y2.
// An item that is partly outside is cut to them, and one that is wholly outside
// is removed.
func (p *gridPlacements) clip(x1, x2, y1, y2 int) {
	kept := p.order[:0]
	for _, index := range p.order {
		q := p.slots[index]
		left, right := max(q.x, x1), min(q.x+q.width, x2)
		top, bottom := max(q.y, y1), min(q.y+q.height, y2)
		if left >= right || top >= bottom {
			p.slots[index] = nil
			continue
		}
		if left != q.x || right != q.x+q.width || top != q.y || bottom != q.y+q.height {
			*q = gridPlacement{x: left, y: top, width: right - left, height: bottom - top}
		}
		kept = append(kept, index)
	}
	p.order = kept
	p.indexed = false
}

// shift moves every placement by dx columns and dy rows.
func (p *gridPlacements) shift(dx, dy int) {
	for _, index := range p.order {
		p.slots[index].x += dx
		p.slots[index].y += dy
	}
	p.indexed = false
}

// outOfFlowGridChild reports whether a child of a grid container is out of
// flow, and so not a grid item (CSS Grid 1 §9.2).
func outOfFlowGridChild(child boxes.Box) bool {
	b := child.Base()
	return b.IsAbsolutelyPositioned() || b.IsRunning() || b.IsFootnote() || b.IsNote()
}

// removeTracks moves the placements back over the removed tracks, whose
// coordinates are in order and which no placement spans.
func (p *gridPlacements) removeTracks(removed []int, horizontal bool) {
	for _, index := range p.order {
		q := p.slots[index]
		coord := &q.x
		if !horizontal {
			coord = &q.y
		}
		before, _ := slices.BinarySearch(removed, *coord)
		*coord -= before
	}
	p.indexed = false
}

// overlaps reports whether a rectangle overlaps a placed item. It charges
// the budget with the cells and items it compares, and reports false in ok
// once the budget is spent.
func (p *gridPlacements) overlaps(rect gridPlacement, budget *placementBudget) (overlap, ok bool) {
	if rect.width <= 0 || rect.height <= 0 {
		return false, budget.spend(1)
	}
	if rect.width*rect.height > maxIndexedCells {
		if !budget.spend(len(p.order) + 1) {
			return false, false
		}
		for _, index := range p.order {
			if q := p.slots[index]; intersectsRect(rect, *q) {
				return true, true
			}
		}
		return false, true
	}
	if !p.indexed {
		p.cells = make(map[[2]int]struct{}, len(p.order))
		p.large = p.large[:0]
		for _, index := range p.order {
			p.add(index)
		}
		p.indexed = true
	}
	if !budget.spend(rect.width*rect.height + len(p.large)) {
		return false, false
	}
	for x := rect.x; x < rect.x+rect.width; x++ {
		for y := rect.y; y < rect.y+rect.height; y++ {
			if _, found := p.cells[[2]int{x, y}]; found {
				return true, true
			}
		}
	}
	for _, index := range p.large {
		if intersectsRect(rect, *p.slots[index]) {
			return true, true
		}
	}
	return false, true
}

// intersectsRect reports whether two placements share a cell.
func intersectsRect(a, b gridPlacement) bool {
	return intersects(a.x, a.width, b.x, b.width) && intersects(a.y, a.height, b.y, b.height)
}

// gridTracks is an axis of the grid: the names of its lines and the sizes of
// its tracks between them. There is always one more list of names than
// sizes.
type gridTracks struct {
	lines [][]string
	sizes []props.TrackSize
	// steps counts the template items that were expanded, which bounds
	// repetitions that add no tracks.
	steps  int
	capped bool
	// autoCount is the number of repetitions of the auto repeat() of the
	// template.
	autoCount int
	// fitStart and fitEnd are the indexes of the first track of an auto-fit
	// repeat and of the track after its last one, when fit is set.
	fitStart, fitEnd int
	fit              bool
}

// addNames adds the names of a line after the last track (CSS Grid 1 §7.2).
func (t *gridTracks) addNames(names []string) {
	if len(t.lines) == len(t.sizes)+1 {
		last := len(t.lines) - 1
		t.lines[last] = append(t.lines[last], names...)
		return
	}
	t.lines = append(t.lines, slices.Clone(names))
}

// addTrack adds a track after the names of the line before it.
func (t *gridTracks) addTrack(size props.TrackSize) {
	if len(t.lines) == len(t.sizes) {
		t.lines = append(t.lines, nil)
	}
	t.sizes = append(t.sizes, size)
}

// addItem adds a names or track item of a template, and expands repeat()
// (CSS Grid 1 §7.2.3). An auto repeat is expanded as many times as autoCount.
func (t *gridTracks) addItem(logger *slog.Logger, item props.GridItem) {
	t.steps++
	if t.steps > 4*maxGridTracks || len(t.sizes) >= maxGridTracks {
		if !t.capped {
			t.capped = true
			logging.Warnf(logger, "The grid template has too many tracks; the rest are ignored")
		}
		return
	}
	switch item.Kind {
	case props.GridLineNames:
		t.addNames(item.Names)
	case props.GridTrack:
		t.addTrack(item.Track)
	case props.GridRepeat:
		count := item.Count
		if item.Auto != "" {
			count = max(1, t.autoCount)
		}
		start := len(t.sizes)
		for range min(count, 4*maxGridTracks) {
			for _, sub := range item.Items {
				t.addItem(logger, sub)
			}
		}
		if item.Auto == "auto-fit" {
			t.fitStart, t.fitEnd, t.fit = start, len(t.sizes), true
		}
	}
}

// interleaved returns the lines and the tracks of the axis as one list, with
// the names of the lines at the even indexes and an empty entry for each
// track. Named lines found in this list count the tracks as lines too.
func (t *gridTracks) interleaved() [][]string {
	out := make([][]string, 0, len(t.lines)+len(t.sizes))
	for i, names := range t.lines {
		out = append(out, names)
		if i < len(t.sizes) {
			out = append(out, nil)
		}
	}
	return out
}

// finish gives the axis the last line when the template ends with a track.
func (t *gridTracks) finish() {
	if len(t.lines) == len(t.sizes) {
		t.lines = append(t.lines, nil)
	}
}

// prependTracks adds n implicit tracks before the first line. The first track
// that cycle gives is the closest to the explicit grid.
func (t *gridTracks) prependTracks(n int, cycle *trackCycle) {
	if n <= 0 {
		return
	}
	sizes := make([]props.TrackSize, n, n+len(t.sizes))
	for i := n - 1; i >= 0; i-- {
		sizes[i] = cycle.take()
	}
	t.sizes = append(sizes, t.sizes...)
	t.lines = append(make([][]string, n, n+len(t.lines)), t.lines...)
	t.fitStart += n
	t.fitEnd += n
}

// collapseAutoFit removes the tracks of an auto-fit repeat that no in-flow
// item is placed in or spans, and moves the placements after them back (CSS Grid 1
// §7.2.3.2). A removed track takes the gaps on either side of it, as a
// collapsed track does. The coordinates of the placements are the indexes of
// their tracks.
func (t *gridTracks) collapseAutoFit(placed *gridPlacements, children []boxes.Box, horizontal bool) {
	if !t.fit || t.fitEnd <= t.fitStart {
		return
	}
	used := make([]bool, t.fitEnd-t.fitStart)
	placed.each(func(index int, p gridPlacement) {
		if outOfFlowGridChild(children[index]) {
			return
		}
		coord, size := p.x, p.width
		if !horizontal {
			coord, size = p.y, p.height
		}
		from := max(coord, t.fitStart)
		to := min(coord+size, t.fitEnd)
		for i := from; i < to; i++ {
			used[i-t.fitStart] = true
		}
	})
	// removed holds the coordinates of the collapsed tracks, in order.
	var removed []int
	keptSizes := t.sizes[:t.fitStart]
	keptLines := t.lines[:t.fitStart+1]
	for i := t.fitStart; i < t.fitEnd; i++ {
		if used[i-t.fitStart] {
			keptSizes = append(keptSizes, t.sizes[i])
			keptLines = append(keptLines, t.lines[i+1])
			continue
		}
		// The names of the line after the track join the line before it.
		last := len(keptLines) - 1
		keptLines[last] = append(keptLines[last], t.lines[i+1]...)
		removed = append(removed, i)
	}
	if len(removed) == 0 {
		return
	}
	t.sizes = append(keptSizes, t.sizes[t.fitEnd:]...)
	t.lines = append(keptLines, t.lines[t.fitEnd+1:]...)
	t.fitEnd -= len(removed)
	placed.removeTracks(removed, horizontal)
}

// appendTrack adds an implicit track after the last line.
func (t *gridTracks) appendTrack(size props.TrackSize) {
	t.sizes = append(t.sizes, size)
	t.lines = append(t.lines, nil)
}

// autoSpace is what an axis of the container offers to an auto repeat (CSS
// Grid 1 §7.2.3.2).
type autoSpace struct {
	style *computed.Style
	// definite is set when the container has a definite size in the axis.
	definite bool
	size     float64
	// max is the maximum size of the container, or +Inf, and min its minimum
	// size. They count only when the size is not definite.
	max, min float64
	gap      float64
}

// space returns the size that the repetitions fill, and whether they must
// reach it (the minimum size) instead of staying within it.
func (s autoSpace) space() (size float64, atLeast, ok bool) {
	switch {
	case s.definite:
		return s.size, false, true
	case !math.IsInf(s.max, 1):
		return s.max, false, true
	case s.min > 0:
		return s.min, true, true
	}
	return 0, false, false
}

// definiteTrack returns the size of a track of an auto repeat or next to it:
// the larger of its definite ends (CSS Grid 1 §7.2.3.2).
func (s autoSpace) definiteTrack(size props.TrackSize, percentBox float64) float64 {
	fn := trackSizingOf(size)
	var lo, hi float64
	if fn.min.kind == sizingLength {
		lo = percentage(fn.min.length, s.style, units.F(percentBox)).Or(0)
	}
	if fn.max.kind == sizingLength {
		hi = percentage(fn.max.length, s.style, units.F(percentBox)).Or(0)
	}
	return max(lo, hi, 0)
}

// listSize returns the number of tracks of items and their sizes, without the
// gaps. Repeats count as often as they repeat.
func (s autoSpace) listSize(items []props.GridItem, percentBox float64, budget *int) (tracks int, size float64) {
	for _, item := range items {
		switch item.Kind {
		case props.GridTrack:
			tracks++
			size += s.definiteTrack(item.Track, percentBox)
		case props.GridRepeat:
			if item.Auto != "" {
				continue
			}
			*budget -= len(item.Items) + 1
			if *budget < 0 {
				return tracks, size
			}
			n, sz := s.listSize(item.Items, percentBox, budget)
			count := min(item.Count, maxGridTracks)
			tracks += n * count
			size += sz * float64(count)
		}
	}
	return tracks, size
}

// autoRepetitions returns how many times the auto repeat() of a template
// repeats (CSS Grid 1 §7.2.3.2): the most that fit in the container, or the
// fewest that reach its minimum size when only that is known, and at least
// once. The count keeps the axis within maxGridTracks.
func (s autoSpace) autoRepetitions(template props.GridTemplate) int {
	var rep *props.GridItem
	var others []props.GridItem
	for i, item := range template.Items {
		if item.Kind == props.GridRepeat && item.Auto != "" {
			rep = &template.Items[i]
			continue
		}
		others = append(others, item)
	}
	if rep == nil {
		return 1
	}
	space, atLeast, ok := s.space()
	if !ok || math.IsNaN(space) {
		return 1
	}
	budget := 4 * maxGridTracks
	outside, outsideSize := s.listSize(others, space, &budget)
	inside, insideSize := s.listSize(rep.Items, space, &budget)
	if inside == 0 {
		return 1
	}
	// A repetition adds its tracks and the gaps before them. The size of a
	// repetition is floored so that tiny or empty tracks cannot ask for an
	// unbounded number of them.
	per := max(insideSize+float64(inside)*s.gap, 1)
	room := space - outsideSize - float64(outside-1)*s.gap
	var n float64
	if atLeast {
		n = math.Ceil(room / per)
	} else {
		n = math.Floor(room / per)
	}
	limit := float64(max(1, (maxGridTracks-outside)/inside))
	if math.IsNaN(n) || n < 1 {
		return 1
	}
	return int(min(n, limit))
}

// gridTemplateTracks builds an axis from grid-template-rows or
// grid-template-columns (CSS Grid 1 §7.2).
func gridTemplateTracks(logger *slog.Logger, template props.GridTemplate, space autoSpace) gridTracks {
	var t gridTracks
	if template.Subgrid {
		logging.Warnf(logger, "Subgrids are unsupported")
		t.finish()
		return t
	}
	t.autoCount = space.autoRepetitions(template)
	for _, item := range template.Items {
		t.addItem(logger, item)
	}
	t.finish()
	return t
}

// trackCycle yields the implicit track sizes in turn, from grid-auto-rows or
// grid-auto-columns, when the grid needs more tracks than the template gives.
type trackCycle struct {
	sizes []props.TrackSize
	next  int
}

func (c *trackCycle) take() props.TrackSize {
	if len(c.sizes) == 0 {
		return props.TrackSize{Breadth: props.LengthKeyword("auto")}
	}
	size := c.sizes[c.next%len(c.sizes)]
	c.next++
	return size
}

// sizingKind tells what one end of a track size asks for (CSS Grid 1 §7.2.1).
type sizingKind uint8

const (
	sizingLength sizingKind = iota
	sizingAuto
	sizingMinContent
	sizingMaxContent
	sizingFitContent
	sizingFr
)

// sizing is one end of a track size: its kind, and the length or the flexible
// factor that it carries.
type sizing struct {
	kind   sizingKind
	length props.Length
	fr     float64
}

// trackSizing is the minimum and the maximum sizing function of a track.
type trackSizing struct {
	min, max sizing
}

func sizingOf(l props.Length) sizing {
	if l.Keyword != "" {
		switch l.Keyword {
		case "min-content":
			return sizing{kind: sizingMinContent}
		case "max-content":
			return sizing{kind: sizingMaxContent}
		}
		return sizing{kind: sizingAuto}
	}
	if l.Calc == nil && l.Dimension.Unit == "fr" {
		return sizing{kind: sizingFr, fr: l.Dimension.Value}
	}
	return sizing{kind: sizingLength, length: l}
}

// trackSizingOf splits a track size into its sizing functions. A minimum
// cannot be a fraction or a fit-content() and is auto instead (CSS Grid 1
// §7.2.1).
func trackSizingOf(t props.TrackSize) trackSizing {
	var s trackSizing
	switch t.Function {
	case "minmax()":
		s.min, s.max = sizingOf(t.Min), sizingOf(t.Max)
	case "fit-content()":
		s.min = sizing{kind: sizingAuto}
		s.max = sizing{kind: sizingFitContent}
	default:
		s.min = sizingOf(t.Breadth)
		s.max = s.min
	}
	if s.min.kind == sizingFr || s.min.kind == sizingFitContent {
		s.min = sizing{kind: sizingAuto}
	}
	return s
}

// trackSizings returns the sizing functions of the tracks.
func trackSizings(sizes []props.TrackSize) []trackSizing {
	fns := make([]trackSizing, len(sizes))
	for i, size := range sizes {
		fns[i] = trackSizingOf(size)
	}
	return fns
}

// trackBounds is the base size and the growth limit of a track (CSS Grid 1
// §11.4).
type trackBounds struct {
	base, growth float64
}

// sizeAt returns the base size of a track, or its growth limit when max is
// set.
func sizeAt(bounds trackBounds, useMax bool) float64 {
	if useMax {
		return bounds.growth
	}
	return bounds.base
}

// spanEntry is an item that spans tracks, with the block that its size is
// measured in.
type spanEntry struct {
	box, parent boxes.Box
	// height is the margin height of the item laid out in parent, which
	// is what the item contributes to the rows it spans.
	height float64
}

// affectedKind selects the tracks that take the space an item needs (CSS Grid
// 1 §11.5.1 to §11.5.4).
type affectedKind uint8

const (
	affectedIntrinsic affectedKind = iota
	affectedContentBased
	affectedMaxContent
)

// contribution is the size of an item that is spread over its tracks.
type contribution uint8

const (
	contributionMinimum contribution = iota
	contributionMinContent
	contributionMaxContent
)

// distributeExtraSpace grows the tracks that spanning items need, in their
// minimum or in their maximum (CSS Grid 1 §11.5).
func distributeExtraSpace(ctx *Context, useMax bool, kind affectedKind, contrib contribution,
	tracks [][]spanEntry, fns []trackSizing, sizes []trackBounds, span int, horizontal bool) {
	n := min(len(tracks), len(fns), len(sizes))
	planned := make([]float64, len(sizes))
	affected := make([]bool, n)

	// Step 1: the tracks that the items may grow.
	current := 0
	for i := range n {
		if len(tracks[i]) != 0 {
			current = span
		}
		if current == 0 {
			continue
		}
		current--
		fn := fns[i].min
		if useMax {
			fn = fns[i].max
		}
		switch kind {
		case affectedIntrinsic:
			affected[i] = fn.kind == sizingMinContent || fn.kind == sizingMaxContent ||
				fn.kind == sizingAuto || fn.kind == sizingFitContent
		case affectedContentBased:
			affected[i] = fn.kind == sizingMinContent || fn.kind == sizingMaxContent
		case affectedMaxContent:
			affected[i] = fn.kind == sizingMaxContent || fn.kind == sizingAuto
		}
	}

	// Step 2: spread the space that each item needs over its tracks.
	for i := range n {
		for _, entry := range tracks[i] {
			var space float64
			if horizontal {
				if contrib == contributionMaxContent {
					space = maxContentWidth(ctx, entry.box, true)
				} else {
					space = minContentWidth(ctx, entry.box, true)
				}
			} else {
				space = entry.height
			}
			for _, bounds := range sizes[i:min(i+span, len(sizes))] {
				space -= sizeAt(bounds, useMax)
			}
			space = max(0, space)

			// Step 2.2: the affected tracks take the space up to their limits.
			end := min(i+span, n)
			var affectedNums, unaffectedNums []int
			for j := i; j < end; j++ {
				if affected[j] {
					affectedNums = append(affectedNums, j)
				} else {
					unaffectedNums = append(unaffectedNums, j)
				}
			}
			increases := make([]float64, len(sizes))
			spread := func(numbers []int, beyondLimits bool) {
				each := space / float64(max(len(numbers), 1))
				for _, t := range numbers {
					inc := each
					size := sizeAt(sizes[t], useMax)
					limit := sizes[t].growth
					if beyondLimits {
						limit = math.Inf(1)
					}
					if size+inc >= limit {
						inc -= size + inc - limit
					}
					space -= inc
					increases[t] = inc
				}
			}
			spread(affectedNums, false)
			// Step 2.3: the rest goes to the tracks that are not affected.
			if space != 0 && len(affectedNums) != 0 {
				spread(unaffectedNums, false)
			}
			// Step 2.4: what is still left goes to the affected tracks, beyond
			// their limits. Only the simple case is handled: the spec narrows
			// the tracks by their sizing functions first.
			if space != 0 {
				spread(affectedNums, true)
			}
			// Step 2.5: each track plans the largest increase that an item asks.
			for k, extra := range increases {
				if extra > planned[k] {
					planned[k] = extra
				}
			}
		}
	}

	// Step 3: update the sizes of the affected tracks.
	for k := range n {
		switch {
		case !affected[k]:
		case useMax && math.IsInf(sizes[k].growth, 1):
			sizes[k].growth = sizes[k].base + planned[k]
		case useMax:
			sizes[k].growth += planned[k]
		default:
			sizes[k].base += planned[k]
		}
	}
}

// resolveTracks sizes the tracks of one axis of the grid box (CSS Grid 1
// §12.3 to §12.7). children are the grid items, placed holds their
// placements, and implicitStart is the offset between their coordinates and
// the indexes of fns. orthogonal holds the base sizes of the other axis, which
// the items of a row span, and is indexed by the raw coordinates of the items.
func resolveTracks(ctx *Context, box boxes.Box, fns []trackSizing, boxSize units.MaybeFloat,
	placed *gridPlacements, children []boxes.Box, implicitStart int, horizontal bool, gap float64,
	orthogonal []float64) []trackBounds {
	style := box.Base().Style
	percentBox := units.F(0)
	if !boxSize.Auto {
		percentBox = boxSize
	}
	sizes := make([]trackBounds, len(fns))
	// Step 1.1: the initial sizes of the tracks.
	for i, fn := range fns {
		var base float64
		if fn.min.kind == sizingLength {
			base = percentage(fn.min.length, style, percentBox).V
		}
		growth := math.Inf(1)
		if fn.max.kind == sizingLength {
			growth = percentage(fn.max.length, style, percentBox).V
		}
		sizes[i] = trackBounds{base: base, growth: max(base, growth)}
	}

	// Step 1.2.2: size the tracks to fit the items that span one track.
	childrenOf := make([][]int, len(fns))
	placed.each(func(index int, p gridPlacement) {
		coord, size := p.x, p.width
		if !horizontal {
			coord, size = p.y, p.height
		}
		if size != 1 {
			return
		}
		if t, ok := wrapIndex(coord-implicitStart, len(fns)); ok {
			childrenOf[t] = append(childrenOf[t], index)
		}
	})
	for i, fn := range fns {
		indexes := childrenOf[i]
		if len(indexes) == 0 {
			continue
		}
		var minSize, maxSize float64
		if !horizontal {
			height := 0.0
			for _, index := range indexes {
				p := *placed.slots[index]
				width := sumOf(negativeSlice(orthogonal, p.x, p.x+p.width))
				parent := gridAnonymousBlock(box, box)
				parent.Base().PositionX, parent.Base().PositionY = 0, 0
				parent.Base().Width = units.F(width)
				parent.Base().Height = units.F(height)
				if itemHeight, ok := measureGridItem(ctx, children[index], parent); ok {
					height = max(height, itemHeight)
				}
			}
			// The rows have no intrinsic contributions yet: the laid out
			// height of the items stands for both of them.
			minSize, maxSize = height, height
		} else {
			minSize = max(0, maxOver(children, indexes, minContentOuter(ctx)))
			maxSize = max(0, maxOver(children, indexes, maxContentOuter(ctx)))
		}
		switch fn.min.kind {
		case sizingMinContent:
			sizes[i].base = minSize
		case sizingMaxContent:
			sizes[i].base = maxSize
		case sizingAuto:
			// The minimum contribution of an item is clamped by a definite
			// maximum of its track (CSS Grid 1 §6.6).
			sizes[i].base = min(minSize, sizes[i].growth)
		}
		switch fn.max.kind {
		case sizingMinContent:
			sizes[i].growth = minSize
		case sizingAuto, sizingMaxContent, sizingFitContent:
			sizes[i].growth = maxSize
		}
		sizes[i].growth = max(sizes[i].base, sizes[i].growth)
	}

	// Step 1.2.3: grow the tracks for the items that span several of them.
	for _, span := range spansOf(placed, horizontal) {
		entries := make([][]spanEntry, len(fns))
		pos := -1
		placed.each(func(index int, p gridPlacement) {
			pos++
			coord, size := p.x, p.width
			if !horizontal {
				coord, size = p.y, p.height
			}
			if size != span {
				return
			}
			for k := pos; k < min(pos+span+1, len(fns)); k++ {
				if fns[k].max.kind == sizingFr {
					return
				}
			}
			parent := gridAnonymousBlock(box, box)
			if !horizontal {
				parent.Base().Width = units.F(sumOf(negativeSlice(orthogonal, p.x, p.x+p.width)))
			}
			t, ok := wrapIndex(coord-implicitStart, len(fns))
			if !ok {
				return
			}
			entry := spanEntry{box: children[index], parent: parent}
			if !horizontal {
				// The laid out height stands for every contribution of the
				// item, so it is measured once for the five steps below
				// rather than in each of them: a grid nested in a spanning
				// item would otherwise be laid out five more times at each
				// level, a cost that grows exponentially with the depth.
				if itemHeight, ok := measureGridItem(ctx, entry.box, parent); ok {
					entry.height = itemHeight
				}
			}
			entries[t] = append(entries[t], entry)
		})
		distributeExtraSpace(ctx, false, affectedIntrinsic, contributionMinimum, entries, fns, sizes, span, horizontal)
		distributeExtraSpace(ctx, false, affectedContentBased, contributionMinContent, entries, fns, sizes, span, horizontal)
		distributeExtraSpace(ctx, false, affectedMaxContent, contributionMaxContent, entries, fns, sizes, span, horizontal)
		distributeExtraSpace(ctx, true, affectedIntrinsic, contributionMinContent, entries, fns, sizes, span, horizontal)
		distributeExtraSpace(ctx, true, affectedMaxContent, contributionMaxContent, entries, fns, sizes, span, horizontal)
	}

	// Step 1.2.5: infinite growth limits become the base size.
	for i := range sizes {
		if math.IsInf(sizes[i].growth, 1) {
			sizes[i].growth = sizes[i].base
		}
	}

	// Step 1.3: maximize the tracks with the free space of the grid box.
	// An auto-sized grid box is not under a min-content constraint here, so
	// its free space is infinite and the tracks reach their growth limits.
	freeSpace := math.Inf(1)
	if !boxSize.Auto {
		freeSpace = boxSize.V - sumBases(sizes) - float64(len(sizes)-1)*gap
	}
	if freeSpace > 0 && len(sizes) != 0 {
		distributed := freeSpace / float64(len(sizes))
		for i := range sizes {
			base := sizes[i].base
			if base+distributed > sizes[i].growth {
				sizes[i].base = sizes[i].growth
				freeSpace -= sizes[i].growth - base
			} else {
				sizes[i].base += distributed
				freeSpace -= distributed
			}
		}
	}

	// Step 1.4: expand the flexible tracks (CSS Grid 1 §12.7).
	inflexible := map[int]bool{}
	var flexFraction float64
	switch {
	case freeSpace <= 0:
		flexFraction = 0
	case !math.IsInf(freeSpace, 1):
		stop := false
		var hypothetical float64
		for !stop {
			leftover := freeSpace
			flexFactorSum := 0.0
			for i, fn := range fns {
				if fn.max.kind == sizingFr {
					leftover += sizes[i].base
					if !inflexible[i] {
						flexFactorSum += fn.max.fr
					}
				}
			}
			flexFactorSum = max(1, flexFactorSum)
			hypothetical = leftover / flexFactorSum
			stop = true
			for i, fn := range fns {
				if !inflexible[i] && fn.max.kind == sizingFr && hypothetical*fn.max.fr < sizes[i].base {
					inflexible[i] = true
					freeSpace -= sizes[i].base
					stop = freeSpace > 0
				}
			}
		}
		flexFraction = hypothetical
	default:
		// The free space is indefinite: each flexible track asks for its base
		// size divided by its flex factor (CSS Grid 1 §12.7.1).
		for i, fn := range fns {
			if fn.max.kind == sizingFr {
				flexFraction = max(flexFraction, sizes[i].base/max(1, fn.max.fr))
			}
		}
		if horizontal {
			flexFraction = max(flexFraction, itemsFlexFraction(ctx, fns, sizes, placed, children, gap))
		}
	}
	for i, fn := range fns {
		if fn.max.kind != sizingFr || inflexible[i] {
			continue
		}
		if flexFraction*fn.max.fr > sizes[i].base {
			freeSpace -= flexFraction * fn.max.fr
			sizes[i].base = flexFraction * fn.max.fr
		}
	}

	// Step 1.5: stretch the auto tracks with the free space.
	stretch := (horizontal && anyKeyword(style.JustifyContent(), "normal", "stretch")) ||
		(!horizontal && anyKeyword(style.AlignContent(), "normal", "stretch"))
	if stretch && freeSpace > 0 && !math.IsInf(freeSpace, 1) {
		var autoTracks []int
		for i, fn := range fns {
			// Auto tracks are the ones with an auto maximum (CSS Grid 1
			// §12.6, "auto" track sizing function).
			if fn.max.kind == sizingAuto {
				autoTracks = append(autoTracks, i)
			}
		}
		if len(autoTracks) != 0 {
			each := freeSpace / float64(len(autoTracks))
			for _, i := range autoTracks {
				sizes[i].base += each
			}
		}
	}
	return sizes
}

// itemsFlexFraction returns the largest flex fraction that the items crossing
// flexible columns ask for, so that the columns they span hold their
// max-content widths (CSS Grid 1 §12.7.1). The gaps between the spanned
// columns count as fixed tracks.
func itemsFlexFraction(ctx *Context, fns []trackSizing, sizes []trackBounds, placed *gridPlacements,
	children []boxes.Box, gap float64) float64 {
	fraction := 0.0
	placed.each(func(index int, p gridPlacement) {
		from, to := max(p.x, 0), min(p.x+p.width, len(fns))
		if from >= to || !slices.ContainsFunc(fns[from:to], func(fn trackSizing) bool { return fn.max.kind == sizingFr }) {
			return
		}
		space := maxContentWidth(ctx, children[index], true) - float64(to-from-1)*gap
		fraction = max(fraction, frSize(fns[from:to], sizes[from:to], space))
	})
	return fraction
}

// frSize finds the size of an fr that makes the tracks fill space (CSS Grid 1
// §12.7.2). A flexible track whose share is smaller than its base size keeps
// its base size, and the others share what is left.
func frSize(fns []trackSizing, sizes []trackBounds, space float64) float64 {
	inflexible := make([]bool, len(fns))
	for {
		leftover := space
		factors := 0.0
		for i, fn := range fns {
			if fn.max.kind == sizingFr && !inflexible[i] {
				factors += fn.max.fr
			} else {
				leftover -= sizes[i].base
			}
		}
		fraction := leftover / max(1, factors)
		again := false
		for i, fn := range fns {
			if fn.max.kind == sizingFr && !inflexible[i] && fraction*fn.max.fr < sizes[i].base {
				inflexible[i] = true
				again = true
			}
		}
		if !again {
			return fraction
		}
	}
}

// minContentOuter and maxContentOuter return the intrinsic widths of items
// as the outer sizes of their boxes.
func minContentOuter(ctx *Context) func(boxes.Box) float64 {
	return func(b boxes.Box) float64 { return minContentWidth(ctx, b, true) }
}

func maxContentOuter(ctx *Context) func(boxes.Box) float64 {
	return func(b boxes.Box) float64 { return maxContentWidth(ctx, b, true) }
}

// spansOf returns the sorted spans of the items that span more than one track.
func spansOf(placed *gridPlacements, horizontal bool) []int {
	seen := map[int]bool{}
	placed.each(func(_ int, p gridPlacement) {
		size := p.height
		if horizontal {
			size = p.width
		}
		if size >= 2 {
			seen[size] = true
		}
	})
	return slices.Sorted(maps.Keys(seen))
}

// maxOver returns the largest value of fn over the children at indexes.
func maxOver(children []boxes.Box, indexes []int, fn func(boxes.Box) float64) float64 {
	result := math.Inf(-1)
	for _, index := range indexes {
		result = max(result, fn(children[index]))
	}
	return result
}

// gridAnonymousBlock makes the anonymous block that the size of an item is
// measured in, with the percentages of the containing block cb.
func gridAnonymousBlock(from, cb boxes.Box) boxes.Box {
	parent := boxes.AnonymousFrom(boxes.KindBlock, from, nil)
	resolvePercentages(parent, containingBlockOf(cb))
	return parent
}

func sumBases(sizes []trackBounds) float64 {
	total := 0.0
	for _, s := range sizes {
		total += s.base
	}
	return total
}

// negativeSlice returns the values from index from up to to. A negative bound
// counts from the end, bounds are clamped to the values, and an empty slice is
// returned when to is before from.
func negativeSlice(values []float64, from, to int) []float64 {
	n := len(values)
	from, to = wrapBound(from, n), wrapBound(to, n)
	if to < from {
		to = from
	}
	return values[from:to]
}

// wrapBound clamps a slice bound to [0, n], counting negative bounds from the end.
func wrapBound(i, n int) int {
	if i < 0 {
		i += n
		return max(i, 0)
	}
	return min(i, n)
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// alignTracks returns the start of each track of an axis, from start, with
// the free space that is left after the tracks and their gaps (CSS Grid 1
// §10.5 and §10.6).
func alignTracks(logger *slog.Logger, start float64, free float64, sizes []float64, gap float64, keywords props.Keywords, baselineWarn bool) []float64 {
	n := len(sizes)
	positions := make([]float64, 0, n)
	pos := start
	switch {
	case anyKeyword(keywords, "center"):
		pos += free / 2
		for _, size := range sizes {
			positions = append(positions, pos)
			pos += size + gap
		}
	case anyKeyword(keywords, "right", "end", "flex-end"):
		pos += free
		for _, size := range sizes {
			positions = append(positions, pos)
			pos += size + gap
		}
	case anyKeyword(keywords, "space-around"):
		pos += free / 2 / float64(n)
		for _, size := range sizes {
			positions = append(positions, pos)
			pos += size + free/float64(n) + gap
		}
	case anyKeyword(keywords, "space-between"):
		for _, size := range sizes {
			positions = append(positions, pos)
			if n >= 2 {
				pos += size + free/float64(n-1) + gap
			}
		}
	case anyKeyword(keywords, "space-evenly"):
		pos += free / float64(n+1)
		for _, size := range sizes {
			positions = append(positions, pos)
			pos += size + free/float64(n+1) + gap
		}
	default:
		if baselineWarn && anyKeyword(keywords, "baseline") {
			logging.Warnf(logger, "Baseline alignment is not supported for grid layout")
		}
		for _, size := range sizes {
			positions = append(positions, pos)
			pos += size + gap
		}
	}
	return positions
}

// gridRowBreak holds the page break constraints that the items of one row
// give (CSS Fragmentation 3 §4).
type gridRowBreak struct {
	before, after, inside string
}

// gridRowBreaks gathers the break constraints of the items of each row.
func gridRowBreaks(children []boxes.Box, placed *gridPlacements) map[int]*gridRowBreak {
	breaks := map[int]*gridRowBreak{}
	placed.each(func(index int, p gridPlacement) {
		rb := breaks[p.y]
		if rb == nil {
			rb = &gridRowBreak{before: "auto", after: "auto", inside: "auto"}
			breaks[p.y] = rb
		}
		style := children[index].Base().Style
		if k := style.BreakInside(); k == "avoid" || k == "avoid-page" {
			rb.inside = "avoid"
		}
		applyBreak(&rb.before, style.BreakBefore())
		applyBreak(&rb.after, style.BreakAfter())
	})
	return breaks
}

// applyBreak merges the break value of an item into the break of its row:
// avoid never replaces page, and a side keyword replaces any other value.
func applyBreak(side *string, value props.Keyword) {
	switch value {
	case "avoid", "avoid-page":
		if *side != "page" {
			*side = "avoid"
		}
	case "page", "always":
		*side = "page"
	case "left", "right", "recto", "verso":
		*side = string(value)
	}
}

// gridAreaRows builds the rows of the template areas, with an empty name for
// a cell that belongs to no area. A grid without areas has a single cell.
func gridAreaRows(areas props.GridAreas) [][]string {
	if areas.None {
		return [][]string{{""}}
	}
	rows := make([][]string, len(areas.Rows))
	for i, row := range areas.Rows {
		rows[i] = slices.Clone(row)
	}
	return rows
}

// addAreaLine adds the implicit name of an area line to the line at index,
// unless the name is already on an explicit line (CSS Grid 1 §7.3).
func addAreaLine(t *gridTracks, index int, name string) {
	if index < 0 || index >= len(t.lines) {
		return
	}
	for _, names := range t.lines {
		if slices.Contains(names, name) {
			return
		}
	}
	t.lines[index] = append(t.lines[index], name)
}

// gridContentWidth returns the min-content or the max-content width of a grid
// container: the sum of its columns sized under that constraint and of the
// gaps between them (CSS Grid 1 §12.1 and §12.3). A grid with a definite width
// has that width.
func gridContentWidth(ctx *Context, box boxes.GridContainer, outer, minimum bool) float64 {
	style := box.Base().Style
	if !indefiniteIntrinsicLength(style.Width()) {
		return blockContentWidth(ctx, box, outer, minimum)
	}
	// Each width is measured once per pass of the layout: the columns of a
	// grid measure both widths of its items, and grids nested in grids would
	// otherwise be measured a number of times that doubles at each level.
	key := intrinsicKey{box, minimum}
	width, ok := ctx.intrinsicWidths[key]
	if !ok {
		width = measureGridContentWidth(ctx, box, minimum)
		ctx.rememberIntrinsicWidth(key, width)
	}
	return adjustIntrinsicWidth(box, outer, width, true, true)
}

// measureGridContentWidth places the items of a grid container and sizes its
// columns under a min-content or a max-content constraint, and returns the
// width they take. Auto repeats repeat once, unless a definite maximum or
// minimum width (or a definite height, maximum or minimum height for rows)
// gives them room (CSS Grid 1 §7.2.3.2), and percentages are zero.
func measureGridContentWidth(ctx *Context, box boxes.GridContainer, minimum bool) float64 {
	style := box.Base().Style
	var children []boxes.Box
	for _, child := range boxes.ChildrenOf(box) {
		if !outOfFlowGridChild(child) {
			children = append(children, child)
		}
	}
	columnGap := intrinsicGap(style.ColumnGap())
	columnSpace := autoSpace{style: style, max: math.Inf(1), gap: columnGap}
	if length := style.MaxWidth(); !indefiniteIntrinsicLength(length) {
		columnSpace.max = length.Dimension.Value
	}
	if length := style.MinWidth(); !indefiniteIntrinsicLength(length) {
		columnSpace.min = length.Dimension.Value
	}
	// Rows repeat as the layout repeats them, which changes how many columns
	// auto-placement needs.
	rowSpace := autoSpace{style: style, max: math.Inf(1), gap: intrinsicGap(style.RowGap())}
	if length := style.Height(); !indefiniteIntrinsicLength(length) {
		rowSpace.definite, rowSpace.size = true, length.Dimension.Value
	}
	if length := style.MaxHeight(); !indefiniteIntrinsicLength(length) {
		rowSpace.max = length.Dimension.Value
	}
	if length := style.MinHeight(); !indefiniteIntrinsicLength(length) {
		rowSpace.min = length.Dimension.Value
	}
	grid := placeGrid(style, children, columnSpace, rowSpace)
	// Under a max-content constraint the free space is infinite and the
	// columns reach their growth limits; under a min-content one there is no
	// free space and they keep their base sizes.
	size := units.Auto
	if minimum {
		size = units.F(0)
	}
	bounds := resolveTracks(ctx, box, trackSizings(grid.columns.sizes), size, grid.placed, grid.children,
		0, true, columnGap, nil)
	if len(bounds) == 0 {
		return 0
	}
	width := float64(len(bounds)-1) * columnGap
	for _, b := range bounds {
		width += b.base
	}
	return width
}

// gridBoxError reports a grid layout of a box that is not a grid container.
func gridBoxError(box boxes.Box) error {
	return fmt.Errorf("grid layout of a %s box", box.Kind())
}

// placedGrid is the grid of a container once its items are placed: its
// tracks, its items in the order of their order property, and their
// placements, whose coordinates are the indexes of their tracks.
type placedGrid struct {
	columns, rows gridTracks
	children      []boxes.Box
	placed        *gridPlacements
}

// placeGrid builds the explicit grid of a container, places its items and
// adds the implicit tracks they need (CSS Grid 1 §7 and §8). columnSpace and
// rowSpace are what the container offers to auto repeats.
func placeGrid(style *computed.Style, children []boxes.Box, columnSpace, rowSpace autoSpace) placedGrid {
	// The explicit grid (CSS Grid 1 §7.1 and §7.2).
	areas := gridAreaRows(style.GridTemplateAreas())
	flow := style.GridAutoFlow()
	autoRows := trackCycle{sizes: style.GridAutoRows()}
	autoRowsBack := trackCycle{sizes: reversedSizes(style.GridAutoRows())}
	autoColumns := trackCycle{sizes: style.GridAutoColumns()}
	autoColumnsBack := trackCycle{sizes: reversedSizes(style.GridAutoColumns())}
	rows := gridTemplateTracks(style.Logger(), style.GridTemplateRows(), rowSpace)
	columns := gridTemplateTracks(style.Logger(), style.GridTemplateColumns(), columnSpace)

	// The template areas set the minimum number of rows and columns.
	areasColumns := 0
	if len(areas) != 0 {
		areasColumns = len(areas[0])
	}
	for range len(rows.sizes) - len(areas) {
		areas = append(areas, make([]string, areasColumns))
	}
	for range len(areas) - len(rows.sizes) {
		rows.appendTrack(autoRows.take())
	}
	for i := range areas {
		areas[i] = append(areas[i], make([]string, max(0, len(columns.sizes)-areasColumns))...)
	}
	for range areasColumns - len(columns.sizes) {
		columns.appendTrack(autoColumns.take())
	}
	// The placement counts the columns of the areas as they are now.
	if len(areas) != 0 {
		areasColumns = len(areas[0])
	}

	// The implicit line names of the template areas (CSS Grid 1 §7.3).
	for y, row := range areas {
		for x, area := range row {
			if area == "" {
				continue
			}
			addAreaLine(&rows, y, area+"-start")
			addAreaLine(&columns, x, area+"-start")
		}
	}
	for y := range areas {
		row := areas[len(areas)-1-y]
		for x := range row {
			area := row[len(row)-1-x]
			if area == "" {
				continue
			}
			addAreaLine(&rows, len(rows.lines)-1-y, area+"-end")
			addAreaLine(&columns, len(columns.lines)-1-x, area+"-end")
		}
	}

	// Step 1: the grid placement algorithm (CSS Grid 1 §8.5).
	firstRow := !slices.Contains(flow, props.Keyword("column"))
	dense := slices.Contains(flow, props.Keyword("dense"))
	firstTracks, secondTracks := &columns, &rows
	if firstRow {
		firstTracks, secondTracks = &rows, &columns
	}

	children = slices.Clone(children)
	slices.SortStableFunc(children, func(a, b boxes.Box) int {
		return cmp.Compare(int(a.Base().Style.Order()), int(b.Base().Style.Order()))
	})
	placed := newGridPlacements(len(children))
	budget := placementBudget{left: maxPlacementWork, logger: style.Logger()}

	// Step 1.1: the items with both lines given.
	for j, child := range children {
		colStart, colEnd := gridLinesOf(child.Base().Style, false)
		rowStart, rowEnd := gridLinesOf(child.Base().Style, true)
		x, width, colOK := placeLines(colStart, colEnd, columns.lines)
		y, height, rowOK := placeLines(rowStart, rowEnd, rows.lines)
		if colOK && rowOK {
			placed.set(j, gridPlacement{x: x, y: y, width: width, height: height})
		}
	}

	// Step 1.2: the items locked to a row or a column.
	for j, child := range children {
		if placed.has(j) {
			continue
		}
		firstStart, firstEnd := gridLinesOf(child.Base().Style, firstRow)
		coord, size, ok := placeLines(firstStart, firstEnd, firstTracks.lines)
		if !ok {
			continue
		}
		secondStart, secondEnd := gridLinesOf(child.Base().Style, !firstRow)
		c, s, ok := secondPlacement(coord, size, firstRow, secondStart, secondEnd, secondTracks.interleaved(), placed, dense, &budget)
		if !ok {
			continue
		}
		placed.set(j, rectOf(firstRow, coord, c, size, s))
	}

	// Step 1.3: the implicit tracks of the second axis.
	implicitSecond1 := 0
	implicitSecond2 := len(areas)
	if firstRow {
		implicitSecond2 = areasColumns
	}
	var remaining []int
	for j, child := range children {
		var i, size int
		if placed.has(j) {
			p := *placed.slots[j]
			i, size = p.y, p.height
			if firstRow {
				i, size = p.x, p.width
			}
		} else {
			secondStart, secondEnd := gridLinesOf(child.Base().Style, !firstRow)
			remaining = append(remaining, j)
			c, s, ok := placeLines(secondStart, secondEnd, secondTracks.lines)
			if !ok {
				continue
			}
			i, size = c, s
		}
		implicitSecond1 = min(i, implicitSecond1)
		implicitSecond2 = max(i+size, implicitSecond2)
	}
	// Step 1.3.3: the tracks that the spans of the remaining items need.
	for _, j := range remaining {
		secondStart, secondEnd := gridLinesOf(children[j].Base().Style, !firstRow)
		span := 1
		if secondStart.span {
			span = secondStart.number
		} else if secondEnd.span {
			span = secondEnd.number
		}
		implicitSecond2 = max(implicitSecond1+orOne(span), implicitSecond2)
	}

	// Step 1.4: position the remaining items.
	implicitFirst1 := 0
	implicitFirst2 := len(areas)
	if !firstRow {
		implicitFirst2 = areasColumns
	}
	placed.each(func(_ int, p gridPlacement) {
		i, size := p.y, p.height
		if !firstRow {
			i, size = p.x, p.width
		}
		implicitFirst1 = min(i, implicitFirst1)
		implicitFirst2 = max(i+size, implicitFirst2)
	})
	cursorFirst, cursorSecond := implicitFirst1, implicitSecond1
	// firstI and firstSize keep the last placement along the first axis, as
	// the sparse algorithm continues from it for spans.
	var firstI, firstSize int
place:
	for _, j := range remaining {
		child := children[j]
		firstStart, firstEnd := gridLinesOf(child.Base().Style, firstRow)
		secondStart, secondEnd := gridLinesOf(child.Base().Style, !firstRow)
		secondPl, secondSize, secondOK := placeLines(secondStart, secondEnd, secondTracks.lines)

		if secondOK && dense {
			// Dense packing restarts the first axis from its first line.
			cursorFirst = implicitFirst1
			cursorSecond = secondPl
			for count := cursorFirst; ; count++ {
				if !budget.spend(1) {
					break place
				}
				firstI, firstSize = placeAdvance(firstStart, firstEnd, count, firstTracks.lines)
				if firstI < cursorFirst {
					continue
				}
				overlap, ok := placed.overlaps(rectOf(firstRow, firstI, secondPl, firstSize, secondSize), &budget)
				if !ok {
					break place
				}
				if overlap {
					continue
				}
				break
			}
			implicitFirst2 = max(implicitFirst2, firstI+firstSize)
			placed.set(j, rectOf(firstRow, firstI, secondPl, firstSize, secondSize))
			continue
		}
		if secondOK {
			// Sparse packing moves the cursor forward along the first axis
			// when the second position goes back.
			if secondPl < cursorSecond {
				cursorFirst++
			}
			cursorSecond = secondPl
			for {
				if !budget.spend(1) {
					break place
				}
				if firstStart.auto {
					firstI, firstSize = placeAdvance(firstStart, firstEnd, cursorFirst, firstTracks.lines)
				} else {
					firstI, firstSize = placeAdvance(firstStart, firstEnd, firstI, firstTracks.lines)
				}
				overlap := firstI < cursorFirst
				if !overlap {
					var ok bool
					overlap, ok = placed.overlaps(rectOf(firstRow, firstI, secondPl, firstSize, secondSize), &budget)
					if !ok {
						break place
					}
				}
				if overlap {
					cursorFirst++
					continue
				}
				break
			}
			implicitFirst2 = max(implicitFirst2, firstI+firstSize)
			placed.set(j, rectOf(firstRow, firstI, secondPl, firstSize, secondSize))
			continue
		}

		// The item has no second position: look for the first free cell from
		// the cursor, along the second axis and then the first one.
		if dense {
			cursorFirst, cursorSecond = implicitFirst1, implicitSecond1
		}
		for {
			if !budget.spend(1) {
				break place
			}
			firstI = cursorFirst
			found := false
			for secondCursor := cursorSecond; secondCursor < implicitSecond2; secondCursor++ {
				if !budget.spend(1) {
					break place
				}
				firstI, firstSize = placeAdvance(firstStart, firstEnd, firstI, firstTracks.lines)
				second, secondLen := placeAdvance(secondStart, secondEnd, secondCursor, secondTracks.lines)
				rect := rectOf(firstRow, firstI, second, firstSize, secondLen)
				if second+secondLen > implicitSecond2 {
					continue
				}
				overlap, ok := placed.overlaps(rect, &budget)
				if !ok {
					break place
				}
				if overlap {
					continue
				}
				placed.set(j, rect)
				if dense {
					implicitFirst2 = max(implicitFirst2, cursorFirst+firstSize-1)
				}
				found = true
				break
			}
			if found {
				break
			}
			cursorFirst++
			implicitFirst2 = max(implicitFirst2, cursorFirst+1)
			cursorSecond = implicitSecond1
		}
	}

	// The implicit tracks that the placement added (CSS Grid 1 §8.5).
	implicitX1, implicitX2 := implicitFirst1, implicitFirst2
	implicitY1, implicitY2 := implicitSecond1, implicitSecond2
	if firstRow {
		implicitX1, implicitX2 = implicitSecond1, implicitSecond2
		implicitY1, implicitY2 = implicitFirst1, implicitFirst2
	}
	// The implicit tracks that items ask for are bounded, as are the explicit
	// ones. Items placed past the last track are cut to it. Without the bound,
	// the placement of items that span thousands of tracks would add millions
	// of them.
	maxX, maxY := max(maxGridTracks, areasColumns), max(maxGridTracks, len(areas))
	if implicitX1 < -maxGridTracks || implicitX2 > maxX || implicitY1 < -maxGridTracks || implicitY2 > maxY {
		implicitX1, implicitX2 = max(implicitX1, -maxGridTracks), min(implicitX2, maxX)
		implicitY1, implicitY2 = max(implicitY1, -maxGridTracks), min(implicitY2, maxY)
		placed.clip(implicitX1, implicitX2, implicitY1, implicitY2)
		logging.Warnf(style.Logger(), "The grid has more than %d tracks; the items past them are cut", maxGridTracks)
	}
	columns.prependTracks(-implicitX1, &autoColumnsBack)
	for range implicitX2 - areasColumns {
		columns.appendTrack(autoColumns.take())
	}
	rows.prependTracks(-implicitY1, &autoRowsBack)
	for range implicitY2 - len(areas) {
		rows.appendTrack(autoRows.take())
	}
	// From here on, the coordinates of the placements are the indexes of
	// their tracks.
	placed.shift(-implicitX1, -implicitY1)
	columns.collapseAutoFit(placed, children, true)
	rows.collapseAutoFit(placed, children, false)
	return placedGrid{columns: columns, rows: rows, children: children, placed: placed}
}

// gridLayout lays out a grid container and its items in fragments (CSS Grid 1
// §12, CSS Fragmentation 3 §4). It returns no box when no item fits on the
// page.
func gridLayout(ctx *Context, box, containing boxes.Box, opts blockOptions) BlockResult {
	opts = opts.withDefaults()
	grid, ok := box.(boxes.GridContainer)
	if !ok {
		ctx.fail(gridBoxError(box))
		return BlockResult{}
	}
	// The container as a block, before its layout changes it, for the
	// fragments laid out as blocks (see blockFragment).
	var block *boxes.BlockBox
	if opts.SkipStack != nil {
		block, _ = asBlock(box)
		if result, ok := blockFragment(ctx, block, containing, opts, 0, nil); ok {
			return result
		}
	}
	mode, endCount := chargeFlexGrid(ctx, box)
	defer endCount()
	if block, ok := asBlock(box); ok && mode == asBlockOrEmpty {
		return blockBoxLayout(ctx, block, containing, opts)
	}
	tooDeep := mode != asFlexGrid
	// A grid container establishes a grid formatting context: like flex
	// items, grid items are each their own formatting context, and floats
	// inside them never reach the container (CSS Grid 1 §3).
	ctx.CreateFlexBFC(box)
	b := box.Base()
	style := b.Style
	if len(opts.SkipStack) != 0 {
		b.RemoveDecoration(true, false)
	}

	positioned := opts.Positioned
	if style.Position().Keyword == "relative" {
		outer := positioned
		positioned = &positionedBoxes{Fixed: outer.Fixed}
		defer func() { outer.Fixed = positioned.Fixed }()
	}

	containingCB := containingBlockOf(containing)
	columnReferTo := containingCB.Width
	if !b.Width.Auto {
		columnReferTo = b.Width
	}
	columnGap := flexGap(style.ColumnGap(), columnReferTo)
	rowReferTo := units.F(0)
	if !b.Height.Auto {
		rowReferTo = b.Height
	}
	rowGap := flexGap(style.RowGap(), rowReferTo)

	// Step 2: the size of the grid container (CSS Grid 1 §12.1). It comes
	// before the tracks because an auto repeat() needs the size to count its
	// repetitions (§7.2.3.2). The width of a shrink-to-fit inline grid is
	// not definite for it.
	widthDefinite := !b.Width.Auto || !isInlineGrid(box)
	if isInlineGrid(box) {
		inlineBlockWidth(ctx, box, containing)
	} else {
		blockLevelWidth(b, containingCB, containing.Base().Style.Direction())
	}
	if b.Width.Auto {
		b.Width = containingCB.Width
	}

	columnSpace := autoSpace{
		style: style, definite: widthDefinite, size: b.Width.V,
		max: b.MaxWidth.Or(math.Inf(1)), min: b.MinWidth.Or(0), gap: columnGap,
	}
	rowSpace := autoSpace{
		style: style, definite: !b.Height.Auto, size: b.Height.Or(0),
		max: b.MaxHeight.Or(math.Inf(1)), min: b.MinHeight.Or(0), gap: rowGap,
	}
	children := boxes.ChildrenOf(box)
	if tooDeep {
		children = nil
	}
	original := children
	placement := placeGrid(style, children, columnSpace, rowSpace)
	columns, rows, children, placed := placement.columns, placement.rows, placement.children, placement.placed
	if result, ok := blockFragment(ctx, block, containing, opts, len(children), func() (ResumeAt, bool) {
		return gridBlockSkip(opts.SkipStack, original, children, placed)
	}); ok {
		return result
	}

	breaks := gridRowBreaks(children, placed)

	// Step 3: the sizes of the tracks (CSS Grid 1 §12.3 to §12.7).
	columnBounds := resolveTracks(ctx, box, trackSizings(columns.sizes), b.Width, placed, children,
		0, true, columnGap, nil)
	colSizes := make([]float64, len(columnBounds))
	for i, bounds := range columnBounds {
		colSizes[i] = bounds.base
	}
	rowBounds := resolveTracks(ctx, box, trackSizings(rows.sizes), b.Height, placed, children,
		0, false, rowGap, colSizes)
	rowSizes := make([]float64, len(rowBounds))
	for i, bounds := range rowBounds {
		rowSizes[i] = bounds.base
	}

	// Step 3.5: align the tracks within the grid container (CSS Grid 1 §12.5).
	colFree := max(0, b.Width.V-sumOf(colSizes))
	columnsPositions := alignTracks(style.Logger(), b.ContentBoxX(), colFree, colSizes, columnGap, style.JustifyContent(), false)
	rowFree := 0.0
	if !b.Height.Auto {
		rowFree = max(0, b.Height.V-sumOf(rowSizes)-float64(len(rowSizes)-1)*rowGap)
	}
	rowsPositions := alignTracks(style.Logger(), b.ContentBoxY(), rowFree, rowSizes, rowGap, style.AlignContent(), true)

	// Step 4: lay out the items in their containing blocks, and split them at
	// the page bottom.
	frag := &gridFragment{
		ctx:              ctx,
		box:              box,
		container:        grid,
		containing:       containing,
		opts:             opts,
		children:         children,
		placed:           placed,
		grid:             grid.GridBase(),
		colSizes:         colSizes,
		rowSizes:         rowSizes,
		columnsPositions: columnsPositions,
		rowsPositions:    rowsPositions,
		columnGap:        columnGap,
		rowGap:           rowGap,
		breaks:           breaks,
		positioned:       positioned,
		pageIsEmpty:      opts.PageIsEmpty,
	}
	return frag.run()
}

// reversedSizes returns the sizes in reverse order, for the implicit tracks
// that are added before the explicit grid.
func reversedSizes(sizes []props.TrackSize) []props.TrackSize {
	out := slices.Clone(sizes)
	slices.Reverse(out)
	return out
}

// isInlineGrid reports whether box is an inline-level grid container.
func isInlineGrid(box boxes.Box) bool {
	_, ok := box.(*boxes.InlineGridBox)
	return ok
}

// gridFragment holds what the layout of the items of a grid shares between the
// steps of one fragment.
type gridFragment struct {
	ctx        *Context
	box        boxes.Box
	container  boxes.GridContainer
	containing boxes.Box
	opts       blockOptions
	children   []boxes.Box
	placed     *gridPlacements
	grid       *boxes.GridContainerBox

	colSizes, rowSizes              []float64
	columnsPositions, rowsPositions []float64
	columnGap, rowGap               float64
	breaks                          map[int]*gridRowBreak
	positioned                      *positionedBoxes
	pageIsEmpty                     bool
}

// wrapValueAt returns the value at index i, where a negative index counts from
// the end, or zero outside the values.
func wrapValueAt(values []float64, i int) float64 {
	j, ok := wrapIndex(i, len(values))
	if !ok {
		return 0
	}
	return values[j]
}

// wrapIndex resolves i in a list of n items, where a negative index counts from
// the end. ok is false when the result is out of range.
func wrapIndex(i, n int) (int, bool) {
	if i < 0 {
		i += n
	}
	return i, i >= 0 && i < n
}

// stacked returns the size of the tracks from index from to to, with the
// gaps between them (CSS Grid 1 §12.1).
func stacked(sizes []float64, from, to int, gap float64) float64 {
	slice := negativeSlice(sizes, from, to)
	if len(slice) == 0 {
		return 0
	}
	return sumOf(slice) + float64(len(slice)-1)*gap
}

// resumeSet records the continuation of the child at index in the row y.
func resumeSet(resume *ResumeAt, row, index int, value ResumeAt) {
	if *resume == nil {
		*resume = ResumeAt{}
	}
	inner := (*resume)[row]
	if inner == nil {
		inner = ResumeAt{}
		(*resume)[row] = inner
	}
	inner[index] = value
}

// rowChild is a laid out item and the column it starts in.
type rowChild struct {
	x   int
	box boxes.Box
}

// run lays out the items of the fragment that fits on the page, and sets the
// continuation of the rest (CSS Grid 1 §12.6 and CSS Fragmentation 3 §4).
func (g *gridFragment) run() BlockResult {
	ctx := g.ctx
	box := g.box
	b := box.Base()
	style := b.Style
	skip := g.opts.SkipStack
	bottomSpace := g.opts.BottomSpace
	hasSkip := len(skip) != 0
	rowSizes := g.rowSizes

	// Find the row where the fragment resumes.
	firstSkipRow, lastSkipRow := 0, 0
	skipHeight := 0.0
	extraSkipHeight := 0.0
	if hasSkip {
		first := true
		for row := range skip {
			if first || row < firstSkipRow {
				firstSkipRow = row
			}
			if first || row > lastSkipRow {
				lastSkipRow = row
			}
			first = false
		}
		skipHeight = stacked(rowSizes, 0, lastSkipRow, g.rowGap)
		for j, child := range g.children {
			if !g.placed.has(j) {
				continue
			}
			p := *g.placed.slots[j]
			advancement, found := g.grid.Advancements.Get([2]int{p.x, p.y})
			if !found {
				continue
			}
			span := spanOf(gridLineOf(child.Base().Style.GridRowStart()))
			spanHeight := stacked(rowSizes, p.y, p.y+span, g.rowGap)
			index := slicesIndex(g.placed.order, j)
			width := sumOf(negativeSlice(g.colSizes, p.x, p.x+p.width))
			c := child.DeepCopy()
			c.Base().PositionX, c.Base().PositionY = 0, 0
			var childSkip ResumeAt
			if inner, ok := skip[p.y]; ok {
				childSkip = inner[index]
			}
			parent := gridAnonymousBlock(g.containing, g.containing)
			parent.Base().PositionX, parent.Base().PositionY = 0, 0
			parent.Base().Width = units.F(width)
			parent.Base().Height = units.F(0)
			laid := gridItemLayout(ctx, c, parent, blockOptions{BottomSpace: math.Inf(-1), SkipStack: childSkip}, false)
			advance := spanHeight
			if laid.Box != nil {
				advance -= laid.Box.Base().MarginHeight()
			}
			if advance < advancement {
				extraSkipHeight = max(extraSkipHeight, advancement-advance)
			}
		}
		// The last row advances by the first advancement recorded for it, in
		// the order the previous page recorded them.
		advanced := false
		for _, key := range g.grid.Advancements.Keys() {
			if key[1] != lastSkipRow {
				continue
			}
			advancement, _ := g.grid.Advancements.Get(key)
			skipHeight += advancement
			advanced = true
			break
		}
		if advanced {
			skipHeight -= extraSkipHeight
		} else {
			extraSkipHeight = 0
		}
	}
	totalHeight := stacked(rowSizes, lastSkipRow, len(rowSizes), g.rowGap)

	// The items that are drawn on this page.
	var thisPage []int
	addPageChildren := func(maxRow int) {
		for j := range g.children {
			if !g.placed.has(j) {
				continue
			}
			y := g.placed.slots[j].y
			if !(firstSkipRow <= y && y < maxRow) {
				continue
			}
			if !hasSkip {
				thisPage = append(thisPage, j)
			} else if y > lastSkipRow {
				thisPage = append(thisPage, j)
			} else if inner, ok := skip[y]; ok {
				if _, in := inner[j]; inner == nil || in {
					thisPage = append(thisPage, j)
				}
			}
		}
	}

	// The bottoms of the rows, where the fragment breaks.
	rowLines := append(slicesFromRow(g.rowsPositions, firstSkipRow+1),
		b.ContentBoxY()+totalHeight)
	var resumeAt ResumeAt
	resumeRow := 0
	hasResumeRow := false
	pageIsEmpty := g.pageIsEmpty
	broke := false
	for k, rowY := range rowLines {
		i := firstSkipRow + k
		if !ctx.OverflowsPage(bottomSpace, rowY-skipHeight) {
			pageIsEmpty = false
			continue
		}
		resumeRow = i
		hasResumeRow = true
		// Only an item on a page that was not empty can move: an unbreakable
		// grid alone on its page is rendered and overflows.
		if style.BreakInside() == "avoid" && !g.pageIsEmpty {
			ctx.FinishBFC(nil)
			return BlockResult{NextPage: PageBreak{Break: "any"}}
		}
		if rb := g.breaks[i]; rb != nil && rb.inside == "avoid" && !pageIsEmpty {
			if resumeRow == 0 {
				ctx.FinishBFC(nil)
				return BlockResult{NextPage: PageBreak{Break: "any"}}
			}
			addPageChildren(resumeRow)
			resumeAt = ResumeAt{resumeRow: nil}
		} else {
			addPageChildren(resumeRow + 1)
		}
		broke = true
		break
	}
	if !broke {
		addPageChildren(math.MaxInt)
	}
	if b.Height.Auto {
		end := len(rowSizes)
		if hasResumeRow {
			end = resumeRow
		}
		b.Height = units.F(stacked(rowSizes, 0, end, g.rowGap) - skipHeight)
	}

	// Lay out the items of the page.
	justifyItems := style.JustifyItems()
	alignItems := style.AlignItems()
	var newChildren []boxes.Box
	newChildrenByRow := map[int][]rowChild{}
	// The baseline is the one of the first row that has an item, and
	// baselineRow is that row.
	var baseline *float64
	baselineRow := math.MaxInt
	nextPage := PageBreak{Break: "any"}
	childContentHeight := 0.0
	for _, j := range thisPage {
		child := g.children[j]
		p := *g.placed.slots[j]
		x, y, w, h := p.x, p.y, p.width, p.height
		index := j
		var childSkip ResumeAt
		if hasSkip && len(skip[y]) != 0 {
			if v, ok := skip[y][index]; ok {
				childSkip = v
			} else {
				childSkip = ResumeAt{len(boxes.ChildrenOf(child)): nil}
			}
		}

		c := deepCopyMeasured(ctx, child)
		cb := c.Base()
		cb.PositionX = wrapValueAt(g.columnsPositions, x)
		cb.PositionY = wrapValueAt(g.rowsPositions, y) - skipHeight
		resolveSizes(ctx, c, containingBlockOf(box))
		width := sumOf(negativeSlice(g.colSizes, x, x+w)) + float64(w-1)*g.columnGap
		height := sumOf(negativeSlice(rowSizes, y, y+h)) + float64(h-1)*g.rowGap
		if hasSkip {
			if advancement, found := g.grid.Advancements.Get([2]int{x, y}); found {
				cb.PositionY += advancement - extraSkipHeight
				height -= advancement - extraSkipHeight
			}
		}

		// Auto margins of items are zero, until auto margin layout is done.
		for _, margin := range []*units.MaybeFloat{&cb.MarginTop, &cb.MarginRight, &cb.MarginBottom, &cb.MarginLeft} {
			if margin.Auto {
				*margin = units.F(0)
			}
		}
		childBorderWidth := width - (cb.MarginLeft.V + cb.MarginRight.V)
		childContentWidth := childBorderWidth - (cb.BorderLeftWidth + cb.PaddingLeft + cb.BorderRightWidth + cb.PaddingRight)
		childBorderHeight := height - cb.MarginBottom.V
		childContentHeight = childBorderHeight - (cb.BorderBottomWidth + cb.PaddingBottom)
		if len(childSkip) == 0 || c.Base().Style.BoxDecorationBreak() == "clone" {
			childBorderHeight -= cb.MarginTop.V
			childContentHeight -= cb.MarginTop.V + cb.BorderTopWidth + cb.PaddingTop
		}

		// Stretch the items that are not sized, as justify-self and align-self
		// say (CSS Box Alignment 3 §6.1).
		justifySelf := c.Base().Style.JustifySelf()
		if anyKeyword(justifySelf, "auto") {
			justifySelf = justifyItems
		}
		if anyKeyword(justifySelf, "normal", "stretch") && c.Base().Style.Width().IsAuto() {
			size := childBorderWidth
			if c.Base().Style.BoxSizing() == "content-box" {
				size = childContentWidth
			}
			c = styledCopy(c, styleOverride{props.PropWidth, props.Px(size)})
		}
		alignSelf := c.Base().Style.AlignSelf()
		if anyKeyword(alignSelf, "auto") {
			alignSelf = alignItems
		}
		if anyKeyword(alignSelf, "normal", "stretch") && c.Base().Style.Height().IsAutoSize() {
			size := childBorderHeight
			if c.Base().Style.BoxSizing() == "content-box" {
				size = childContentHeight
			}
			c = styledCopy(c, styleOverride{props.PropHeight, props.Px(size)})
		}

		parent := gridAnonymousBlock(box, g.containing)
		parent.Base().PositionX = c.Base().PositionX
		parent.Base().PositionY = c.Base().PositionY
		parent.Base().Width = units.F(width)
		parent.Base().Height = units.F(height)
		laid := gridItemLayout(ctx, c, parent, blockOptions{
			BottomSpace: bottomSpace,
			SkipStack:   childSkip,
			PageIsEmpty: pageIsEmpty,
			Positioned:  g.positioned,
		}, true)
		newChild := laid.Box
		if newChild == nil {
			resumeSet(&resumeAt, y, index, nil)
			continue
		}

		broken := false
		span := spanOf(gridLineOf(c.Base().Style.GridRowStart()))
		if len(laid.ResumeAt) != 0 {
			broken = true
		} else if hasResumeRow && y+span >= resumeRow+1 {
			broken = true
		}
		if broken {
			if resumeAt == nil {
				resumeAt = ResumeAt{}
			}
			if _, ok := resumeAt[y]; !ok {
				resumeAt[y] = ResumeAt{}
			}
		}
		if len(laid.ResumeAt) != 0 {
			resumeSet(&resumeAt, y, index, laid.ResumeAt)
		} else if broken {
			previous := 0
			for k := range childSkip {
				previous = max(previous, k)
			}
			if !pageIsEmpty {
				resumeSet(&resumeAt, y, index, ResumeAt{previous + len(boxes.ChildrenOf(newChild)): nil})
			}
		}
		pageIsEmpty = false

		nb := newChild.Base()
		if anyKeyword(justifySelf, "normal", "stretch") {
			nb.Width = units.F(max(childContentWidth, nb.Width.V))
		} else {
			if nb.Style.Width().IsAuto() {
				nb.Width = units.F(maxContentWidth(ctx, newChild, false))
			}
			diff := childContentWidth - nb.Width.V
			switch {
			case anyKeyword(justifySelf, "center"):
				newChild.Translate(diff/2, 0, false)
			case anyKeyword(justifySelf, "right", "end", "flex-end", "self-end"):
				newChild.Translate(diff, 0, false)
			}
		}
		if anyKeyword(alignSelf, "normal", "stretch") {
			nb.Height = units.F(max(childContentHeight, nb.Height.V))
		} else {
			diff := childContentHeight - nb.Height.V
			switch {
			case anyKeyword(alignSelf, "center"):
				newChild.Translate(0, diff/2, false)
			case anyKeyword(alignSelf, "end", "flex-end", "self-end"):
				newChild.Translate(0, diff, false)
			}
		}

		newChildren = append(newChildren, newChild)
		newChildrenByRow[y] = append(newChildrenByRow[y], rowChild{x: x, box: newChild})
		if y < baselineRow {
			if found := findInFlowBaseline(newChild, false); found != nil {
				baseline, baselineRow = found, y
			}
		}
	}

	// Abort the whole fragment when no item fits.
	if len(thisPage) != 0 && len(newChildren) == 0 {
		ctx.FinishBFC(nil)
		return BlockResult{NextPage: nextPage}
	}

	oldAdvancements := g.grid.Advancements.Clone()
	if g.grid.Advancements == nil {
		g.grid.Advancements = boxes.NewGridAdvancements()
	}
	advancements := g.grid.Advancements
	advancements.Clear()
	newBox := g.container.CopyWithChildren(newChildren)
	nb := newBox.Base()
	if isInlineGrid(box) {
		// The baseline is the first one of the first row, or 0 without one.
		value := 0.0
		if baseline != nil {
			value = *baseline
		}
		nb.Baseline = &value
	}

	if style.Position().Keyword == "relative" {
		for _, placeholder := range g.positioned.Absolute {
			absoluteLayout(ctx, placeholder, newBox, &g.positioned.Fixed, bottomSpace, nil)
		}
	}
	cbNew := containingBlock{Width: nb.Width, Height: nb.Height}
	for _, child := range boxes.ChildrenOf(newBox) {
		relativePositioning(child, cbNew)
	}

	if len(resumeAt) == 0 {
		ctx.FinishBFC(nil)
		return BlockResult{Box: newBox, ResumeAt: resumeAt, NextPage: nextPage, AdjoiningMargins: &marginList{}}
	}

	// The rows that break keep their bottom at the bottom of the page, and
	// keep their advancement for the next page. Without a page bottom, as
	// for an inline-level grid split by a forced break inside an item, there
	// is no blank space to fill: the boxes keep the height of their
	// content, as block containers do, instead of an infinite one that no
	// line or page can hold.
	fillPage := !math.IsInf(bottomSpace, -1)
	hasRows := len(newChildrenByRow) != 0
	lastPageRow := maxKeyOf(newChildrenByRow)
	nextFirstRow, nextLastRow := minKeyOf(resumeAt), maxKeyOf(resumeAt)
	extraAdvancement := 0.0
	for y := lastPageRow; hasRows && y >= nextFirstRow; y-- {
		for _, rc := range newChildrenByRow[y] {
			child := rc.box
			cbase := child.Base()
			span := spanOf(gridLineOf(child.Base().Style.GridRowStart()))
			if y+span < lastPageRow+1 {
				continue
			}
			broken := y+span >= nextLastRow+1
			if broken && cbase.Style.BoxDecorationBreak() != "clone" {
				cbase.RemoveDecoration(false, true)
			}
			if fillPage {
				cbase.Height = units.F(max(0, ctx.PageBottom-bottomSpace-cbase.PositionY-
					cbase.MarginTop.V-cbase.BorderTopWidth-cbase.PaddingTop-
					cbase.MarginBottom.V-cbase.BorderBottomWidth-cbase.PaddingBottom))
			}
			key := [2]int{rc.x, y}
			if broken {
				height := cbase.MarginHeight()
				if old, ok := oldAdvancements.Get(key); ok {
					height += old - extraSkipHeight
				}
				advancements.Set(key, height)
			} else {
				extraAdvancement = max(extraAdvancement, cbase.Height.V-childContentHeight)
			}
		}
	}
	if extraAdvancement != 0 {
		for _, key := range advancements.Keys() {
			height, _ := advancements.Get(key)
			advancements.Set(key, height-extraAdvancement)
		}
	}

	if fillPage {
		nb.Height = units.F(ctx.PageBottom - bottomSpace - nb.PositionY - nb.MarginTop.V -
			nb.BorderTopWidth - nb.PaddingTop)
	}
	if nb.Style.BoxDecorationBreak() != "clone" {
		nb.RemoveDecoration(false, true)
		if fillPage {
			nb.Height.V -= nb.MarginBottom.V + nb.BorderBottomWidth + nb.PaddingBottom
		}
	}
	ctx.FinishBFC(nil)
	return BlockResult{Box: newBox, ResumeAt: resumeAt, NextPage: nextPage, AdjoiningMargins: &marginList{}}
}

// slicesFromRow returns the values from the index from on, clamped.
func slicesFromRow(values []float64, from int) []float64 {
	return negativeSlice(values, from, len(values))
}

// maxKeyOf and minKeyOf return the largest and the smallest row of a set of
// rows, which must not be empty.
func maxKeyOf[V any](rows map[int]V) int {
	largest := math.MinInt
	for y := range rows {
		largest = max(largest, y)
	}
	return largest
}

func minKeyOf[V any](rows map[int]V) int {
	smallest := math.MaxInt
	for y := range rows {
		smallest = min(smallest, y)
	}
	return smallest
}

// slicesIndex returns the position of v in values, or -1.
func slicesIndex(values []int, v int) int {
	return slices.Index(values, v)
}

// measureGridItem lays out a copy of a grid item at the top of parent, an
// area of a row being sized, and returns its margin height, or false when it
// makes no box.
func measureGridItem(ctx *Context, item, parent boxes.Box) (float64, bool) {
	key, cacheable := measureKeyOf(ctx, measureGridRow, item, parent, nil, math.Inf(-1), blockOptions{})
	// The copy is laid out at the top of the area.
	key.numbers[keyPositionX], key.numbers[keyPositionY] = 0, 0
	measured := cachedMeasure(ctx, key, cacheable, func() measureResult {
		c := deepCopyMeasured(ctx, item)
		c.Base().PositionX, c.Base().PositionY = 0, 0
		laid := gridItemLayout(ctx, c, parent, blockOptions{BottomSpace: math.Inf(-1)}, false)
		if laid.Box == nil {
			return measureResult{}
		}
		return measureResult{laid: true, a: laid.Box.Base().MarginHeight()}
	})
	return measured.a, measured.laid
}

// gridItemLayout lays out a grid item in the formatting context of its grid
// area, so that its floats stay inside it. When grow is set, the area grows to
// include the floats, as an auto-height root does (CSS 2 §10.6.7).
func gridItemLayout(ctx *Context, item, area boxes.Box, opts blockOptions, grow bool) BlockResult {
	ctx.CreateBFC(area, nil)
	laid := blockLevelLayout(ctx, item, area, opts)
	if grow {
		ctx.FinishBFC(area)
	} else {
		ctx.FinishBFC(nil)
	}
	return laid
}

// gridBlockSkip returns the continuation of a grid container laid out as a
// block from skip, its continuation as a grid: the first of its children
// placed in the rows left for the next fragments. Items that span these
// rows from earlier ones are left out, and items placed in these rows
// before children of earlier ones are drawn again.
func gridBlockSkip(skip ResumeAt, original, children []boxes.Box, placed *gridPlacements) (ResumeAt, bool) {
	firstRow, found := 0, false
	for row := range skip {
		if !found || row < firstRow {
			firstRow, found = row, true
		}
	}
	if !found {
		return nil, false
	}
	position := make(map[boxes.Box]int, len(original))
	for i, child := range original {
		position[child] = i
	}
	first := len(original)
	for j, child := range children {
		if !placed.has(j) || placed.slots[j].y < firstRow {
			continue
		}
		if i, ok := position[child]; ok {
			first = min(first, i)
		}
	}
	if first == len(original) {
		return nil, false
	}
	return ResumeAt{first: nil}, true
}
