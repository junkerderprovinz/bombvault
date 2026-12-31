package api

import (
	"net/url"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// programTagPrefix marks the program whose folder a snapshot holds. A computer
// that is lost takes its database along, so the backup says it as well.
const programTagPrefix = "bv:program:"

// programTags names the program a set was made for on its backup. The ID is
// escaped, since restic splits tags at a comma.
func programTags(p store.SetProgram) []string {
	if p.ID == "" {
		return nil
	}
	return []string{programTagPrefix + url.PathEscape(p.ID)}
}

// taggedProgram is the ID of the program a snapshot's tags name, or empty.
func taggedProgram(tags []string) string {
	for _, t := range tags {
		if escaped, ok := strings.CutPrefix(t, programTagPrefix); ok {
			id, err := url.PathUnescape(escaped)
			if err != nil {
				return ""
			}
			return id
		}
	}
	return ""
}

// recoveredProgram is what a set called name knows of its program when all
// there is of it are backups with these tags. Where the program keeps its
// folder is left open, since that was on another computer.
func (s *Service) recoveredProgram(name string, tags []string) store.SetProgram {
	id := taggedProgram(tags)
	if id == "" || !s.onDesktop() {
		return store.SetProgram{}
	}
	return store.SetProgram{ID: id, Name: name}
}
