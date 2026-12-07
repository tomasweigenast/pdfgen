package variants

import (
	"strconv"

	"github.com/tomasweigenast/pdfgen/internal/pdf/metadata"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

func registerPDFUA() {
	for _, v := range []struct {
		name       string
		part       int
		pdfVersion string
	}{
		{"pdf/ua-1", 1, "1.7"},
		{"pdf/ua-2", 2, "2.0"},
	} {
		register(v.name, Variant{
			Apply:      func(file *writer.PDF, ctx Context) { applyPDFUA(file, ctx, v.part) },
			Properties: Properties{PDFVersion: v.pdfVersion, Tags: true},
		})
	}
}

// applyPDFUA makes file conform to part of PDF/UA (ISO 14289), whose
// structure tree is built by the tagging of the content.
func applyPDFUA(file *writer.PDF, ctx Context, part int) {
	id := &metadata.Identification{Attributes: []metadata.Property{
		{Name: "pdfuaid:part", Value: strconv.Itoa(part)},
	}}
	// ISO 14289-2 §5 adds a conformance and a revision to the identification.
	if part >= 2 {
		id.Attributes = append(id.Attributes, metadata.Property{
			Name: "pdfuaid:conformance", Value: "PDF/UA-" + strconv.Itoa(part),
		})
		id.Elements = []metadata.Property{{Name: "pdfuaid:rev", Value: "2024"}}
	}
	metadata.AddXMP(file, metadata.Packet{Metadata: ctx.Metadata, Identification: id, Extra: ctx.XMP}, ctx.Compress)
}
