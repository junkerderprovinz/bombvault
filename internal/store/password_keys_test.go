package store_test

import (
	"context"
	"slices"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/signin"
	"github.com/junkerderprovinz/parleyport/kit/signin/sqlstore"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestThePasswordOpensTheBackupsFromTheStart(t *testing.T) {
	r := newMCPRepo(t)
	s, err := r.GetSettings()
	if err != nil || !s.PasswordOpensBackups {
		t.Fatalf("a fresh install has it at %v, %v", s.PasswordOpensBackups, err)
	}
	if _, err := r.MutateSettings(func(s *store.Settings) error {
		s.PasswordOpensBackups = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if s, err = r.GetSettings(); err != nil || s.PasswordOpensBackups {
		t.Fatalf("switched off it reads %v, %v", s.PasswordOpensBackups, err)
	}
}

func TestAPasswordKeyIsKeptPerRepository(t *testing.T) {
	r := newMCPRepo(t)
	nas := store.PasswordKey{Repo: "/mnt/nas/files", KeyID: "k1", State: store.PasswordKeyHeld, Mark: "m1", At: 100}
	box := store.PasswordKey{Repo: "s3:box/files", State: store.PasswordKeyUnsettled, At: 100}
	for _, k := range []store.PasswordKey{box, nas} {
		if err := r.SavePasswordKey(k); err != nil {
			t.Fatal(err)
		}
	}
	box.KeyID, box.State, box.Mark, box.At = "k2", store.PasswordKeyOlder, "m1", 200
	if err := r.SavePasswordKey(box); err != nil {
		t.Fatal(err)
	}
	got, err := r.PasswordKeys()
	if want := []store.PasswordKey{nas, box}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("keys = %+v (%v), want %+v", got, err, want)
	}

	if err := store.DoubtPasswordKeys(r.DB()); err != nil {
		t.Fatal(err)
	}
	got, err = r.PasswordKeys()
	if err != nil || len(got) != 2 || got[0].Mark != "" || got[1].Mark != "" {
		t.Fatalf("in doubt they still count for a password: %+v, %v", got, err)
	}
	if err := r.ForgetPasswordKey(nas.Repo); err != nil {
		t.Fatal(err)
	}
	if got, err = r.PasswordKeys(); err != nil || len(got) != 1 || got[0].Repo != box.Repo {
		t.Fatalf("after one was forgotten: %+v, %v", got, err)
	}
}

func TestADatabaseWithoutPasswordKeysHasNoneToDoubt(t *testing.T) {
	r := newMCPRepo(t)
	if _, err := r.DB().Exec(`DROP TABLE password_keys`); err != nil {
		t.Fatal(err)
	}
	if err := store.DoubtPasswordKeys(r.DB()); err != nil {
		t.Fatal(err)
	}
}

func TestTheMarkOfAShortPasswordIsReplaced(t *testing.T) {
	r := newMCPRepo(t)
	for _, mark := range []string{"", "m1", "m2"} {
		if mark != "" {
			if err := r.SetShortPassword(mark); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := r.ShortPassword(); err != nil || got != mark {
			t.Fatalf("mark = %q, %v, want %q", got, err, mark)
		}
	}
}

func TestThePasswordHashOfAnAccountIsRead(t *testing.T) {
	r := newMCPRepo(t)
	ctx := context.Background()
	docs, err := sqlstore.New(ctx, r.DB(), store.SignInTable)
	if err != nil {
		t.Fatal(err)
	}
	for id, data := range map[string]string{
		"owner":  `{"id":"owner","password":"argon"}`,
		"older":  `{"id":"older","legacyPassword":"scrypt"}`,
		"google": `{"id":"google","via":"service"}`,
	} {
		if err := docs.Apply(ctx, signin.Doc{Kind: "account", ID: id, Data: []byte(data)}); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[string]string{"owner": "argon", "older": "scrypt", "google": "", "nobody": ""} {
		if got, err := r.PasswordHashOf(id); err != nil || got != want {
			t.Errorf("%s has %q, %v, want %q", id, got, err, want)
		}
	}
}
