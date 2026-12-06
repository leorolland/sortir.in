package collector

import (
	"regexp"
	"strings"
	"unicode"
)

var frenchPostalCodeRegex = regexp.MustCompile(`\b\d{5}\b`)

// arrondissementRegex matches a trailing arrondissement mention
// ("… 69002 Lyon 1er arrondissement"), part of the address, not of the
// commune name.
var arrondissementRegex = regexp.MustCompile(`(?i)\s+\d+\s*(?:er|ème|eme|è|e)?\s*arrondissement$`)

// cityFromFrenchAddress extracts the city name from a French postal address:
// the text that follows the postal code, in both the comma-separated form
// ("43 Rue Saint-Honoré, 75001 Paris, France") and the compact one ("7 Place
// de la Rotonde 75001 Paris"). It returns "" when no postal code is present
// or nothing city-like follows it: a missing or unparseable address must
// leave the event without a city, never fail it.
func cityFromFrenchAddress(address string) string {
	address = strings.TrimSpace(address)
	if address == "" {
		return ""
	}

	matches := frenchPostalCodeRegex.FindAllStringIndex(address, -1)
	if len(matches) == 0 {
		return ""
	}

	after := address[matches[len(matches)-1][1]:]
	after = strings.TrimLeft(after, " ,–-")
	if comma := strings.IndexByte(after, ','); comma >= 0 {
		after = after[:comma]
	}
	after = trimFrenchAddressSuffixes(after)
	if !cityLikeName(after) {
		return ""
	}
	return after
}

// trimFrenchAddressSuffixes removes the non-city tail of a city fragment:
// the country ("… Paris France"), the CEDEX routing mention ("… Paris CEDEX
// 1") and the arrondissement mention ("… Lyon 1er arrondissement").
func trimFrenchAddressSuffixes(s string) string {
	if n := len(s); n >= 7 && strings.EqualFold(s[n-7:], " France") {
		s = strings.TrimSpace(s[:n-7])
	}
	s = arrondissementRegex.ReplaceAllString(s, "")
	if idx := strings.Index(strings.ToLower(s), " cedex"); idx > 0 {
		s = strings.TrimSpace(s[:idx])
	}
	return s
}

// cityLikeName rejects the leftover fragments that cannot be a city name:
// empty text, a bare country, digits, or unreasonably long text.
func cityLikeName(s string) bool {
	if s == "" || len(s) > 60 {
		return false
	}
	if strings.EqualFold(s, "France") {
		return false
	}
	for _, r := range s {
		if unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
