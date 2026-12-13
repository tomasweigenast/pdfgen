package tags

import (
	"log/slog"
	"slices"
	"strconv"
	"strings"

	nethtml "golang.org/x/net/html"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// standardNamespace is the namespace of the standard structure types of PDF
// 2.0 (ISO 32000-2 §14.8.6).
const standardNamespace = "http://iso.org/pdf2/ssn"

// SetPageEntries sets the entries that the page dictionary of a tagged page
// needs: the tab order following the structure and the key of the page,
// its index number, in the parent tree (ISO 32000-1 §14.7.4.4).
func SetPageEntries(page *writer.Dict, number int) {
	page.Set("Tabs", writer.Name("S"))
	page.Set("StructParents", writer.Int(number))
}

// Page is a page to tag.
type Page struct {
	// Box is the page box, whose tree gives the structure.
	Box *boxes.PageBox
	// Marks are the marked-content sequences that drawing the page opened.
	Marks *stream.Tags
	// Links and Widgets are the references of the link and widget
	// annotations of the page, by box.
	Links, Widgets map[*boxes.BoxFields]writer.Ref
}

// Add builds the structure tree of file from the box trees of pages, which
// were drawn as pages of file in the same order, and sets the catalog entries
// of tagged PDF (ISO 32000-1 §14.7 and §14.8). The structure elements use the
// standard namespace of PDF 2.0 when pdfVersion is 2.0 or later.
//
// Every marked-content sequence and every annotation of the boxes gets an
// entry in the parent tree: the sequences under the index of their page, the
// annotations under the keys that follow.
func Add(logger *slog.Logger, file *writer.PDF, pages []Page, pdfVersion string) {
	parentTree := writer.NewDict()
	root := writer.NewDict(
		"Type", writer.Name("StructTreeRoot"),
		"ParentTree", file.Add(parentTree),
	)
	rootRef := file.Add(root)
	document := &element{
		tag:  "Document",
		dict: writer.NewDict("Type", writer.Name("StructElem"), "S", writer.Name("Document"), "K", writer.Array{}, "P", rootRef),
	}
	document.ref = file.Add(document.dict)
	root.Set("K", writer.Array{document.ref})
	file.Catalog().Set("StructTreeRoot", rootRef)

	// Versions are validated as one digit, a dot and one digit, and empty
	// means 1.7.
	if pdfVersion >= "2.0" {
		namespace := file.Add(writer.NewDict(
			"Type", writer.Name("Namespace"),
			"NS", writer.Text(standardNamespace),
		))
		root.Set("Namespaces", writer.Array{namespace})
		document.dict.Set("NS", namespace)
	}

	b := &builder{log: logger, file: file, document: document, cells: map[*boxes.BoxFields]*writer.Dict{}}
	pageRefs := file.PageRefs()
	var nums writer.Array
	for i, page := range pages {
		if page.Marks == nil {
			page.Marks = &stream.Tags{}
		}
		b.page = page
		b.mcids = make([]writer.Object, page.Marks.Count())
		if page.Box != nil && i < len(pageRefs) {
			b.pageRef = pageRefs[i]
			b.addKids(document, b.build(page.Box, document))
		}
		for mcid, ref := range b.mcids {
			if ref == nil {
				// Content marked for a box missing from the tree of the
				// page has no structure element.
				b.mcids[mcid] = writer.Null{}
			}
		}
		nums = append(nums, writer.Int(i), writer.Array(b.mcids))
		if len(b.pageForms) > 0 {
			parents := file.Add(writer.Array(b.mcids))
			for _, ref := range b.pageForms {
				b.forms = append(b.forms, form{ref, parents})
			}
			b.pageForms = nil
		}
	}
	for _, e := range b.elements {
		e.dict.Set("K", e.kids)
	}
	document.dict.Set("K", document.kids)

	for i, a := range b.annotations {
		key := writer.Int(len(pages) + i)
		nums = append(nums, key, a.parent)
		if annot, ok := file.Object(a.annotation); ok {
			if d, ok := annot.(*writer.Dict); ok {
				d.Set("StructParent", key)
			}
		}
	}
	for i, f := range b.forms {
		key := writer.Int(len(pages) + len(b.annotations) + i)
		nums = append(nums, key, f.parents)
		if obj, ok := file.Object(f.form); ok {
			if st, ok := obj.(*writer.Stream); ok && st.Dict != nil {
				st.Dict.Set("StructParents", key)
			}
		}
	}
	parentTree.Set("Nums", nums)

	catalog := file.Catalog()
	catalog.Set("ViewerPreferences", writer.NewDict("DisplayDocTitle", writer.Bool(true)))
	catalog.Set("MarkInfo", writer.NewDict("Marked", writer.Bool(true)))
	if _, ok := catalog.Get("Lang"); !ok {
		logging.Errorf(logger, `Missing required "lang" attribute at the root of the document`)
		catalog.Set("Lang", writer.Text(""))
	}
}

// element is a structure element being built.
type element struct {
	tag  string
	dict *writer.Dict
	ref  writer.Ref
	// kids are the children of the element: references of structure
	// elements and of marked-content references, and marked-content
	// identifiers. They become its /K once the tree is complete, as nested
	// lists insert elements among the kids of the elements around them.
	kids writer.Array
}

// form is a group holding marked content, with the parents of the
// sequences of its page, by marked-content identifier: the identifiers are
// unique in a page and the groups drawn on it.
type form struct {
	form, parents writer.Ref
}

// annotation is an annotation that needs a key in the parent tree, with the
// structure element it belongs to.
type annotation struct {
	parent, annotation writer.Ref
}

// builder builds the structure elements of the pages of a file.
type builder struct {
	// log receives the errors about the structure; nil means
	// logging.Logger.
	log      *slog.Logger
	file     *writer.PDF
	document *element
	elements []*element

	// page and pageRef are the page being tagged and its reference; mcids
	// holds the structure element of each of its marked-content sequences.
	page    Page
	pageRef writer.Ref
	mcids   []writer.Object
	// pageForms are the groups of the page that hold marked content, which
	// need a key in the parent tree; forms are those of all the pages, with
	// the parents of their sequences.
	pageForms []writer.Ref
	formSeen  map[writer.Ref]bool
	forms     []form

	// cells holds the structure elements of the table cells, to link data
	// cells to their headers.
	cells map[*boxes.BoxFields]*writer.Dict
	// annotations are the annotations of the boxes, in tree order.
	annotations []annotation
}

// addKids appends the references of elements to the kids of e.
func (b *builder) addKids(e *element, elements []*element) {
	for _, kid := range elements {
		e.kids = append(e.kids, kid.ref)
	}
}

// newElement adds a structure element of type tag, child of parent, on the
// current page.
func (b *builder) newElement(tag string, parent *element) *element {
	e := &element{
		tag: tag,
		dict: writer.NewDict(
			"Type", writer.Name("StructElem"),
			"S", writer.Name(tag),
			"K", writer.Array{},
			"Pg", b.pageRef,
			"P", parent.ref,
		),
	}
	e.ref = b.file.Add(e.dict)
	b.elements = append(b.elements, e)
	return e
}

// setParent records that the marked-content sequence mcid belongs to the
// structure element at ref. It returns false for a sequence that is not
// part of the page or already belongs to an element.
func (b *builder) setParent(mcid int, ref writer.Ref) bool {
	if mcid < 0 || mcid >= len(b.mcids) || b.mcids[mcid] != nil {
		return false
	}
	b.mcids[mcid] = ref
	return true
}

// build adds the structure elements of box, which belong to parent, and
// returns those that are children of parent. Some boxes have no element of
// their own: their children's elements are returned instead.
func (b *builder) build(box boxes.Box, parent *element) []*element {
	if ph, ok := box.(*boxes.AbsolutePlaceholder); ok {
		box = ph.Box
	}
	if box == nil {
		return nil
	}
	f := box.Base()
	tag := StructureType(f.ElementTag, f.Element != nil)
	if alt, ok := drawnAsImage(box); ok {
		// Boxes laid out apart and drawn as images, as tables in vertical
		// documents, are figures whose description is their text.
		e := b.newElement("Figure", parent)
		x1, y1 := box.ContentBoxX(), box.ContentBoxY()
		e.dict.Set("A", writer.NewDict(
			"O", writer.Name("Layout"),
			"BBox", writer.Array{writer.Real(x1), writer.Real(y1), writer.Real(x1 + f.Width.V), writer.Real(y1 + f.Height.V)},
		))
		e.dict.Set("Alt", writer.Text(alt))
		for _, mark := range b.page.Marks.Take(box) {
			if b.setParent(mark.MCID, e.ref) {
				e.kids = append(e.kids, b.contentItem(mark))
			}
		}
		return []*element{e}
	}

	switch {
	case f.Element != nil && (f.ElementTag == "html" || f.ElementTag == "body") || box.Kind() == boxes.KindPage:
		// The page and the root and body elements have no element of their
		// own. Their line boxes do.
		if _, ok := box.(boxes.Parent); ok && box.Kind() != boxes.KindLine {
			var out []*element
			for _, child := range boxes.ChildrenOf(box) {
				built := b.build(child, parent)
				if parent == b.document {
					// The elements of the document come in tree order: each
					// one follows the lists hoisted out of the previous ones.
					b.addKids(parent, built)
				} else {
					out = append(out, built...)
				}
			}
			return out
		}
	case box.Kind() == boxes.KindMargin:
		// Margin boxes are not part of the structure, but their content is
		// marked: give it elements out of the tree. Tagging it as artifacts
		// in the tree is only allowed by PDF 2.0.
		for _, child := range boxes.ChildrenOf(box) {
			b.build(child, parent)
		}
		return nil
	case tag == "TD" || tag == "TH":
		// The anonymous blocks of a cell belong to the cell.
		if parent.tag == "TD" || parent.tag == "TH" {
			tag = "NonStruct"
		}
	case tag == "LI":
		switch {
		case parent.tag == "LI":
			// The anonymous block of a list item is its body.
			tag = "LBody"
		case parent.tag == "LBody":
			tag = "NonStruct"
		case f.ElementTag == "dt" || f.ElementTag == "dd" || f.ElementTag == "li" && !hasBullet(f):
			// Items without a label are a body wrapped in an item.
			item := b.newElement("LI", parent)
			for _, kid := range b.buildElement(box, item, "LBody") {
				item.kids = append(item.kids, kid.ref)
			}
			return []*element{item}
		}
	}
	return b.buildElement(box, parent, tag)
}

// hasBullet reports whether the box of a li element is a list item with a
// marker.
func hasBullet(f *boxes.BoxFields) bool {
	listItem := false
	for _, k := range f.Style.Display() {
		if k == "list-item" {
			listItem = true
		}
	}
	t := f.Style.ListStyleType()
	return listItem && !(t.Kind == props.ListStyleKeyword && t.Name == "none")
}

// buildElement adds the structure element of type tag of box, child of
// parent, with the elements of its descendants, and returns it.
func (b *builder) buildElement(box boxes.Box, parent *element, tag string) []*element {
	e := b.newElement(tag, parent)
	f := box.Base()
	children := boxes.ChildrenOf(box)
	annotated := f

	switch {
	case tag == "Figure" && f.Element != nil:
		x1, y1 := box.ContentBoxX(), box.ContentBoxY()
		e.dict.Set("A", writer.NewDict(
			"O", writer.Name("Layout"),
			"BBox", writer.Array{writer.Real(x1), writer.Real(y1), writer.Real(x1 + f.Width.V), writer.Real(y1 + f.Height.V)},
		))
		if alt, ok := alternateText(f.Element); ok {
			if alt != "" {
				e.dict.Set("Alt", writer.Text(alt))
			}
		} else if alt := f.Element.Get("alt"); alt != "" {
			e.dict.Set("Alt", writer.Text(alt))
		} else {
			src, ok := f.Element.Lookup("src")
			if !ok {
				src = "unknown"
			}
			logging.Errorf(b.log, `Image "%s" has no required alt description`, src)
		}
	case tag == "Table":
		// The element of a table wraps the table and its captions.
		if f.IsTableWrapper {
			if table := boxes.GetWrappedTable(box); table != nil {
				annotated = table.Base()
				children = nil
				for _, child := range boxes.ChildrenOf(box) {
					if child == boxes.Box(table) {
						children = append(children, boxes.ChildrenOf(table)...)
					} else {
						children = append(children, child)
					}
				}
			}
		}
	case tag == "TH" || tag == "TD":
		attributes := writer.NewDict("O", writer.Name("Table"))
		colspan, rowspan := spans(box)
		if colspan != 1 {
			attributes.Set("ColSpan", writer.Int(colspan))
		}
		if rowspan != 1 {
			attributes.Set("RowSpan", writer.Int(rowspan))
		}
		e.dict.Set("A", attributes)
		b.cells[f] = e.dict
	}

	if annot, ok := b.page.Links[annotated]; ok {
		objr := b.file.Add(writer.NewDict(
			"Type", writer.Name("OBJR"),
			"Obj", annot,
			"Pg", b.pageRef,
		))
		b.annotations = append(b.annotations, annotation{e.ref, annot})
		e.kids = append(e.kids, objr)
	}
	if annot, ok := b.page.Widgets[annotated]; ok {
		objr := b.file.Add(writer.NewDict(
			"Type", writer.Name("OBJR"),
			"Obj", annot,
			"Pg", b.pageRef,
		))
		form := &element{tag: "Form", dict: writer.NewDict(
			"Type", writer.Name("StructElem"),
			"S", writer.Name("Form"),
			"K", writer.Array{objr},
			"Pg", b.pageRef,
			"P", e.ref,
		)}
		form.ref = b.file.Add(form.dict)
		b.annotations = append(b.annotations, annotation{form.ref, annot})
		e.kids = append(e.kids, form.ref)
	}

	for _, child := range children {
		inline := []boxes.Box{child}
		if child.Kind() == boxes.KindLine {
			inline = boxes.ChildrenOf(child)
		}
		for _, child := range inline {
			if text, ok := child.(*boxes.TextBox); ok {
				b.addText(e, text)
				continue
			}
			// HTML nests lists in list items, PDF in lists.
			childParent := e
			if e.tag == "LI" && (child.Base().ElementTag == "ul" || child.Base().ElementTag == "ol") {
				childParent = parent
			}
			// Elements built for the child go before the ones its
			// descendants add to the same parent, such as nested lists.
			at := len(childParent.kids)
			built := b.build(child, childParent)
			refs := make([]writer.Object, len(built))
			for i, c := range built {
				refs[i] = c.ref
			}
			childParent.kids = slices.Insert(childParent.kids, at, refs...)
		}
	}

	if isReplaced(box) {
		for _, mark := range b.page.Marks.Take(box) {
			if b.setParent(mark.MCID, e.ref) {
				e.kids = append(e.kids, b.contentItem(mark))
			}
		}
	}

	if tag == "Table" {
		b.linkHeaders(e, children)
	}
	return []*element{e}
}

// addText adds the marked content of a text box to e: directly to a link,
// in a structure element of its own otherwise.
func (b *builder) addText(e *element, text *boxes.TextBox) {
	for _, mark := range b.page.Marks.Take(text) {
		if e.tag == "Link" {
			if b.setParent(mark.MCID, e.ref) {
				e.kids = append(e.kids, b.contentItem(mark))
			}
			continue
		}
		if mark.MCID < 0 || mark.MCID >= len(b.mcids) || b.mcids[mark.MCID] != nil {
			continue
		}
		kid := b.newElement(mark.Tag, e)
		kid.kids = writer.Array{b.contentItem(mark)}
		b.setParent(mark.MCID, kid.ref)
		e.kids = append(e.kids, kid.ref)
	}
}

// contentItem returns the kid of a structure element that refers to a
// marked-content sequence: its identifier for the content of the page, a
// marked-content reference to the form for the content of a group (ISO
// 32000-1 §14.7.4.3).
func (b *builder) contentItem(mark stream.Mark) writer.Object {
	if mark.Form == nil {
		return writer.Int(mark.MCID)
	}
	ref := mark.Form.Ref()
	if _, ok := b.file.Object(ref); !ok {
		return writer.Int(mark.MCID)
	}
	if !b.formSeen[ref] {
		if b.formSeen == nil {
			b.formSeen = map[writer.Ref]bool{}
		}
		b.formSeen[ref] = true
		b.pageForms = append(b.pageForms, ref)
	}
	return writer.NewDict("Type", writer.Name("MCR"), "MCID", writer.Int(mark.MCID), "Stm", ref)
}

// isReplaced reports whether box is a replaced box.
func isReplaced(box boxes.Box) bool {
	k := box.Kind()
	return k == boxes.KindBlockReplaced || k == boxes.KindInlineReplaced
}

// spans returns the number of columns and rows a table cell spans, 1 and 1
// for other boxes.
func spans(box boxes.Box) (colspan, rowspan int) {
	if cell, ok := box.(*boxes.TableCellBox); ok {
		return cell.ColSpan, cell.RowSpan
	}
	return 1, 1
}

// drawnAsImage returns the description of a box laid out apart and drawn as
// an image, and whether box is one.
func drawnAsImage(box boxes.Box) (string, bool) {
	r, ok := box.(boxes.Replaced)
	if !ok {
		return "", false
	}
	image, ok := r.ReplacedBase().Replacement.(interface{ AlternateText() string })
	if !ok {
		return "", false
	}
	return image.AlternateText(), true
}

// alternateText returns the text of the first title child of an svg element.
// ok is false for other elements.
func alternateText(e *html.Element) (text string, ok bool) {
	if e.Namespace() != html.SVGNamespace || e.LocalName() != "svg" {
		return "", false
	}
	for _, child := range e.Children() {
		if child.Namespace() == html.SVGNamespace && child.LocalName() == "title" {
			return leadingText(child), true
		}
	}
	return "", true
}

// leadingText returns the text of e before its first child element.
func leadingText(e *html.Element) string {
	var b strings.Builder
	for c := e.Node().FirstChild; c != nil && c.Type != nethtml.ElementNode; c = c.NextSibling {
		if c.Type == nethtml.TextNode {
			b.WriteString(c.Data)
		}
	}
	return b.String()
}

// linkHeaders gives an identifier to the header cells of the table whose
// structure element is table and whose rows are among children and their
// descendants, and lists the identifiers of the headers of each data cell in
// its /Headers attribute (ISO 32000-1 §14.8.5.7). Headers with scope=row
// head the cells of their rows, the others the cells of their columns.
func (b *builder) linkHeaders(table *element, children []boxes.Box) {
	var rows []boxes.Box
	var collect func([]boxes.Box)
	collect = func(list []boxes.Box) {
		for _, child := range list {
			if child.Base().ElementTag == "tr" {
				rows = append(rows, child)
			} else {
				collect(boxes.ChildrenOf(child))
			}
		}
	}
	collect(children)

	// walk calls fn with the index of the row and of the column of each cell
	// of the rows, with the number of rows and columns it spans, at most
	// to the last row. A cell takes the first column of its row that no
	// cell of a previous row spans.
	walk := func(fn func(i, j, rowspan, colspan int, cell boxes.Box)) {
		// busyUntil maps a column to the first row that the cells spanning
		// rows above leave free in it.
		busyUntil := map[int]int{}
		for i, row := range rows {
			j := 0
			for _, cell := range boxes.ChildrenOf(row) {
				for busyUntil[j] > i {
					j++
				}
				colspan, rowspan := spans(cell)
				colspan, rowspan = max(colspan, 1), min(max(rowspan, 1), len(rows)-i)
				fn(i, j, rowspan, colspan, cell)
				for range colspan {
					busyUntil[j] = i + rowspan
					j++
				}
			}
		}
	}

	// Headers with scope=row head the cells of every row they span, the
	// others the cells of every column they span.
	columnHeaders := map[int][]writer.Object{}
	rowHeaders := map[int][]writer.Object{}
	walk(func(i, j, rowspan, colspan int, cell boxes.Box) {
		f := cell.Base()
		mark := b.cells[f]
		if f.Element == nil || f.ElementTag != "th" || mark == nil {
			return
		}
		key := writer.Text(strconv.Itoa(table.ref.Num) + "-" + strconv.Itoa(i) + "-" + strconv.Itoa(j))
		mark.Set("ID", key)
		if f.Element.Get("scope") == "row" {
			for span := range rowspan {
				rowHeaders[i+span] = append(rowHeaders[i+span], key)
			}
		} else {
			for span := range colspan {
				columnHeaders[j+span] = append(columnHeaders[j+span], key)
			}
		}
	})
	walk(func(i, j, rowspan, colspan int, cell boxes.Box) {
		f := cell.Base()
		mark := b.cells[f]
		if f.Element == nil || f.ElementTag != "td" || mark == nil {
			return
		}
		headers := writer.Array{}
		for span := range rowspan {
			headers = append(headers, rowHeaders[i+span]...)
		}
		for span := range colspan {
			headers = append(headers, columnHeaders[j+span]...)
		}
		if attributes, ok := mark.Get("A"); ok {
			if d, ok := attributes.(*writer.Dict); ok {
				d.Set("Headers", headers)
			}
		}
	})
}
