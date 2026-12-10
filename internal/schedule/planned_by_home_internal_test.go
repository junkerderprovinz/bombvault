package schedule

import (
	"slices"
	"sync"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestAnInstanceAHomePlansSkipsItsOwnContainerAndFolderRoundsWithoutAPing(t *testing.T) {
	var mu sync.Mutex
	var events []string
	record := func(e string) {
		mu.Lock()
		events = append(events, e)
		mu.Unlock()
	}
	taken := func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := events
		events = nil
		return out
	}
	planned := true
	sc := New(func(name string) error { record("backup:" + name); return nil },
		func() ([]store.Target, error) {
			return []store.Target{{ContainerName: "plex", IncludeInSchedule: true}}, nil
		})
	sc.SetFilesJob(func(id string) error { record("files:" + id); return nil },
		func() ([]store.FileSet, error) { return []store.FileSet{{ID: "docs", Enabled: true}}, nil })
	sc.SetHealthchecksAggregator(
		func(domain string) { record("start:" + domain) },
		func(domain string, _, _ int, _ []ItemFailure) { record("finish:" + domain) },
	)
	sc.SetPlannedByHome(func() bool { return planned })
	if err := sc.Reload(store.Settings{ContainersEnabled: true, ContainersSchedule: "daily 03:00", FilesEnabled: true, FilesSchedule: "daily 04:00"}); err != nil {
		t.Fatal(err)
	}

	fireDomain(t, sc, "containers")
	fireDomain(t, sc, "files")
	if got := taken(); len(got) != 0 {
		t.Errorf("rounds while a home plans the instance = %v, want none and no ping", got)
	}

	planned = false
	fireDomain(t, sc, "containers")
	fireDomain(t, sc, "files")
	got := taken()
	for _, want := range []string{"start:containers", "backup:plex", "finish:containers", "start:files", "files:docs", "finish:files"} {
		if !slices.Contains(got, want) {
			t.Errorf("rounds on its own plan = %v, missing %s", got, want)
		}
	}
}

func TestAnInstanceAHomePlansLeavesTheOffSiteCopiesOfItsContainersAndFoldersToThatHome(t *testing.T) {
	settings := store.Settings{
		ContainersEnabled: true, ContainersOffsiteSchedule: "daily 05:00",
		FilesEnabled: true, FilesOffsiteSchedule: "daily 05:30",
		FlashEnabled: true, FlashOffsiteSchedule: "daily 06:00",
	}
	for _, planned := range []bool{false, true} {
		sc := New(func(string) error { return nil }, func() ([]store.Target, error) { return nil, nil })
		var copied []string
		sc.SetOffsiteJob(func(domain string) error {
			copied = append(copied, domain)
			return nil
		})
		sc.SetPlannedByHome(func() bool { return planned })

		fireJob(t, sc, settings, "offsite")

		slices.Sort(copied)
		want := []string{"containers", "files", "flash"}
		if planned {
			want = []string{"flash"}
		}
		if !slices.Equal(copied, want) {
			t.Errorf("planned %v: off-site copies = %v, want %v", planned, copied, want)
		}
	}
}
