package model

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var (
	articlePattern = regexp.MustCompile(`\b(the|a|an)\b`)
	tagPattern     = regexp.MustCompile(`<[^>]+>`)
)

// NormalizeMetadata reduces a metadata value to its comparable core: lowercase, no tags, articles,
// accents, punctuation or spacing. Letters of every script are kept, so non-Latin titles stay distinct.
func NormalizeMetadata(name string) string {
	// Accents go first: \b is ASCII-only, so an accented letter would otherwise split a word.
	name = articlePattern.ReplaceAllString(StripAccents(strings.ToLower(RemoveColorTags(name))), "")

	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}

		return -1
	}, name)
}

// RemoveColorTags strips rich-text tags such as <color=#f00>.
func RemoveColorTags(s string) string {
	return tagPattern.ReplaceAllString(s, "")
}

// StripAccents removes combining marks from Latin letters (é becomes e), so text compares equal across
// Unicode normal forms. Marks on other scripts stay, so ガ and カ, or й and и, remain distinct.
func StripAccents(s string) string {
	var b strings.Builder

	base := false

	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) && base {
			continue
		}

		base = unicode.Is(unicode.Latin, r)
		b.WriteRune(r)
	}

	return norm.NFC.String(b.String())
}
