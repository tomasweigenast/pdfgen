package anchors

import (
	"math"
	"strconv"
	"strings"

	nethtml "golang.org/x/net/html"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// Field flags (ISO 32000-1 tables 226, 228, 229 and 231) and submit-form
// action flags (table 237).
const (
	flagPrint       = 1 << (3 - 1)
	flagMultiline   = 1 << (13 - 1)
	flagPassword    = 1 << (14 - 1)
	flagNoToggleOff = 1 << (15 - 1)
	flagRadio       = 1 << (16 - 1)
	flagPushButton  = 1 << (17 - 1)
	flagCombo       = 1 << (18 - 1)
	flagFileSelect  = 1 << (21 - 1)
	flagMultiSelect = 1 << (22 - 1)

	submitHTML = 1 << (3 - 1)
	submitGet  = 1 << (4 - 1)
)

// controlKind is the kind of field a control becomes.
type controlKind int

const (
	textControl controlKind = iota // text, password, file and others
	checkboxControl
	radioControl
	selectControl
	submitControl
)

func kindOf(e *html.Element) controlKind {
	typ, _ := e.Lookup("type")
	switch {
	case typ == "radio":
		return radioControl
	case typ == "checkbox":
		return checkboxControl
	case e.LocalName() == "select":
		return selectControl
	case typ == "submit" || e.LocalName() == "button":
		return submitControl
	}
	return textControl
}

// FormFaces returns the faces that the text and choice fields of forms show
// their values with. Their fonts are to be embedded whole, which their
// registry must know before the fonts are first used.
func FormFaces(forms []*Form) []*textfonts.Face {
	var faces []*textfonts.Face
	for _, form := range forms {
		for _, c := range form.Controls {
			f := c.Box.Base()
			if k := kindOf(f.Element); k != textControl && k != selectControl {
				continue
			}
			if face := controlFace(f); face != nil {
				faces = append(faces, face)
			}
		}
	}
	return faces
}

// controlFace returns the face that the font of the control selects first,
// or nil when there are no fonts.
func controlFace(f *boxes.BoxFields) *textfonts.Face {
	ctx := f.Style.Context()
	if ctx == nil || ctx.FontConfig == nil {
		return nil
	}
	return ctx.FontConfig.Query(f.Style.FontDescription(), string(f.Style.Lang()), ' ')
}

// AddForms turns the form controls of a page into fields of the interactive
// form of file (ISO 32000-1 §12.7): a widget annotation in the /Annots of the
// page, whose dictionary is page and reference pageRef, and an entry of the
// /Fields of the /AcroForm of the catalog for each control. Fields without a
// name are named after contents, the reference of the content stream of the
// page. The fields use the resources at resources and set their appearance
// with streams cloned from s. m maps CSS pixels of the page to PDF user
// space.
//
// widgets, when not nil, records the reference of the widget annotation of
// each control under its box, for tagged PDF.
func AddForms(file *writer.PDF, page *writer.Dict, pageRef, contents writer.Ref, forms []*Form,
	m matrix.Matrix, resources writer.Ref, s *stream.Stream, widgets BoxAnnotations) {
	count := 0
	for _, form := range forms {
		count += len(form.Controls)
	}
	if count == 0 {
		return
	}

	var annots writer.Array
	if a, ok := page.Get("Annots"); ok {
		annots, _ = a.(writer.Array)
	}
	acroForm := acroFormOf(file, resources)
	fields, _ := acroForm.Get("Fields")
	fieldRefs, _ := fields.(writer.Array)

	type radioKey struct {
		form *Form
		name string
	}
	type radioGroup struct {
		dict *writer.Dict
		ref  writer.Ref
		kids writer.Array
		opt  writer.Array
	}
	groups := map[radioKey]*radioGroup{}
	named := map[*Form]*namedFields{}

	i := -1
	for _, form := range forms {
		for _, control := range form.Controls {
			i++
			f := control.Box.Base()
			e := f.Element
			x1, y1 := m.TransformPoint(control.Rect[0], control.Rect[1])
			x2, y2 := m.TransformPoint(control.Rect[2], control.Rect[3])

			value, ok := e.Lookup("value")
			if !ok {
				value = "Yes"
			}
			name, ok := e.Lookup("name")
			if !ok {
				name = "unknown-" + strconv.Itoa(contents.Num) + "-" + strconv.Itoa(i)
			}
			humanName := humanName(form, e, name)
			// A smaller font size aligns the text within the box.
			fontSize := float64(f.Style.FontSize()) * 0.75
			color := f.Style.Color().Color
			fieldStream := s.Clone()
			fieldStream.SetColor(color, false)

			field := writer.NewDict(
				"Type", writer.Name("Annot"),
				"Subtype", writer.Name("Widget"),
				"Rect", writer.Array{writer.Real(x1), writer.Real(y1), writer.Real(x2), writer.Real(y2)},
				"P", pageRef,
				"F", flagPrint,
				"T", writer.Text(name),
				"TU", writer.Text(humanName),
			)
			var ref writer.Ref
			switch kind := kindOf(e); kind {
			case checkboxControl, radioControl:
				width, height := x2-x1, y1-y2
				var group *radioGroup
				key := "on"
				if kind == radioControl {
					k := radioKey{form, name}
					group = groups[k]
					if group == nil {
						group = &radioGroup{dict: writer.NewDict(
							"FT", writer.Name("Btn"),
							"Ff", flagNoToggleOff+flagRadio,
							"T", writer.Text(name),
							"TU", writer.Text(humanName),
							"V", writer.Name("Off"),
							"Kids", writer.Array{},
							"Opt", writer.Array{},
						)}
						group.ref = file.Add(group.dict)
						groups[k] = group
						fieldRefs = append(fieldRefs, group.ref)
					}
					key = strconv.Itoa(len(group.kids))
				}
				checkedRef := file.Add(checkedAppearance(s, kind, width, height, resources, color))

				_, checked := e.Lookup("checked")
				state := writer.Name("Off")
				if checked {
					state = writer.Name(key)
				}
				coordinates := make(writer.Array, len(color.Coordinates))
				for j, c := range color.Coordinates {
					coordinates[j] = writer.Real(c)
				}
				field.Set("FT", writer.Name("Btn"))
				field.Set("AS", state)
				field.Set("AP", writer.NewDict("N", writer.NewDict(writer.Name(key), checkedRef)))
				field.Set("MK", writer.NewDict("BC", coordinates))
				field.Set("Border", writer.Array{writer.Int(0), writer.Int(0), writer.Int(0)})
				ref = file.Add(field)
				if group != nil {
					field.Set("Parent", group.ref)
					if checked {
						group.dict.Set("V", state)
					}
					group.kids = append(group.kids, ref)
					group.opt = append(group.opt, writer.Text(value))
					group.dict.Set("Kids", group.kids)
					group.dict.Set("Opt", group.opt)
				} else {
					field.Set("V", state)
				}

			case selectControl:
				setFont(fieldStream, f, fontSize)
				var options writer.Array
				var selected []writer.Object
				for _, option := range e.Children() {
					optionValue := writer.Text(option.Get("value"))
					options = append(options, writer.Array{optionValue, writer.Text(leadingText(option))})
					if _, ok := option.Lookup("selected"); ok {
						selected = append(selected, optionValue)
					}
				}
				field.Set("FT", writer.Name("Ch"))
				field.Set("DA", appearanceString(fieldStream))
				field.Set("Opt", options)
				if _, ok := e.Lookup("multiple"); ok {
					field.Set("Ff", writer.Int(flagMultiSelect))
					field.Set("V", writer.Array(selected))
				} else {
					field.Set("Ff", writer.Int(flagCombo))
					var v writer.Object = writer.Text("")
					if len(selected) > 0 {
						v = selected[len(selected)-1]
					}
					field.Set("V", v)
				}
				ref = file.Add(field)

			case submitControl:
				// Only forms sent with GET to a valid URL get a button.
				if form.Box == nil {
					continue
				}
				formElement := form.Box.Base().Element
				action, ok := html.ParseURL(nil, formElement.Get("action"), "", true) // relative URLs are kept: nothing is logged
				if !ok || strings.ToLower(formElement.Get("method")) == "post" {
					continue
				}
				field.Set("FT", writer.Name("Btn"))
				field.Set("DA", appearanceString(fieldStream))
				field.Set("V", writer.Text(formElement.Get("value")))
				field.Set("Ff", writer.Int(flagPushButton))
				field.Set("A", writer.NewDict(
					"Type", writer.Name("Action"),
					"S", writer.Name("SubmitForm"),
					"F", writer.Text(action),
					"Fields", named[form].refs(),
					"Flags", submitHTML+submitGet,
				))
				ref = file.Add(field)

			default:
				setFont(fieldStream, f, fontSize)
				field.Set("FT", writer.Name("Tx"))
				field.Set("DA", appearanceString(fieldStream))
				field.Set("V", writer.Text(e.Get("value")))
				typ, _ := e.Lookup("type")
				switch {
				case e.LocalName() == "textarea":
					field.Set("Ff", writer.Int(flagMultiline))
					field.Set("V", writer.Text(leadingText(e)))
				case typ == "password":
					field.Set("Ff", writer.Int(flagPassword))
				case typ == "file":
					field.Set("Ff", writer.Int(flagFileSelect))
				}
				if n, ok := maxLength(e.Get("maxlength")); ok {
					field.Set("MaxLen", writer.Int(n))
				}
				ref = file.Add(field)
			}

			if widgets != nil {
				widgets[f] = ref
			}
			annots = append(annots, ref)
			fieldRefs = append(fieldRefs, ref)
			if named[form] == nil {
				named[form] = &namedFields{index: map[string]int{}}
			}
			named[form].set(name, ref)
		}
	}
	if len(annots) > 0 {
		page.Set("Annots", annots)
	}
	acroForm.Set("Fields", fieldRefs)
}

// acroFormOf returns the interactive form dictionary of the catalog of file,
// creating it with the default resources at resources.
func acroFormOf(file *writer.PDF, resources writer.Ref) *writer.Dict {
	if o, ok := file.Catalog().Get("AcroForm"); ok {
		if d, ok := o.(*writer.Dict); ok {
			return d
		}
	}
	d := writer.NewDict(
		"Fields", writer.Array{},
		"DR", resources,
		"NeedAppearances", true,
	)
	file.Catalog().Set("AcroForm", d)
	return d
}

// namedFields holds the last field of each name of a form, in the order the
// names first appear.
type namedFields struct {
	index  map[string]int
	fields []writer.Ref
}

func (n *namedFields) set(name string, ref writer.Ref) {
	if i, ok := n.index[name]; ok {
		n.fields[i] = ref
		return
	}
	n.index[name] = len(n.fields)
	n.fields = append(n.fields, ref)
}

func (n *namedFields) refs() writer.Array {
	a := writer.Array{}
	if n == nil {
		return a
	}
	for _, ref := range n.fields {
		a = append(a, ref)
	}
	return a
}

// checkedAppearance returns the appearance of a checked checkbox or radio
// button of the given size: a check mark or a disc of color.
func checkedAppearance(s *stream.Stream, kind controlKind, width, height float64, resources writer.Ref,
	color syntax.Color) *writer.Stream {
	c := s.Clone()
	c.SetColor(color, false)
	cx, cy := width/2, height/2
	rx, ry := width/2, height/2
	if kind == radioControl {
		// Four Bézier curves approximate the ellipse.
		px, py := rx/math.Sqrt(math.Pi), ry/math.Sqrt(math.Pi)
		c.MoveTo(cx+rx, cy)
		c.CurveTo(cx+rx, cy+py, cx+px, cy+ry, cx, cy+ry)
		c.CurveTo(cx-px, cy+ry, cx-rx, cy+py, cx-rx, cy)
		c.CurveTo(cx-rx, cy-py, cx-px, cy-ry, cx, cy-ry)
		c.CurveTo(cx+px, cy-ry, cx+rx, cy-py, cx+rx, cy)
	} else {
		c.MoveTo(cx-rx, cy)
		c.LineTo(cx, cy-ry)
		c.LineTo(cx+rx, cy+ry)
		c.LineTo(cx-rx/7, cy-ry/3)
	}
	c.ClosePath()
	c.Fill(false)
	o := c.Object()
	o.Dict.Set("Resources", resources)
	o.Dict.Set("Type", writer.Name("XObject"))
	o.Dict.Set("Subtype", writer.Name("Form"))
	o.Dict.Set("BBox", writer.Array{writer.Int(0), writer.Int(0), writer.Real(width), writer.Real(height)})
	return o
}

// setFont selects on s the font of the control whose fields are f, at size.
func setFont(s *stream.Stream, f *boxes.BoxFields, size float64) {
	face := controlFace(f)
	if face == nil {
		return
	}
	s.SetFontSize(s.AddFont(face).Hash, size)
}

// appearanceString returns the operators of s as a default appearance
// string (ISO 32000-1 §12.7.3.3).
func appearanceString(s *stream.Stream) writer.String {
	return writer.Literal([]byte(strings.ReplaceAll(string(s.Bytes()), "\n", " ")))
}

// maxLength parses a maxlength attribute made of digits only.
func maxLength(s string) (int, bool) {
	if s == "" || strings.TrimLeft(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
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

// humanName returns the alternate name of a field: the text of the label of
// the control, its title, its placeholder or its name, the first that is
// set. Labels are looked for in the form of the control only.
func humanName(form *Form, e *html.Element, name string) string {
	if form.Box != nil {
		id := e.ID()
		for _, label := range descendantElements(form.Box.Base().Element, "label") {
			forMatch := id != "" && id == label.Get("for")
			if forMatch || isDescendantInput(label, e) {
				// The text of the box of the label has its white space
				// processed.
				for b := range boxes.Descendants(form.Box, false) {
					if b.Base().Element == label {
						return boxes.ContentText(b)
					}
				}
				return strings.TrimSpace(label.ChildText())
			}
		}
	}
	if title := e.Get("title"); title != "" {
		return title
	}
	if placeholder := e.Get("placeholder"); placeholder != "" {
		return placeholder
	}
	return e.Get("name")
}

// descendantElements returns the descendants of e with the given tag, in
// document order.
func descendantElements(e *html.Element, tag string) []*html.Element {
	var found []*html.Element
	var walk func(*html.Element)
	walk = func(e *html.Element) {
		for _, c := range e.Children() {
			if c.LocalName() == tag {
				found = append(found, c)
			}
			walk(c)
		}
	}
	walk(e)
	return found
}

// isDescendantInput reports whether e is an input element inside label.
func isDescendantInput(label, e *html.Element) bool {
	if e.LocalName() != "input" {
		return false
	}
	for p := e.ParentElement(); p != nil; p = p.ParentElement() {
		if p == label {
			return true
		}
	}
	return false
}
