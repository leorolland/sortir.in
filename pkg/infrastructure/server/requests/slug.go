package requests

import "strings"

// accentReplacer folds the accented characters French city names are written
// with to their ASCII base letter (plus œ/æ, which appear in commune names).
var accentReplacer = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i",
	"ô", "o", "ö", "o",
	"ù", "u", "û", "u", "ü", "u",
	"ÿ", "y",
	"ç", "c",
	"ñ", "n",
	"œ", "oe", "æ", "ae",
)

// slugify folds a city name into an ASCII URL slug (ADR 0013): lowercase,
// accents folded, every non-alphanumeric run collapsed to a single '-',
// leading and trailing '-' trimmed. "Châteauroux" → "chateauroux",
// "Val-d'Oise" → "val-d-oise", "Alpes-Maritimes (06)" → "alpes-maritimes-06".
func slugify(name string) string {
	folded := accentReplacer.Replace(strings.ToLower(name))

	var slug strings.Builder
	previousDash := true // start dashed so leading separators are never written
	for _, r := range folded {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			slug.WriteRune(r)
			previousDash = false
			continue
		}
		if !previousDash {
			slug.WriteRune('-')
			previousDash = true
		}
	}

	return strings.TrimSuffix(slug.String(), "-")
}
