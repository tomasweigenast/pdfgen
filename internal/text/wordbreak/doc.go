// Package wordbreak finds word boundaries in the scripts that are written
// without spaces between words (Thai, Lao, Khmer and Burmese) by looking
// words up in a dictionary, as UAX #14 prescribes for the Complex_Context
// (SA) line break class: the class cannot be broken with rules alone, so
// implementations have to tailor it with a dictionary (UAX #14 LB1, UAX #29
// §4.1).
//
// The package holds the algorithm and a registry, not the data. Dictionaries
// are provided by whoever links them in with Register; a script without a
// registered dictionary is not segmented. Each dictionary is loaded the
// first time text in its script is seen.
//
// The segmentation is a longest-match scan with a lookahead of three words
// that prefers the split which continues with more dictionary words, the
// approach of the DictionaryBreakEngine family of the ICU project
// (https://icu.unicode.org), whose word lists are the data this package was
// designed for. Text that is not in the dictionary stays attached to the
// neighbouring word instead of being cut character by character.
//
// The work done for a text is bounded: it is linear in the number of
// characters, and characters past MaxRunes are left unsegmented.
package wordbreak
