package cascade

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

func TestColorProfileReadsDescriptionTags(t *testing.T) {
	for _, tt := range []struct {
		name, signature, tagType, text string
	}{
		{"device description", "dmdd", "desc", "Display P3"},
		{"description fallback", "desc", "desc", "sRGB"},
		{"unicode description", "dmdd", "mluc", "Gráficos"},
	} {
		data := colorProfileData(tt.signature, tt.tagType, tt.text)
		profile, err := NewColorProfile(data, "profile.icc", "perceptual", [][]string{{"red", "green", "blue"}})
		if err != nil {
			t.Fatalf("NewColorProfile(%s): %v", tt.name, err)
		}
		if profile.Name != tt.text || profile.Src != "profile.icc" || profile.RenderingIntent != "perceptual" || len(profile.Components) != 1 {
			t.Errorf("profile = %+v, want name %q and supplied metadata", profile, tt.text)
		}
	}
}

func TestColorProfileRejectsInvalidHeaders(t *testing.T) {
	for _, data := range [][]byte{
		nil,
		make([]byte, 131),
		colorProfileWithHeader(132, 133, "acsp"),
		colorProfileWithHeader(132, 132, "bad!"),
	} {
		if _, err := NewColorProfile(data, "", "", nil); err == nil {
			t.Errorf("NewColorProfile accepted %d invalid bytes", len(data))
		}
	}
}

func colorProfileData(signature, tagType, text string) []byte {
	var tag []byte
	switch tagType {
	case "desc":
		tag = make([]byte, 12+len(text)+1)
		copy(tag[:4], "desc")
		binary.BigEndian.PutUint32(tag[8:12], uint32(len(text)+1))
		copy(tag[12:], text)
	case "mluc":
		encoded := utf16.Encode([]rune(text))
		tag = make([]byte, 28+2*len(encoded))
		copy(tag[:4], "mluc")
		binary.BigEndian.PutUint32(tag[20:24], uint32(2*len(encoded)))
		binary.BigEndian.PutUint32(tag[24:28], 28)
		for i, unit := range encoded {
			binary.BigEndian.PutUint16(tag[28+2*i:], unit)
		}
	}
	data := colorProfileWithHeader(144+len(tag), 144+len(tag), "acsp")
	binary.BigEndian.PutUint32(data[0:4], uint32(len(data)))
	binary.BigEndian.PutUint32(data[128:132], 1)
	copy(data[132:136], signature)
	binary.BigEndian.PutUint32(data[136:140], 144)
	binary.BigEndian.PutUint32(data[140:144], uint32(len(tag)))
	copy(data[144:], tag)
	return data
}

func colorProfileWithHeader(size, length int, signature string) []byte {
	data := make([]byte, size)
	if len(data) >= 40 {
		copy(data[36:40], signature)
	}
	binary.BigEndian.PutUint32(data[0:4], uint32(length))
	return data
}

func TestColorProfileRejectsMaliciousSizesAndTagCounts(t *testing.T) {
	valid := colorProfileData("dmdd", "desc", "name")
	withCount := func(count uint32) []byte {
		data := append([]byte(nil), valid...)
		binary.BigEndian.PutUint32(data[128:132], count)
		return data
	}
	withSize := func(size uint32) []byte {
		data := append([]byte(nil), valid...)
		binary.BigEndian.PutUint32(data[0:4], size)
		return data
	}
	for name, data := range map[string][]byte{
		"tag count beyond the limit": withCount(101),
		"tag count of four billion":  withCount(1<<32 - 1),
		"tag table beyond the size":  withCount(10),
		"size beyond the data":       withSize(uint32(len(valid)) + 1),
		"size of four gigabytes":     withSize(1<<32 - 1),
		"size below the header":      withSize(64),
	} {
		if _, err := NewColorProfile(data, "", "", nil); err == nil {
			t.Errorf("NewColorProfile accepted a profile with %s", name)
		}
	}
}

func TestColorProfileKeepsOnlyTheDeclaredSize(t *testing.T) {
	data := colorProfileData("dmdd", "desc", "name")
	size := len(data)
	profile, err := NewColorProfile(append(data, make([]byte, 100)...), "", "", [][]string{{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(profile.Content) != size {
		t.Errorf("profile content has %d bytes, want the declared %d", len(profile.Content), size)
	}
}

func TestColorProfileChannels(t *testing.T) {
	data := colorProfileData("dmdd", "desc", "name")
	copy(data[16:20], "CMYK")
	for _, tt := range []struct {
		name       string
		space      string
		components [][]string
		want       int
		ok         bool
	}{
		{"components win", "CMYK", [][]string{{"r"}, {"g"}, {"b"}}, 3, true},
		{"cmyk space", "CMYK", nil, 4, true},
		{"rgb space", "RGB ", nil, 3, true},
		{"gray space", "GRAY", nil, 1, true},
		{"unusable space", "XYZ ", nil, 0, false},
	} {
		copy(data[16:20], tt.space)
		profile, err := NewColorProfile(data, "", "", tt.components)
		if (err == nil) != tt.ok {
			t.Errorf("%s: err = %v, want ok = %v", tt.name, err, tt.ok)
			continue
		}
		if err == nil && profile.Channels != tt.want {
			t.Errorf("%s: channels = %d, want %d", tt.name, profile.Channels, tt.want)
		}
	}
}

func TestColorProfilesKeepDeclarationOrder(t *testing.T) {
	var profiles ColorProfiles
	a, b := &ColorProfile{Name: "a"}, &ColorProfile{Name: "b"}
	profiles.Set("--b", b)
	profiles.Set("--a", a)
	profiles.Set("--b", a)
	if got := profiles.Names(); len(got) != 2 || got[0] != "--b" || got[1] != "--a" {
		t.Errorf("names = %v, want [--b --a]", got)
	}
	if profiles.Get("--b") != a || profiles.Get("--none") != nil || (*ColorProfiles)(nil).Len() != 0 {
		t.Error("lookup of replaced, missing or nil profiles is wrong")
	}
}

func FuzzColorProfile(f *testing.F) {
	f.Add(colorProfileData("dmdd", "desc", "name"), true)
	f.Add(colorProfileData("desc", "mluc", "Gráficos"), false)
	f.Add(colorProfileWithHeader(132, 132, "acsp"), true)
	for _, name := range []string{"cmyk.icc"} {
		if data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "resources", name)); err == nil {
			f.Add(data[:4096], false)
		}
	}
	f.Fuzz(func(t *testing.T, data []byte, withComponents bool) {
		var components [][]string
		if withComponents {
			components = [][]string{{"a"}}
		}
		profile, err := NewColorProfile(data, "", "", components)
		if err != nil {
			return
		}
		if len(profile.Content) > len(data) || len(profile.Content) > maxProfileSize || profile.Channels < 0 {
			t.Fatalf("profile of %d bytes with %d channels from %d bytes", len(profile.Content), profile.Channels, len(data))
		}
	})
}
