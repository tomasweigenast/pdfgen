package variants

import (
	"sort"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// debug adds to each page an invisible link over every anchor, named after
// it and pointing to its named destination, so that viewers show the names
// of the destinations.
func debug(file *writer.PDF, ctx Context) {
	for _, page := range ctx.Pages {
		if len(page.Anchors) == 0 {
			continue
		}
		o, _ := file.Object(page.Ref)
		dict, ok := o.(*writer.Dict)
		if !ok || dict == nil {
			continue
		}
		v, _ := dict.Get("Annots")
		annots, _ := v.(writer.Array)

		names := make([]string, 0, len(page.Anchors))
		for name := range page.Anchors {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			box := page.Anchors[name]
			x1, y1 := page.Matrix.TransformPoint(box[0], box[1])
			x2, y2 := page.Matrix.TransformPoint(box[2], box[3])
			annots = append(annots, file.Add(writer.NewDict(
				"Type", writer.Name("Annot"),
				"Subtype", writer.Name("Link"),
				"Rect", writer.Array{writer.Real(x1), writer.Real(y1), writer.Real(x2), writer.Real(y2)},
				"BS", writer.NewDict("W", writer.Int(0)),
				"P", page.Ref,
				"T", writer.Text(name),
				"Dest", writer.Text(name),
			)))
		}
		dict.Set("Annots", annots)
	}
}
