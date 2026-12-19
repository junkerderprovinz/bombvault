package androidapps_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

var sample = []androidapps.App{
	{Package: "org.example.notes", Label: "Notes"},
	{Package: "org.example.mail", Label: "Mail Client"},
	{Package: "com.android.settings", Label: "Settings", System: true},
}

func packages(apps []androidapps.App) []string {
	var out []string
	for _, a := range apps {
		out = append(out, a.Package)
	}
	return out
}

func TestUserAppsRuleLeavesSystemAppsOut(t *testing.T) {
	tpl := androidapps.Template{Select: androidapps.Selector{User: true}}
	got := packages(tpl.Matching(sample))
	if len(got) != 2 || got[0] != "org.example.mail" || got[1] != "org.example.notes" {
		t.Fatalf("got %v, want the two user apps sorted by label", got)
	}
}

func TestSystemAppsRule(t *testing.T) {
	tpl := androidapps.Template{Select: androidapps.Selector{System: true}}
	if got := packages(tpl.Matching(sample)); len(got) != 1 || got[0] != "com.android.settings" {
		t.Fatalf("got %v", got)
	}
}

func TestPickedListRuleNamesPackages(t *testing.T) {
	tpl := androidapps.Template{Select: androidapps.Selector{Packages: []string{"com.android.settings", "org.example.gone"}}}
	if got := packages(tpl.Matching(sample)); len(got) != 1 || got[0] != "com.android.settings" {
		t.Fatalf("a picked app that is not installed is not there: %v", got)
	}
}

func TestLabelRuleIgnoresCase(t *testing.T) {
	tpl := androidapps.Template{Select: androidapps.Selector{Label: "mail"}}
	if got := packages(tpl.Matching(sample)); len(got) != 1 || got[0] != "org.example.mail" {
		t.Fatalf("got %v", got)
	}
}

func TestRulesAddUp(t *testing.T) {
	tpl := androidapps.Template{Select: androidapps.Selector{System: true, Label: "notes"}}
	if got := packages(tpl.Matching(sample)); len(got) != 2 {
		t.Fatalf("a system rule and a label rule together match both: %v", got)
	}
}

func TestEmptyRuleMatchesNothing(t *testing.T) {
	if got := (androidapps.Template{}).Matching(sample); len(got) != 0 {
		t.Fatalf("a template that selects nothing must not back up everything: %v", got)
	}
}

func TestANewlyInstalledAppIsPickedUpAndNamedAsNew(t *testing.T) {
	tpl := androidapps.Template{Select: androidapps.Selector{User: true}}
	backedUp := map[string]bool{"org.example.notes": true, "org.example.mail": true}
	all, fresh := tpl.Pick(sample, backedUp)
	if len(all) != 2 || len(fresh) != 0 {
		t.Fatalf("nothing new yet: all %v fresh %v", packages(all), packages(fresh))
	}
	installed := append(slicesClone(sample), androidapps.App{Package: "org.example.maps", Label: "Maps"})
	all, fresh = tpl.Pick(installed, backedUp)
	if len(all) != 3 || len(fresh) != 1 || fresh[0].Package != "org.example.maps" {
		t.Fatalf("the new app must be in the run and named new: all %v fresh %v", packages(all), packages(fresh))
	}
}

func slicesClone(a []androidapps.App) []androidapps.App { return append([]androidapps.App(nil), a...) }

func TestShippedTemplates(t *testing.T) {
	ready := androidapps.ReadyTemplates()
	want := map[string][]androidapps.Part{
		"apps-only":     {androidapps.PartAPK},
		"apps-and-data": {androidapps.PartAPK, androidapps.PartData, androidapps.PartDeviceData},
		"everything":    {androidapps.PartAPK, androidapps.PartData, androidapps.PartDeviceData, androidapps.PartExternal, androidapps.PartMedia},
	}
	if len(ready) != 3 {
		t.Fatalf("want three ready templates, got %d", len(ready))
	}
	for _, tpl := range ready {
		parts, ok := want[tpl.ID]
		if !ok || !tpl.Builtin || !tpl.Select.User {
			t.Fatalf("unexpected ready template %+v", tpl)
		}
		if len(tpl.Parts) != len(parts) {
			t.Fatalf("%s parts: got %v want %v", tpl.ID, tpl.Parts, parts)
		}
		for i := range parts {
			if tpl.Parts[i] != parts[i] {
				t.Fatalf("%s parts: got %v want %v", tpl.ID, tpl.Parts, parts)
			}
		}
	}
}

func TestCopyOfAReadyTemplateIsEditableAndNew(t *testing.T) {
	src := androidapps.ReadyTemplates()[0]
	c := src.Copy("My apps")
	if c.Builtin || c.ID != "" || c.Name != "My apps" || len(c.Parts) != len(src.Parts) {
		t.Fatalf("copy wrong: %+v", c)
	}
	c.Parts[0] = androidapps.PartMedia
	if src.Parts[0] == androidapps.PartMedia {
		t.Fatal("a copy must not share the parts of the ready template")
	}
}

func TestValidate(t *testing.T) {
	ok := androidapps.Template{Name: "x", Select: androidapps.Selector{User: true}, Parts: []androidapps.Part{androidapps.PartAPK}, Cadence: "daily 02:00"}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid template refused: %v", err)
	}
	bad := map[string]androidapps.Template{
		"no name":      {Select: ok.Select, Parts: ok.Parts},
		"no rule":      {Name: "x", Parts: ok.Parts},
		"no parts":     {Name: "x", Select: ok.Select},
		"unknown part": {Name: "x", Select: ok.Select, Parts: []androidapps.Part{"photos"}},
		"bad cadence":  {Name: "x", Select: ok.Select, Parts: ok.Parts, Cadence: "whenever"},
	}
	for name, tpl := range bad {
		if tpl.Validate() == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestKeepDefaultsToThreeAndIsBounded(t *testing.T) {
	if (androidapps.Template{}).KeepOrDefault() != 3 || (androidapps.Template{Keep: 7}).KeepOrDefault() != 7 {
		t.Fatal("keep default wrong")
	}
	tpl := androidapps.Template{Name: "x", Select: androidapps.Selector{User: true}, Parts: []androidapps.Part{androidapps.PartAPK}, Keep: 1000}
	if tpl.Validate() == nil {
		t.Fatal("keeping a thousand backups of a part must be refused")
	}
}
