package inventory

import "testing"

func TestResolveName(t *testing.T) {
	cases := map[string]string{
		"Beef": "beef-stock", "beef stock": "beef-stock", "chicken": "chicken-stock",
		"demi-glace": "demi", "demi glace": "demi", "Onions": "onion", "carrots": "carrot",
		"leek": "leek", "  celery ": "celery",
		"Espagnole": "espagnole", "espagnole sauce": "espagnole", "espagnole-sauce": "espagnole",
	}
	for in, want := range cases {
		if got := ResolveName(in); got != want {
			t.Errorf("ResolveName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDisplayName(t *testing.T) {
	cases := map[string]string{"beef-stock": "beef stock", "demi": "demi-glace", "onion": "onion", "espagnole": "espagnole"}
	for in, want := range cases {
		if got := DisplayName(in); got != want {
			t.Errorf("DisplayName(%q) = %q, want %q", in, got, want)
		}
	}
}
