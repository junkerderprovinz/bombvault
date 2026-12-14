package main

import "testing"

func TestFirstAppleLanguageTakesTheTopOfTheList(t *testing.T) {
	list := "(\n    \"de-DE\",\n    \"en-DE\"\n)\n"
	if got := firstAppleLanguage(list); got != "de-DE" {
		t.Errorf("firstAppleLanguage = %q, want de-DE", got)
	}
}

func TestFirstAppleLanguageFallsBackToEnglish(t *testing.T) {
	for _, list := range []string{"", "(\n)\n", "no list at all"} {
		if got := firstAppleLanguage(list); got != "en" {
			t.Errorf("firstAppleLanguage(%q) = %q, want en", list, got)
		}
	}
}
