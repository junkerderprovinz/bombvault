package lockbox_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/sealedkey"

	"github.com/junkerderprovinz/bombvault/internal/lockbox"
)

// withCodes is a server with a password and its recovery codes.
func withCodes(t *testing.T) (*lockbox.Box, []string) {
	t.Helper()
	b := machine{"board"}.open(t, t.TempDir(), "")
	if err := b.SetPassword("owner", password); err != nil {
		t.Fatal(err)
	}
	b.Wait()
	codes, err := b.NewCodes()
	if err != nil {
		t.Fatal(err)
	}
	return b, codes
}

func copyOf(t *testing.T, b *lockbox.Box, plain string) []byte {
	t.Helper()
	seals, err := b.CodeSeals()
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := b.SealCopy(seals, []byte(plain))
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

func TestEachOfTheFiveCodesOpensACopy(t *testing.T) {
	b, codes := withCodes(t)
	sealed := copyOf(t, b, "the kit")
	if len(codes) != 5 {
		t.Fatalf("%d codes", len(codes))
	}
	for i, code := range codes {
		if got, err := lockbox.OpenCopy(sealed, code); err != nil || string(got) != "the kit" {
			t.Errorf("code %d opens %q, %v", i+1, got, err)
		}
	}
	if got, err := lockbox.OpenCopy(sealed, strings.ToUpper(strings.ReplaceAll(codes[0], "-", " "))); err != nil || string(got) != "the kit" {
		t.Errorf("a code typed another way opens %q, %v", got, err)
	}
}

func TestAPasswordOpensNoCopy(t *testing.T) {
	b, _ := withCodes(t)
	sealed := copyOf(t, b, "the kit")
	for _, secret := range []string{password, "aaaaa-bbbbb-ccccc-ddddd", ""} {
		if got, err := lockbox.OpenCopy(sealed, secret); !errors.Is(err, sealedkey.ErrWrong) {
			t.Errorf("%q opens %q, %v", secret, got, err)
		}
	}
}

func TestACopyCarriesNeitherAPasswordsLockNorTheKey(t *testing.T) {
	b, _ := withCodes(t)
	sealed := copyOf(t, b, "the kit")
	var parts struct {
		Seals map[string]json.RawMessage `json:"seals"`
	}
	if err := json.Unmarshal(sealed, &parts); err != nil {
		t.Fatal(err)
	}
	for name := range parts.Seals {
		if name != "version" && name != "codes" && name != "check" {
			t.Errorf("the copy carries %q of the key's file", name)
		}
	}
	for name, secret := range map[string]string{
		"key": appKey(t, b), "key as the file spells it": base64.StdEncoding.EncodeToString(b.Key()), "key's bytes": string(b.Key()), "content": "the kit",
	} {
		if bytes.Contains(sealed, []byte(secret)) {
			t.Errorf("the copy carries the %s in the clear", name)
		}
	}
}

func TestAUsedCodeDoesNotOpenALaterCopy(t *testing.T) {
	b, codes := withCodes(t)
	before, err := b.CodeSeals()
	if err != nil {
		t.Fatal(err)
	}
	if err := b.UseCode(codes[1]); err != nil {
		t.Fatal(err)
	}
	after, err := b.CodeSeals()
	if err != nil || bytes.Equal(before, after) {
		t.Fatalf("the seals did not change with a used code: %v", err)
	}
	sealed := copyOf(t, b, "the kit")
	if _, err := lockbox.OpenCopy(sealed, codes[1]); !errors.Is(err, sealedkey.ErrWrong) {
		t.Errorf("the used code: %v", err)
	}
	if _, err := lockbox.OpenCopy(sealed, codes[2]); err != nil {
		t.Error(err)
	}
}

func TestAChangedPasswordLeavesTheSealsOfTheCodes(t *testing.T) {
	b, _ := withCodes(t)
	before, err := b.CodeSeals()
	if err != nil {
		t.Fatal(err)
	}
	if err := b.SetPassword("owner", "another long password"); err != nil {
		t.Fatal(err)
	}
	if after, err := b.CodeSeals(); err != nil || !bytes.Equal(before, after) {
		t.Errorf("%s became %s, %v", before, after, err)
	}
}

func TestWithoutAnUnusedCodeThereAreNoSeals(t *testing.T) {
	bare := machine{"board"}.open(t, t.TempDir(), "")
	if _, err := bare.CodeSeals(); !errors.Is(err, lockbox.ErrNoCodes) {
		t.Errorf("a server without a password: %v", err)
	}
	b, codes := withCodes(t)
	for _, code := range codes {
		if err := b.UseCode(code); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.CodeSeals(); !errors.Is(err, lockbox.ErrNoCodes) {
		t.Errorf("with every code used: %v", err)
	}
}

// A keeper can hand out what it likes, and a key in the clear would open for
// any code.
func TestACopyWithAKeyOfItsKeepersMakingDoesNotOpen(t *testing.T) {
	b, codes := withCodes(t)
	keeper := machine{"another board"}.open(t, t.TempDir(), "")
	key := base64.StdEncoding.EncodeToString(keeper.Key())
	seals := []byte(`{"check":"","key":"` + key + `","version":1}`)
	planted, err := keeper.SealCopy(seals, []byte("the keeper's kit"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := lockbox.OpenCopy(planted, codes[0]); err == nil {
		t.Errorf("it opens as %q", got)
	}

	// The seals of one copy around the content of another.
	var parts map[string]json.RawMessage
	if err := json.Unmarshal(copyOf(t, b, "the kit"), &parts); err != nil {
		t.Fatal(err)
	}
	var foreign map[string]json.RawMessage
	if err := json.Unmarshal(planted, &foreign); err != nil {
		t.Fatal(err)
	}
	parts["content"] = foreign["content"]
	mixed, err := json.Marshal(parts)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := lockbox.OpenCopy(mixed, codes[0]); !errors.Is(err, lockbox.ErrNotACopy) {
		t.Errorf("a mixed copy opens as %q, %v", got, err)
	}
	if _, err := lockbox.OpenCopy([]byte("junk"), codes[0]); !errors.Is(err, lockbox.ErrNotACopy) {
		t.Errorf("junk: %v", err)
	}
}

func TestOpeningACopyLeavesNothingBehind(t *testing.T) {
	b, codes := withCodes(t)
	sealed := copyOf(t, b, "the kit")
	tmp := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, tmp)
	}
	if _, err := lockbox.OpenCopy(sealed, codes[0]); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
		t.Errorf("%v is left, %v", left, err)
	}
}
