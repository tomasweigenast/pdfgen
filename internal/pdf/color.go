package pdf

import (
	"fmt"
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/variants"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

const (
	srgbProfileName = "srgb"
	deviceCMYKName  = "device-cmyk"
)

// colorSpaces are the ICC color spaces of a file, one per color profile, and
// the choices that depend on the output intent.
type colorSpaces struct {
	// dict is the /ColorSpace resource: the Lab spaces and the profiles.
	dict writer.Ref
	// names lists the profiles in the order they were declared.
	names []string
	// profiles maps their names to the embedded profile streams.
	profiles map[string]embeddedProfile
	intent   string
}

type embeddedProfile struct {
	name   string
	stream writer.Ref
}

// newColorSpaces embeds the ICC profile streams of the document and the
// /ColorSpace dictionary that names them as ICCBased spaces. An "srgb"
// output intent adds the sRGB profile after the declared ones.
func newColorSpaces(file *writer.PDF, declared *cascade.ColorProfiles, intent string, compress bool) (*colorSpaces, error) {
	spaces := &colorSpaces{profiles: make(map[string]embeddedProfile), intent: intent}
	var list []*cascade.ColorProfile
	for _, name := range declared.Names() {
		spaces.names = append(spaces.names, name)
		list = append(list, declared.Get(name))
	}
	if intent == srgbProfileName {
		srgb, err := cascade.NewColorProfile(variants.SRGBProfile, "sRGB2014.icc", "relative-colorimetric",
			[][]string{{"r"}, {"g"}, {"b"}})
		if err != nil {
			return nil, fmt.Errorf("sRGB profile: %w", err)
		}
		if i := slices.Index(spaces.names, srgbProfileName); i >= 0 {
			list[i] = srgb
		} else {
			spaces.names = append(spaces.names, srgbProfileName)
			list = append(list, srgb)
		}
	}

	dict := stream.LabColorSpaces()
	for i, name := range spaces.names {
		profile := list[i]
		ref := file.Add(&writer.Stream{
			Dict:     writer.NewDict("N", profile.Channels),
			Data:     profile.Content,
			Compress: &compress,
		})
		spaces.profiles[name] = embeddedProfile{name: profile.Name, stream: ref}
		dict.Set(writer.Name(name), writer.Array{writer.Name("ICCBased"), ref})
	}
	spaces.dict = file.Add(dict)
	return spaces, nil
}

// profileNames returns the names of the color profiles that colors can use
// through color(--name ...).
func (c *colorSpaces) profileNames() map[string]bool {
	names := make(map[string]bool, len(c.names))
	for _, name := range c.names {
		names[name] = true
	}
	return names
}

// outputProfile returns the profile of the output intent: the one the intent
// names, else the device-cmyk one, else the first declared; nil without
// profiles.
func (c *colorSpaces) outputProfile() *embeddedProfile {
	for _, name := range []string{c.intent, deviceCMYKName} {
		if p, ok := c.profiles[name]; ok && name != "" {
			return &p
		}
	}
	if len(c.names) > 0 {
		p := c.profiles[c.names[0]]
		return &p
	}
	return nil
}

// defaultSpace returns the color space of transparency groups and shadings:
// the ICC space of the output intent profile, DeviceCMYK when the intent is
// device-cmyk, or nil for DeviceRGB.
func (c *colorSpaces) defaultSpace() writer.Object {
	if p, ok := c.profiles[c.intent]; ok && c.intent != "" {
		return writer.Array{writer.Name("ICCBased"), p.stream}
	}
	if _, ok := c.profiles[deviceCMYKName]; ok || c.intent == deviceCMYKName {
		return writer.Name("DeviceCMYK")
	}
	if len(c.names) > 0 {
		return writer.Array{writer.Name("ICCBased"), c.profiles[c.names[0]].stream}
	}
	return nil
}

// setOutputIntent writes the output intent of the file, if there is a profile
// to use.
func (c *colorSpaces) setOutputIntent(catalog *writer.Dict, variant string) {
	p := c.outputProfile()
	if p == nil {
		return
	}
	variants.SetOutputIntent(catalog, variant, &variants.OutputProfile{Name: p.name, Profile: p.stream})
}
