package main

import "strings"

// firstAppleLanguage is the first language of the list `defaults read -g
// AppleLanguages` prints, such as de-DE, or en when it names none.
func firstAppleLanguage(list string) string {
	_, rest, ok := strings.Cut(list, `"`)
	if !ok {
		return "en"
	}
	lang, _, ok := strings.Cut(rest, `"`)
	if !ok || lang == "" {
		return "en"
	}
	return lang
}
