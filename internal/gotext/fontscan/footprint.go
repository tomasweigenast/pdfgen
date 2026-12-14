package fontscan

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	ot "github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
)

// Location identifies where a font.Face is stored.
type Location = font.FontID

// Footprint is a condensed summary of the main information
// about a font, serving as a lightweight surrogate
// for the original font file.
type Footprint struct {
	// Location stores the adress of the font resource.
	Location Location

	// Family is the general nature of the font, like
	// "Arial"
	// Note that, for performance reason, we store the
	// normalized version of the family name.
	Family string

	// Runes is the set of runes supported by the font.
	Runes RuneSet

	// Scripts is the set of scripts deduced from [Runes]
	Scripts ScriptSet

	// Langs is the set of languages deduced from [Runes]
	Langs LangSet

	// Aspect precises the visual characteristics
	// of the font among a family, like "Bold Italic"
	Aspect font.Aspect

	// isUserProvided is set to true for fonts add manually to
	// a FontMap
	// User fonts will always be tried if no other fonts match,
	// and will have priority among font with same family name.
	//
	// This field is not serialized in the index, since it is always false
	// for system fonts.
	isUserProvided bool
}

func newFootprintFromFont(f *font.Font, location Location, md font.Description) (out Footprint) {
	out.Runes, out.Scripts, _ = newCoveragesFromCmap(f.Cmap, nil)
	out.Langs = newLangsetFromCoverage(out.Runes)
	out.Family = font.NormalizeFamily(md.Family)
	out.Aspect = md.Aspect
	out.Location = location
	out.isUserProvided = true
	return out
}

// fontPageFromOs2 returns the legacy font page of a raw OS/2 table,
// or FPNone if the table is missing or invalid.
func fontPageFromOs2(raw []byte) tables.FontPage {
	if os2, _, err := tables.ParseOs2(raw); err == nil {
		return os2.FontPage()
	}
	return tables.FPNone
}

func newFootprintFromLoader(ld *ot.Loader, isUserProvided bool, buffer scanBuffer) (out Footprint, _ scanBuffer, err error) {
	raw := buffer.tableBuffer

	// since raw is shared, special car must be taken in the parsing order

	raw, _ = ld.RawTableTo(ot.MustNewTag("OS/2"), raw)
	fp := fontPageFromOs2(raw)

	// we can use the buffer since ProcessCmap do not keep any reference on
	// the input slice
	raw, err = ld.RawTableTo(ot.MustNewTag("cmap"), raw)
	if err != nil {
		return Footprint{}, buffer, err
	}
	tb, _, err := tables.ParseCmap(raw)
	if err != nil {
		return Footprint{}, buffer, err
	}
	cmap, _, err := font.ProcessCmap(tb, fp)
	if err != nil {
		return Footprint{}, buffer, err
	}

	// the face must also be accepted by font.NewFont
	if err := font.ValidateMetrics(ld); err != nil {
		return Footprint{}, buffer, err
	}

	out.Runes, out.Scripts, buffer.cmapBuffer = newCoveragesFromCmap(cmap, buffer.cmapBuffer) // ... and build the corresponding rune set

	out.Langs = newLangsetFromCoverage(out.Runes)

	desc, raw := font.Describe(ld, raw)
	out.Family = font.NormalizeFamily(desc.Family)
	out.Aspect = desc.Aspect
	out.isUserProvided = isUserProvided

	buffer.tableBuffer = raw

	return out, buffer, nil
}

// returns true for .ttf and .ttc font files
func (fp *Footprint) isTruetypeHint() bool {
	switch strings.ToLower(filepath.Ext(fp.Location.File)) {
	case ".ttf", ".ttc":
		return true
	default:
		return false
	}
}

// isMonoHint returns true if "mono" is included in the family name
// this is not very precise but much more efficient than using [font.Font.IsMonospace]
func (fp *Footprint) isMonoHint() bool {
	return strings.Contains(fp.Family, "mono")
}

// openFontLoader opens the selected font. The caller must close the file.
func (fp *Footprint) openFontLoader() (*ot.Loader, *os.File, error) {
	file, err := os.Open(fp.Location.File)
	if err != nil {
		return nil, nil, err
	}
	loaders, err := ot.NewLoaders(file)
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	index := int(fp.Location.Index)
	if index >= len(loaders) {
		_ = file.Close()
		// The file may have changed since the last scan.
		return nil, nil, fmt.Errorf("invalid font index in collection: %d >= %d", index, len(loaders))
	}
	return loaders[index], file, nil
}

func (fp *Footprint) validateOnDisk() error {
	loader, file, err := fp.openFontLoader()
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	return font.ValidateFont(loader)
}

// loadFromDisk assumes the footprint location refers to the file system.
func (fp *Footprint) loadFromDisk() (*font.Face, error) {
	loader, file, err := fp.openFontLoader()
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	ft, err := font.NewFont(loader)
	if err != nil {
		return nil, fmt.Errorf("reading font at %s: %s", fp.Location.File, err)
	}

	return font.NewFace(ft), nil
}
