package layout

import (
	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// MaxPageMasks bounds the masks drawn on a page. Each one adds a soft mask
// group and a graphics state to the page; real pages use a few. The boxes
// after the limit are drawn without their mask.
const MaxPageMasks = 1024

// layoutMask lays out the mask of box (CSS Masking 1 §6), if it has one, and
// records it in the masks of the page. Only one mask layer is drawn: the
// first one whose image is not none, as layers of none add nothing to the
// mask. The other layers are ignored, with a warning when drawing.
func layoutMask(page *boxes.PageBox, box boxes.Box, style *computed.Style, getImage images.Getter) error {
	sources := style.MaskImage()
	index := -1
	for i, source := range sources {
		if source.Type != "none" {
			index = i
			break
		}
	}
	if index < 0 {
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

	img, err := loadBackgroundImage(sources[index], getImage, backgroundOrientation(style))
	if err != nil {
		return err
	}
	at := func(n int) int { return index % n }
	sizes, clips := style.MaskSize(), style.MaskClip()
	repeats, origins := style.MaskRepeat(), style.MaskOrigin()
	positions, modes := style.MaskPosition(), style.MaskMode()
	clip := clips[at(len(clips))]
	layer := layoutBackgroundLayer(box, page, boxes.BackgroundLayer{Source: sources[index], Image: img}, backgroundLayerStyle{
		Resolution: float64(style.ImageResolution()),
		Size:       sizes[at(len(sizes))],
		Clip:       maskBox(clip),
		Repeat:     repeats[at(len(repeats))],
		Origin:     maskBox(origins[at(len(origins))]),
		Position:   positions[at(len(positions))],
		Attachment: "scroll",
	})
	layer.Unbounded = clip == "no-clip"

	mask := &boxes.Mask{
		Layer:     layer,
		Luminance: modes[at(len(modes))] == "luminance",
		Style:     style,
	}
	for i, source := range sources {
		if i != index && source.Type != "none" {
			mask.OtherLayer = true
		}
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
