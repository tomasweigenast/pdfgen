package anchors

import (
	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// AddForms turns the form controls of the page whose box tree is root into
// fields of the interactive form of file (ISO 32000-1 §12.7): a widget
// annotation in the /Annots of page and a field in the /AcroForm of the
// catalog for each control, with an appearance stream cloned from s. The
// fields use the resources at resources. m maps CSS pixels of the page to
// PDF user space.
//
// Form fields are not written yet: it adds nothing.
func AddForms(file *writer.PDF, page *writer.Dict, root *boxes.PageBox, m matrix.Matrix,
	resources writer.Ref, s *stream.Stream) {
}
