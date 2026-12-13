package variants

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/pdf/metadata"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

func registerPDFX() {
	for _, v := range []struct {
		name       string
		part       int
		suffix     string
		pdfVersion string
	}{
		{"pdf/x-1a", 1, "a:2003", "1.4"},
		{"pdf/x-3", 3, ":2003", "1.4"},
		{"pdf/x-4", 4, "", "1.6"},
		{"pdf/x-5g", 5, "g", "1.6"},
	} {
		register(v.name, Variant{
			Apply: func(file *writer.PDF, ctx Context) { applyPDFX(file, ctx, v.part, v.suffix) },
			Properties: Properties{
				PDFVersion:   v.pdfVersion,
				Identifier:   true,
				OutputIntent: "device-cmyk",
				// PDF/X-1a:2003 and PDF/X-3:2003 (ISO 15930-4 and 15930-6)
				// forbid transparency.
				NoTransparency: v.part < 4,
			},
		})
	}
}

// applyPDFX makes file conform to part of PDF/X (ISO 15930); suffix
// completes the name of the conformance level, such as "a:2003" for
// PDF/X-1a:2003.
func applyPDFX(file *writer.PDF, ctx Context, part int, suffix string) {
	conformance := "PDF/X-" + strconv.Itoa(part) + suffix
	info := file.Info()
	// PDF/X-4 and later identify the file in the XMP metadata only
	// (ISO 15930-7 §6.11).
	if part < 4 {
		info.Set("GTS_PDFXVersion", writer.Text(conformance))
		info.Set("GTS_PDFXConformance", writer.Text(conformance))
	}
	info.Set("Trapped", writer.Name("False"))

	// PDF/X requires the creation and modification dates; the missing ones
	// are now. The metadata of the document is left as it is.
	var m html.Metadata
	if ctx.Metadata != nil {
		m = *ctx.Metadata
	}
	now := ctx.now()
	if m.Modified == nil || *m.Modified == "" {
		m.Modified = ptr(w3cDate(now))
		info.Set("ModDate", writer.Text(pdfDate(now)))
	}
	if m.Created == nil || *m.Created == "" {
		m.Created = ptr(w3cDate(now))
		info.Set("CreationDate", writer.Text(pdfDate(now)))
	}

	id := &metadata.Identification{}
	if part < 4 {
		id.Attributes = []metadata.Property{{Name: "pdfxid:part", Value: strconv.Itoa(part)}}
	}
	id.Elements = []metadata.Property{
		{Name: "pdfxid:GTS_PDFXVersion", Value: conformance},
		{Name: "pdfx:GTS_PDFXVersion", Value: conformance},
		{Name: "pdfx:GTS_PDFXConformance", Value: conformance},
		{Name: "pdf:Trapped", Value: "False"},
	}
	compress := ctx.Compress
	if part >= 4 {
		id.Elements = append(id.Elements,
			metadata.Property{Name: "xmp:MetadataDate", Value: *m.Modified},
			metadata.Property{Name: "xmpMM:RenditionClass", Value: "proof:pdf"},
			metadata.Property{Name: "xmpMM:VersionID", Value: "1"},
		)
		// The identifier of the document is derived from the rest of the
		// metadata, so that the same document gives the same file.
		documentID := metadata.Property{Name: "xmpMM:DocumentID", Value: "xmp.did:" + uuid(append([][]byte{metadata.RDF(&m, id)}, ctx.XMP...)...)}
		id.Elements = slices.Insert(id.Elements, len(id.Elements)-2, documentID)
		// PDF/X-4 forbids compressing the metadata stream.
		compress = false
	}
	metadata.AddXMP(file, metadata.Packet{Metadata: &m, Identification: id, Extra: ctx.XMP}, compress)
}

func ptr[T any](v T) *T { return &v }

// w3cDate formats t as a W3C date-time with seconds and time zone.
func w3cDate(t time.Time) string {
	return t.Format("2006-01-02T15:04:05") + offset(t, ":")
}

// pdfDate formats t as a PDF date (ISO 32000-1 §7.9.4).
func pdfDate(t time.Time) string {
	return "D:" + t.Format("20060102150405") + offset(t, "'") + "'"
}

// offset formats the time zone of t as a signed hour and minute, joined by
// sep.
func offset(t time.Time, sep string) string {
	_, seconds := t.Zone()
	sign := '+'
	if seconds < 0 {
		sign, seconds = '-', -seconds
	}
	return fmt.Sprintf("%c%02d%s%02d", sign, seconds/3600, sep, seconds%3600/60)
}

// uuid returns a UUID derived from the SHA-256 digest of parts, shaped as
// a version 4 UUID (RFC 9562 §5.4), whose bits are otherwise arbitrary.
func uuid(parts ...[]byte) string {
	h := sha256.New()
	for _, part := range parts {
		// The length keeps the boundaries of the parts in the digest.
		_ = binary.Write(h, binary.BigEndian, uint64(len(part)))
		h.Write(part)
	}
	b := h.Sum(nil)[:16]
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
