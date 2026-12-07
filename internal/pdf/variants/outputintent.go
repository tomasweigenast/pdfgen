package variants

import (
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// OutputProfile is the ICC profile of an output intent: its name and the
// reference of its stream in the file.
type OutputProfile struct {
	Name    string
	Profile writer.Ref
}

// SetOutputIntent sets the output intent of catalog to profile, for the
// variant called variant, which chooses its subtype: GTS_PDFA1 for the PDF/A
// variants and GTS_PDFX for the rest (ISO 32000-1 §14.11.5). A nil profile
// sets nothing.
func SetOutputIntent(catalog *writer.Dict, variant string, profile *OutputProfile) {
	if profile == nil {
		return
	}
	subtype := "GTS_PDFX"
	if strings.Contains(variant, "pdf/a") {
		subtype = "GTS_PDFA1"
	}
	intent := writer.NewDict(
		"Type", writer.Name("OutputIntent"),
		"S", writer.Name(subtype),
		"OutputConditionIdentifier", writer.Text(profile.Name),
		"Info", writer.Text(profile.Name),
		"DestOutputProfile", profile.Profile,
	)
	catalog.Set("OutputIntents", writer.Array{intent})
}
