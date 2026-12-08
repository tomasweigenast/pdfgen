package wordbreak

import (
	"sync"
	"sync/atomic"

	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// Script identifies a script that is segmented with a dictionary.
type Script uint8

const (
	Thai Script = iota
	Lao
	Khmer
	Burmese
	numScripts
)

func (s Script) String() string {
	switch s {
	case Thai:
		return "Thai"
	case Lao:
		return "Lao"
	case Khmer:
		return "Khmer"
	case Burmese:
		return "Burmese"
	}
	return "unknown"
}

// Loader builds the dictionary of a script. It is called at most once, the
// first time text in the script has to be segmented.
type Loader func() (*Dictionary, error)

type entry struct {
	once sync.Once
	load Loader
	dict *Dictionary
}

func (e *entry) dictionary(s Script) *Dictionary {
	e.once.Do(func() {
		d, err := e.load()
		if err != nil {
			// A dictionary is loaded once per process, so the warning
			// goes to the global logger rather than to the logger of
			// whichever rendering happened to load it.
			logging.Warnf(nil, "Cannot load the %s word dictionary, its text is not broken between words: %v", s, err)
			return
		}
		e.dict = d
	})
	return e.dict
}

var (
	registry   [numScripts]atomic.Pointer[entry]
	registered atomic.Bool
)

// Register makes load the source of the dictionary of script. A later
// registration for the same script replaces the earlier one.
func Register(script Script, load Loader) {
	if script >= numScripts || load == nil {
		return
	}
	registry[script].Store(&entry{load: load})
	registered.Store(true)
}

// Enabled reports whether any script has a dictionary, which lets callers
// skip scanning text that cannot be affected.
func Enabled() bool { return registered.Load() }

func dictionaryOf(s Script) *Dictionary {
	e := registry[s].Load()
	if e == nil {
		return nil
	}
	return e.dictionary(s)
}
