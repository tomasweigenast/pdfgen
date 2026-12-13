package variants

import (
	"strconv"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/anchors"
	"github.com/tomasweigenast/pdfgen/internal/pdf/metadata"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// annotationPrint is the Print flag of annotations (ISO 32000-1 table 165),
// which PDF/A requires of every annotation.
const annotationPrint = 1 << (3 - 1)

func registerPDFA() {
	for _, v := range []struct {
		name        string
		part        int
		conformance string
		pdfVersion  string
		tags        bool
	}{
		{"pdf/a-1b", 1, "B", "1.4", false},
		{"pdf/a-2b", 2, "B", "1.7", false},
		{"pdf/a-3b", 3, "B", "1.7", false},
		{"pdf/a-2u", 2, "U", "1.7", false},
		{"pdf/a-3u", 3, "U", "1.7", false},
		{"pdf/a-4u", 4, "", "2.0", false},
		{"pdf/a-1a", 1, "A", "1.4", true},
		{"pdf/a-2a", 2, "A", "1.7", true},
		{"pdf/a-3a", 3, "A", "1.7", true},
		{"pdf/a-4e", 4, "E", "2.0", false},
		{"pdf/a-4f", 4, "F", "2.0", false},
	} {
		register(v.name, Variant{
			Apply: func(file *writer.PDF, ctx Context) { applyPDFA(file, ctx, v.part, v.conformance) },
			Properties: Properties{
				PDFVersion:   v.pdfVersion,
				Identifier:   true,
				OutputIntent: "srgb",
				Tags:         v.tags,
				// ISO 19005-1 §6.2.4, 19005-2 §6.2.8 and 19005-4 §6.2.7.1
				// forbid Interpolate true on images.
				NoInterpolation: true,
				// ISO 19005-1 §6.4 forbids transparency.
				NoTransparency: v.part == 1,
			},
		})
	}
}

// applyPDFA makes file conform to part of PDF/A (ISO 19005) at the
// conformance level B, U, A, E or F. PDF/A-4 defines no conformance level
// besides E and F, so an empty conformance leaves it out of the
// identification (ISO 19005-4 §6.7.3).
func applyPDFA(file *writer.PDF, ctx Context, part int, conformance string) {
	// PDF/A-1 forbids embedded files, and PDF/A-2 allows only PDF/A files,
	// trusted to be PDF files: the file specifications stay, without their
	// content.
	if part == 1 {
		if names, ok := dict(file, file.Catalog(), "Names"); ok {
			names.Delete("EmbeddedFiles")
		}
	}
	if part <= 2 {
		for _, spec := range fileSpecifications(file) {
			if part == 1 || embeddedType(file, spec.dict) != "application/pdf" {
				spec.dict.Delete("EF")
			}
		}
	}

	// PDF/A-4f is the level for files that embed other files.
	if part == 4 && conformance == "F" && len(fileSpecifications(file)) == 0 {
		logging.Warnf(ctx.Logger, "PDF/A-4f requires embedded files (ISO 19005-4 §6.9), and the document has none: add one with Options.Attachments or <link rel=attachment>")
	}

	// PDF/A-3 associates every embedded file with the document.
	if part >= 3 {
		relationships := map[writer.Ref]string{}
		for _, a := range ctx.Attachments {
			if a.Spec != (writer.Ref{}) {
				relationships[a.Spec] = a.Relationship
			}
		}
		var files []anchors.Attachment
		for _, spec := range fileSpecifications(file) {
			files = append(files, anchors.Attachment{Spec: spec.ref, Relationship: relationships[spec.ref]})
		}
		anchors.AssociateFiles(file, files)
	}

	for _, o := range objects(file) {
		if d, ok := o.object.(*writer.Dict); ok && isName(d, "Type", "Annot") {
			d.Set("F", writer.Int(annotationPrint))
		}
	}

	// PDF/A-1 forbids compressing the metadata stream (ISO 19005-1 §6.7.2).
	compress := ctx.Compress && part != 1
	id := &metadata.Identification{Attributes: []metadata.Property{
		{Name: "pdfaid:part", Value: strconv.Itoa(part)},
	}}
	if conformance != "" {
		id.Attributes = append(id.Attributes, metadata.Property{Name: "pdfaid:conformance", Value: conformance})
	}
	if part == 4 {
		id.Elements = []metadata.Property{{Name: "pdfaid:rev", Value: "2020"}}
	}
	metadata.AddXMP(file, metadata.Packet{Metadata: ctx.Metadata, Identification: id, Extra: ctx.XMP}, compress)

	// PDF/A-4 deprecates the document information dictionary.
	if part >= 4 {
		info := file.Info()
		for _, key := range info.Keys() {
			info.Delete(key)
		}
	}
}

// object is an indirect object of a file.
type object struct {
	ref    writer.Ref
	object writer.Object
}

// objects returns the indirect objects of file, in order.
func objects(file *writer.PDF) []object {
	var out []object
	for n := 1; ; n++ {
		ref := writer.Ref{Num: n}
		o, ok := file.Object(ref)
		if !ok {
			return out
		}
		out = append(out, object{ref, o})
	}
}

// fileSpecification is an indirect file specification dictionary.
type fileSpecification struct {
	ref  writer.Ref
	dict *writer.Dict
}

// fileSpecifications returns the file specifications of embedded files in
// file, in order.
func fileSpecifications(file *writer.PDF) []fileSpecification {
	var out []fileSpecification
	for _, o := range objects(file) {
		d, ok := o.object.(*writer.Dict)
		if !ok || !isName(d, "Type", "Filespec") {
			continue
		}
		if _, ok := d.Get("EF"); ok {
			out = append(out, fileSpecification{o.ref, d})
		}
	}
	return out
}

// embeddedType returns the MIME type of the file embedded by spec, or "".
func embeddedType(file *writer.PDF, spec *writer.Dict) string {
	ef, ok := dict(file, spec, "EF")
	if !ok {
		return ""
	}
	f, _ := ef.Get("F")
	ref, _ := f.(writer.Ref)
	o, _ := file.Object(ref)
	s, ok := o.(*writer.Stream)
	if !ok || s == nil || s.Dict == nil {
		return ""
	}
	subtype, _ := s.Dict.Get("Subtype")
	name, _ := subtype.(writer.Name)
	return string(name)
}

// dict returns the dictionary of d at key, direct or indirect.
func dict(file *writer.PDF, d *writer.Dict, key writer.Name) (*writer.Dict, bool) {
	v, ok := d.Get(key)
	if !ok {
		return nil, false
	}
	if ref, isRef := v.(writer.Ref); isRef {
		v, _ = file.Object(ref)
	}
	out, ok := v.(*writer.Dict)
	return out, ok && out != nil
}

// isName tells whether the value of d at key is the name want.
func isName(d *writer.Dict, key writer.Name, want writer.Name) bool {
	v, _ := d.Get(key)
	name, ok := v.(writer.Name)
	return ok && name == want
}
