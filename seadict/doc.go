// Package seadict provides the word dictionaries that let pdfgen break
// Thai, Lao, Khmer and Burmese text between words.
//
// Those scripts are written without spaces, so a line can only be broken
// where a dictionary says a word ends (UAX #14, class SA). Without a
// dictionary such text is one unbreakable word that overflows its line.
// The dictionaries are about 0.6 MB compressed, so they are opt-in: import
// the package for its side effect in the program that renders text in
// these scripts.
//
//	import _ "github.com/tomasweigenast/pdfgen/seadict"
//
// Programs that do not import it are not affected and do not carry the
// data. The dictionaries are decoded the first time text in their script
// is laid out.
//
// The word lists come from the ICU project and are distributed under the
// licenses in the LICENSE file next to this one.
package seadict
