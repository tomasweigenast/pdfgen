package cascade

import (
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"unicode/utf16"
)

// ColorProfile is an ICC profile declared by @color-profile (CSS Color 5
// §11).
type ColorProfile struct {
	// Src is the URL the profile was loaded from.
	Src string
	// RenderingIntent is the rendering-intent descriptor.
	RenderingIntent string
	// Components are the names of the components, from the components
	// descriptor.
	Components [][]string
	// Content is the ICC profile.
	Content []byte
	// Name is the model or description of the profile.
	Name string
	// Channels is the number of components of the profile: those the
	// components descriptor lists, or else those of its color space.
	Channels int
}

var errInvalidProfile = errors.New("invalid ICC profile")

// ColorProfiles are the color profiles of a document by name, in the order
// they were first declared. The zero value is empty and ready to use.
type ColorProfiles struct {
	names  []string
	byName map[string]*ColorProfile
	bytes  int
}

// Set declares the profile called name. A later declaration of the same name
// replaces the profile and keeps its position.
func (c *ColorProfiles) Set(name string, p *ColorProfile) {
	if c.byName == nil {
		c.byName = make(map[string]*ColorProfile)
	}
	if old, ok := c.byName[name]; !ok {
		c.names = append(c.names, name)
	} else {
		c.bytes -= len(old.Content)
	}
	c.byName[name] = p
	c.bytes += len(p.Content)
}

// Get returns the profile called name, or nil.
func (c *ColorProfiles) Get(name string) *ColorProfile {
	if c == nil {
		return nil
	}
	return c.byName[name]
}

// Names returns the names of the profiles in declaration order.
func (c *ColorProfiles) Names() []string {
	if c == nil {
		return nil
	}
	return slices.Clone(c.names)
}

// Len returns the number of profiles.
func (c *ColorProfiles) Len() int {
	if c == nil {
		return 0
	}
	return len(c.names)
}

const (
	// maxProfileSize is the largest ICC profile read; real profiles take a
	// few megabytes at most.
	maxProfileSize = 32 << 20
	// maxProfileLoads is the most @color-profile rules that are loaded per
	// environment, the same name declared again included.
	maxProfileLoads = 64
	// maxProfilesSize is the most bytes of ICC profiles a document keeps.
	// Every rule names a profile that is fetched and kept whole, so without
	// it a small stylesheet could hold maxProfileSize bytes per rule.
	maxProfilesSize = 64 << 20
	// maxProfileTags is the most tags a profile can declare, which is also
	// what common color management libraries accept.
	maxProfileTags = 100
	iccHeaderSize  = 128
	iccTagSize     = 12
)

// NewColorProfile checks the ICC header (ICC.1:2010 §7.2) and the tag table
// (§7.3) of a profile and reads its name. The sizes it declares must fit in
// data and in maxProfileSize, so that nothing later reads or allocates more
// than the profile holds. Without components, the profile must have a color
// space that a PDF ICCBased space can use.
func NewColorProfile(data []byte, src, intent string, components [][]string) (*ColorProfile, error) {
	if len(data) < iccHeaderSize+4 || string(data[36:40]) != "acsp" {
		return nil, errInvalidProfile
	}
	size := int(binary.BigEndian.Uint32(data[0:4]))
	if size < iccHeaderSize+4 || size > len(data) || size > maxProfileSize {
		return nil, errInvalidProfile
	}
	data = data[:size]
	count := int(binary.BigEndian.Uint32(data[iccHeaderSize:]))
	if count > maxProfileTags || iccHeaderSize+4+iccTagSize*count > size {
		return nil, errInvalidProfile
	}
	channels := len(components)
	if components == nil {
		var ok bool
		if channels, ok = iccChannels(string(data[16:20])); !ok {
			return nil, errInvalidProfile
		}
	}
	p := &ColorProfile{
		Src: src, RenderingIntent: intent, Components: components, Content: data, Channels: channels,
	}
	p.Name = iccText(data, "dmdd")
	if p.Name == "" {
		p.Name = iccText(data, "desc")
	}
	return p, nil
}

// iccChannels returns the number of components of the data color space of a
// profile (ICC.1:2010 §7.2.6) that a PDF ICCBased space can use.
func iccChannels(space string) (int, bool) {
	switch space {
	case "GRAY":
		return 1, true
	case "RGB ", "Lab ":
		return 3, true
	case "CMYK":
		return 4, true
	}
	return 0, false
}

// iccText returns the text of a tag of type desc or mluc (ICC.1:2010
// §10.13, §10.15), or "" when the profile has no such tag.
func iccText(data []byte, signature string) string {
	count := int(binary.BigEndian.Uint32(data[iccHeaderSize:]))
	for i := 0; i < count; i++ {
		entry := iccHeaderSize + 4 + iccTagSize*i
		if entry+iccTagSize > len(data) {
			return ""
		}
		if string(data[entry:entry+4]) != signature {
			continue
		}
		offset := int(binary.BigEndian.Uint32(data[entry+4:]))
		length := int(binary.BigEndian.Uint32(data[entry+8:]))
		if offset < 0 || length < 12 || offset+length > len(data) {
			return ""
		}
		tag := data[offset : offset+length]
		switch string(tag[:4]) {
		case "desc":
			n := int(binary.BigEndian.Uint32(tag[8:12]))
			if 12+n > len(tag) {
				return ""
			}
			return strings.TrimRight(string(tag[12:12+n]), "\x00")
		case "mluc":
			if len(tag) < 28 {
				return ""
			}
			n := int(binary.BigEndian.Uint32(tag[20:24]))
			start := int(binary.BigEndian.Uint32(tag[24:28]))
			if start+n > len(tag) {
				return ""
			}
			units := make([]uint16, n/2)
			for j := range units {
				units[j] = binary.BigEndian.Uint16(tag[start+2*j:])
			}
			return strings.TrimRight(string(utf16.Decode(units)), "\x00")
		}
		return ""
	}
	return ""
}
