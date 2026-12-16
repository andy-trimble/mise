package inventory

import "strings"

var aliases = map[string]string{
	"beef": "beef-stock", "beef stock": "beef-stock", "beef-stock": "beef-stock",
	"chicken": "chicken-stock", "chicken stock": "chicken-stock", "chicken-stock": "chicken-stock",
	"demi": "demi", "demi-glace": "demi", "demi glace": "demi", "demiglace": "demi",
	"espagnole": "espagnole", "espagnole sauce": "espagnole", "espagnole-sauce": "espagnole",
	"onion": "onion", "onions": "onion",
	"carrot": "carrot", "carrots": "carrot",
	"celery": "celery",
}

var displayNames = map[string]string{
	"beef-stock": "beef stock", "chicken-stock": "chicken stock", "demi": "demi-glace",
}

// ResolveName maps user-typed names and aliases to canonical item names.
// Unknown names are returned lowercased and trimmed.
func ResolveName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if a, ok := aliases[s]; ok {
		return a
	}
	return s
}

// DisplayName is the human-readable name of a canonical item name.
func DisplayName(item string) string {
	if d, ok := displayNames[item]; ok {
		return d
	}
	return item
}
