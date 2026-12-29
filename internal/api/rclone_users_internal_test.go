package api

import (
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

const twoRemotes = "[vault]\ntype = drive\n\n[spare]\ntype = b2\naccount = a\n"

func (f *placementFixture) setContainersPath(path string) {
	f.t.Helper()
	settings, err := f.st.GetSettings()
	if err != nil {
		f.t.Fatal(err)
	}
	settings.ContainersPath = path
	if err := f.st.UpdateSettings(settings); err != nil {
		f.t.Fatal(err)
	}
}

// remoteUserNames is who the answer of GET /api/rclone says uses a remote.
func (f *placementFixture) remoteUserNames(remote string) []string {
	f.t.Helper()
	res := f.do("GET", "/api/rclone", nil)
	usedBy, _ := res["usedBy"].(map[string]any)
	users, listed := usedBy[remote].([]any)
	if !listed {
		f.t.Fatalf("answer = %v, want the users of %s", res, remote)
	}
	names := []string{}
	for _, u := range users {
		names = append(names, u.(map[string]any)["name"].(string))
	}
	return names
}

func TestAnUnusedRcloneRemoteIsDeletedAndTheOthersStay(t *testing.T) {
	f := newPlacementFixture(t)
	f.rcloneConf(twoRemotes)
	f.destination("Vault", vaultRepo)

	if res := f.do("DELETE", "/api/rclone/spare", nil); res["ok"] != true {
		t.Fatalf("answer = %v", res)
	}
	if got := f.storedRcloneConf(); got != "[vault]\ntype = drive\n" {
		t.Fatalf("stored config = %q, want vault alone", got)
	}
}

func TestDeletingAnUnknownRcloneRemoteSaysItIsNotThere(t *testing.T) {
	f := newPlacementFixture(t)
	f.rcloneConf(twoRemotes)

	if res := f.do("DELETE", "/api/rclone/gone", nil); res["ok"] != false || res["error"] != errUnknownRemote.Error() {
		t.Fatalf("answer = %v, want the remote named as missing", res)
	}
	if got := f.storedRcloneConf(); got != twoRemotes {
		t.Fatalf("stored config = %q, want it unchanged", got)
	}
}

func TestARemoteIsDeletedByTheNameItIsListedUnder(t *testing.T) {
	for name, conf := range map[string]string{
		"my drive": "[my drive]\ntype = drive\n",
		"nas.copy": "[nas.copy]\ntype = drive\n",
		"padded":   "[ padded ]\ntype = drive\n",
		"indented": "  [indented]\ntype = drive\n",
	} {
		t.Run(name, func(t *testing.T) {
			f := newPlacementFixture(t)
			f.rcloneConf(conf)
			if got := parseRcloneRemotes(conf); !slices.Equal(got, []string{name}) {
				t.Fatalf("listed = %v, want %s", got, name)
			}
			if res := f.do("DELETE", "/api/rclone/"+strings.ReplaceAll(name, " ", "%20"), nil); res["ok"] != true {
				t.Fatalf("answer = %v", res)
			}
			if got := f.storedRcloneConf(); got != "" {
				t.Fatalf("stored config = %q, want it empty", got)
			}
		})
	}
}

func TestARemoteInUseStaysAndNamesItsUsers(t *testing.T) {
	for name, tc := range map[string]struct {
		conf  string
		setUp func(f *placementFixture) error
		want  string
	}{
		"destination": {
			setUp: func(f *placementFixture) error { f.destination("Box", vaultRepo); return nil },
			want:  "Box",
		},
		"copy to a destination": {
			setUp: func(f *placementFixture) error {
				f.tickDestination(f.destination("Box", vaultRepo), "vms")
				return nil
			},
			want: "Box",
		},
		"own folder": {
			setUp: func(f *placementFixture) error { f.setContainersPath(vaultRepo + "/containers"); return nil },
			want:  "bv",
		},
		"folder an own folder left": {
			setUp: func(f *placementFixture) error {
				f.setContainersPath(vaultRepo + "/containers")
				f.setContainersPath("backups/containers")
				return nil
			},
			want: vaultRepo + "/containers",
		},
		"target the storage page hides": {
			setUp: func(f *placementFixture) error {
				_, err := f.st.UpsertOffsiteTarget(store.OffsiteTarget{Domain: "vms", Name: "Left behind", Repo: vaultRepo + "/vms"})
				return err
			},
			want: "Left behind",
		},
		"named repository": {
			setUp: func(f *placementFixture) error {
				_, err := f.st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "Archive", Repo: vaultRepo + "/archive"})
				return err
			},
			want: "Archive",
		},
		"direct repository beside a copy": {
			setUp: func(f *placementFixture) error {
				copies := f.tickDestination(f.destination("Box", vaultRepo), "vms")
				_, err := f.st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "Direct", Repo: vaultRepo + "/vms-direct", CompanionOf: copies.ID})
				return err
			},
			want: "Box",
		},
		"pull source": {
			setUp: func(f *placementFixture) error {
				_, err := f.st.CreatePullSource(store.PullSource{Name: "Tower", Repo: vaultRepo, ResticPasswordEnc: []byte("x"), Domain: "vms"})
				return err
			},
			want: "Tower",
		},
		"received repository": {
			setUp: func(f *placementFixture) error {
				_, err := f.st.CreateReceivedRepo(store.ReceivedRepo{Name: "Next door", Repo: vaultRepo, LegacyAppKeyEnc: []byte("x")})
				return err
			},
			want: "Next door",
		},
		"address without the rclone prefix": {
			setUp: func(f *placementFixture) error {
				_, err := f.st.CreateReceivedRepo(store.ReceivedRepo{Name: "Next door", Repo: "vault:bv", LegacyAppKeyEnc: []byte("x")})
				return err
			},
			want: "Next door",
		},
		"address with options of its own": {
			setUp: func(f *placementFixture) error { f.destination("Box", "rclone:vault,chunk_size=8M:bv"); return nil },
			want:  "Box",
		},
		"address of a crypt over it": {
			setUp: func(f *placementFixture) error {
				f.destination("Box", `rclone::crypt,remote="vault:secret":bv`)
				return nil
			},
			want: "Box",
		},
		"crypt": {
			conf: "[secret]\ntype = crypt\nremote = vault:secret\n",
			want: "secret",
		},
		"union": {
			conf: "[pool]\ntype = union\nupstreams = other:a vault:b:ro\n",
			want: "pool",
		},
		"combine": {
			conf: "[all]\ntype = combine\nupstreams = a=other: \"my docs=vault:docs\"\n",
			want: "all",
		},
		"remote that takes its missing options from it": {
			conf: "[vault.team]\nteam_drive = 7\n",
			want: "vault.team",
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPlacementFixture(t)
			f.rcloneConf(twoRemotes + "\n" + tc.conf)
			if tc.setUp != nil {
				if err := tc.setUp(f); err != nil {
					t.Fatal(err)
				}
			}

			if got := f.remoteUserNames("vault"); !slices.Equal(got, []string{tc.want}) {
				t.Errorf("users of vault = %v, want %s", got, tc.want)
			}
			if got := f.remoteUserNames("spare"); len(got) != 0 {
				t.Errorf("users of spare = %v, want none", got)
			}
			res := f.do("DELETE", "/api/rclone/vault", nil)
			if want := "vault is still used by " + tc.want; res["ok"] != false || res["error"] != want {
				t.Errorf("answer = %v, want %q", res, want)
			}
			if !strings.Contains(f.storedRcloneConf(), "[vault]") {
				t.Error("vault was deleted")
			}
		})
	}
}

func TestRemovingALocationKeepsTheRemoteAnotherOneBuildsOn(t *testing.T) {
	f := newPlacementFixture(t)
	f.rcloneConf("[vault]\ntype = drive\n\n[secret]\ntype = crypt\nremote = vault:secret\n")
	vault := f.destination("Vault", vaultRepo)

	if err := f.svc.DeleteDestination(vault.ID); err != nil {
		t.Fatal(err)
	}
	if got := parseRcloneRemotes(f.storedRcloneConf()); !slices.Equal(got, []string{"vault", "secret"}) {
		t.Fatalf("remotes = %v, want vault kept for secret", got)
	}
}
