package store

import (
	"bytes"
	"testing"
)

func TestANodePairedByComposeKeepsItsRowsAndLinkThroughThePhraseMigration(t *testing.T) {
	db := OpenMem(t)
	migrateThrough(t, db, nodePhraseMigration-1)
	if _, err := db.Exec(`INSERT INTO nodes (id, name, app_key_enc, relay_mode, relay_url, created_at, adopted_at) VALUES ('n1', 'vps', x'01', 'project', '', 1000, 1100)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE node_link SET home_id = 'home', adopted_at = 1200 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := New(db)
	n, err := r.GetNode("n1")
	if err != nil || n.MemberID != "" || n.AdoptedAt != 1100 {
		t.Fatalf("the node reads back as %+v (%v), want it paired by compose and adopted", n, err)
	}
	l, err := r.GetNodeLink()
	if err != nil || l.HomeID != "home" || l.AdoptedAt != 1200 || len(l.KeyEnc) != 0 || l.PlannerID != "" {
		t.Fatalf("the link reads back as %+v (%v), want the home it had and no key of its own", l, err)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations WHERE name = 'node_phrase_pairing'`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("a database that has the columns already: %v", err)
	}
}

func TestANodeAdoptedThroughThePhraseStartsOverWithTheHomeItNamesAndPlansItself(t *testing.T) {
	r := migratedRepo(t)
	if err := r.SetNodeLinkAdopted("old", 100); err != nil {
		t.Fatal(err)
	}
	if err := r.SetNodeLinkReleased(200); err != nil {
		t.Fatal(err)
	}
	if err := r.SetNodePlanner("home"); err != nil {
		t.Fatal(err)
	}
	want := NodeLink{HomeID: "home", KeyEnc: []byte{1, 2}, HomeKey: []byte{3}, RelayMode: "own", RelayURL: "https://relay.example.org"}
	if err := r.SetNodeLinkHome(want); err != nil {
		t.Fatal(err)
	}
	l, err := r.GetNodeLink()
	if err != nil {
		t.Fatal(err)
	}
	if l.HomeID != "home" || l.AdoptedAt != 0 || l.ReleasedAt != 0 || !bytes.Equal(l.KeyEnc, want.KeyEnc) || !bytes.Equal(l.HomeKey, want.HomeKey) ||
		l.RelayMode != "own" || l.RelayURL != want.RelayURL || l.PlannerID != "" {
		t.Fatalf("link = %+v", l)
	}
}

func TestANodeRowRemembersTheMemberItWasAdoptedFrom(t *testing.T) {
	r := migratedRepo(t)
	if err := r.AddNode(Node{ID: "n1", Name: "laptop", AppKeyEnc: []byte{1}, RelayMode: "project", MemberID: "m1"}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetNodeMember("n1", "m2"); err != nil {
		t.Fatal(err)
	}
	n, err := r.GetNode("n1")
	if err != nil || n.MemberID != "m2" {
		t.Fatalf("node = %+v, %v", n, err)
	}
	if err := r.SetNodeMember("gone", "m3"); err == nil {
		t.Error("a node that is not there took a member")
	}
}

func TestANodeRowKeepsItsKindAndWhetherItPlansItself(t *testing.T) {
	r := migratedRepo(t)
	if err := r.AddNode(Node{ID: "n1", Name: "laptop", AppKeyEnc: []byte{1}, RelayMode: "project", MemberID: "m1", Kind: NodeComputer, OwnPlan: true}); err != nil {
		t.Fatal(err)
	}
	if n, err := r.GetNode("n1"); err != nil || n.Kind != NodeComputer || !n.OwnPlan {
		t.Fatalf("node = %+v, %v", n, err)
	}
	if err := r.SetNodeOwnPlan("n1", false); err != nil {
		t.Fatal(err)
	}
	if n, err := r.GetNode("n1"); err != nil || n.OwnPlan {
		t.Fatalf("node once home plans it = %+v, %v", n, err)
	}
	if err := r.SetNodeOwnPlan("gone", false); err == nil {
		t.Error("a node that is not there took a plan")
	}
}

func TestANodePairedByComposeIsPlannedByHomeAfterTheKindMigration(t *testing.T) {
	db := OpenMem(t)
	migrateThrough(t, db, nodeKindMigration-1)
	if _, err := db.Exec(`INSERT INTO nodes (id, name, app_key_enc, relay_mode, relay_url, created_at, adopted_at) VALUES ('n1', 'vps', x'01', 'project', '', 1000, 1100)`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if n, err := New(db).GetNode("n1"); err != nil || n.OwnPlan || n.Kind != "" {
		t.Fatalf("the node reads back as %+v (%v), want a server home plans", n, err)
	}
}

func TestANodeRowKeepsTheSystemHomeLastHeard(t *testing.T) {
	r := migratedRepo(t)
	if err := r.AddNode(Node{ID: "n1", Name: "laptop", AppKeyEnc: []byte{1}, RelayMode: "project"}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetNodeOS("n1", "Windows"); err != nil {
		t.Fatal(err)
	}
	if n, err := r.GetNode("n1"); err != nil || n.OS != "Windows" {
		t.Fatalf("node = %+v, %v", n, err)
	}
	if err := r.SetNodeOS("gone", "Linux"); err == nil {
		t.Error("a node that is not there took a system")
	}
}
