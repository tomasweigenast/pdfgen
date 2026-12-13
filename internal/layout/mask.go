package layout

import (
	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// MaxPageMasks bounds the masks drawn on a page. Each one adds a soft mask
// group and a graphics state to the page; real pages use a few. The boxes
// after the limit are drawn without their mask.
const MaxPageMasks = 1024

// MaxMaskLayers bounds the layers of a mask that are drawn. Each one adds
// two groups that readers composite; the layers after the limit are
// ignored.
const MaxMaskLayers = 32

// maskElementGetter returns the image of the SVG mask element of the
// document with an id, for mask-image: url(#id), and whether its mask-type
// is alpha. ok is false when the document has no mask element with this id.
type maskElementGetter func(id string) (img images.Image, alpha, ok bool)

// layoutMask lays out the mask of box (CSS Masking 1 §6), if it has one, and
// records it in the masks of the page. Each layer is laid out like a
// background layer, or, when it references a mask element, drawn over the
// border box.
func layoutMask(page *boxes.PageBox, box boxes.Box, style *computed.Style, getImage images.Getter, maskElement maskElementGetter) error {
	sources := style.MaskImage()
	drawn := false
	for _, source := range sources {
		if source.Type != "none" {
			drawn = true
			break
		}
	}
	if !drawn {
		return nil
	}
	if len(page.Masks) >= MaxPageMasks {
		if len(page.Masks) == MaxPageMasks {
			logging.Warnf(style.Logger(), "More than %d masks on a page: the other boxes are drawn without their mask", MaxPageMasks)
			// Count the box, so that the warning is given once per page.
			page.Masks[box] = nil
		}
		return nil
	}

	mask := &boxes.Mask{Style: style}
	if len(sources) > MaxMaskLayers {
		sources, mask.Cut = sources[:MaxMaskLayers], true
	}
	sizes, clips := style.MaskSize(), style.MaskClip()
	repeats, origins := style.MaskRepeat(), style.MaskOrigin()
	positions, modes := style.MaskPosition(), style.MaskMode()
	composites := style.MaskComposite()
	mask.Layers = make([]boxes.MaskLayer, len(sources))
	for index, source := range sources {
		at := func(n int) int { return index % n }
		mode := modes[at(len(modes))]
		layer := &mask.Layers[index]
		layer.Composite = composites[at(len(composites))]
		layer.Luminance = mode == "luminance"
		switch source.Type {
		case "none":
			layer.None = true
			continue
		case "element":
			var img images.Image
			var alpha, ok bool
			if maskElement != nil {
				img, alpha, ok = maskElement(source.URL)
			}
			if !ok {
				logging.Warnf(style.Logger(), "Mask reference #%s is not a mask element: the layer is transparent", source.URL)
				layer.None = true
				continue
			}
			layer.Element = img
			layer.Box = boxRectangle(box, "border-box")
			// A mask element gives its own mode (CSS Masking 1 §6.2).
			layer.Luminance = mode == "luminance" || mode == "match-source" && !alpha
			continue
		}
		img, err := loadBackgroundImage(source, getImage, backgroundOrientation(style))
		if err != nil {
			return err
		}
		clip := clips[at(len(clips))]
		layer.Layer = layoutBackgroundLayer(box, page, boxes.BackgroundLayer{Source: source, Image: img}, backgroundLayerStyle{
			Resolution: float64(style.ImageResolution()),
			Size:       sizes[at(len(sizes))],
			Clip:       maskBox(clip),
			Repeat:     repeats[at(len(repeats))],
			Origin:     maskBox(origins[at(len(origins))]),
			Position:   positions[at(len(positions))],
			Attachment: "scroll",
		})
		layer.Layer.Unbounded = clip == "no-clip"
	}
	if page.Masks == nil {
		page.Masks = make(map[boxes.Box]*boxes.Mask)
	}
	page.Masks[box] = mask
	return nil
}

// maskBox returns the box of the layout of a box that a <coord-box> stands
// for: a box without SVG layout uses its content box for fill-box, and its
// border box for stroke-box and view-box (CSS Masking 1 §6.6, §6.7).
func maskBox(keyword props.Keyword) props.Keyword {
	switch keyword {
	case "content-box", "padding-box", "border-box":
		return keyword
	case "fill-box":
		return "content-box"
	}
	return "border-box"
}

// maskSource is an SVG image that holds mask elements.
type maskSource interface {
	MaskElement(id string) (img images.Image, alpha, ok bool)
}

// maskElement finds the SVG mask element of the document with an id, see
// [maskElementGetter]. The mask element is drawn from the image of the
// inline svg element that holds it, made once per svg element.
func (ctx *Context) maskElement(id string) (img images.Image, alpha, ok bool) {
	if ctx.document == nil || ctx.Builder == nil || ctx.Builder.InlineSVG == nil {
		return nil, false, false
	}
	if ctx.elementIDs == nil {
		ctx.elementIDs = map[string]*html.Element{}
		for _, el := range ctx.document.Elements() {
			if id := el.ID(); id != "" {
				if _, seen := ctx.elementIDs[id]; !seen {
					ctx.elementIDs[id] = el
				}
			}
		}
	}
	el := ctx.elementIDs[id]
	if el == nil || el.Namespace() != html.SVGNamespace || el.LocalName() != "mask" {
		return nil, false, false
	}
	// The outermost svg element is the image that the document draws.
	root := el
	for p := root.ParentElement(); p != nil && p.Namespace() == html.SVGNamespace; p = p.ParentElement() {
		root = p
	}
	if root.LocalName() != "svg" {
		return nil, false, false
	}
	if ctx.maskSVGs == nil {
		ctx.maskSVGs = map[*html.Element]maskSource{}
	}
	source, made := ctx.maskSVGs[root]
	if !made {
		if image, err := ctx.Builder.InlineSVG(root); err == nil {
			source, _ = image.(maskSource)
		}
		ctx.maskSVGs[root] = source
	}
	if source == nil {
		return nil, false, false
	}
	img, alpha, ok = source.MaskElement(id)
	if ok && ctx.StyleFor != nil {
		// A mask-type declared by the style sheets of the document wins
		// over the presentation attribute.
		if style := ctx.StyleFor.Get(el, ""); style != nil {
			if _, declared := style.Cascaded()["mask-type"]; declared {
				alpha = style.MaskType() == "alpha"
			}
		}
	}
	return img, alpha, ok
}
