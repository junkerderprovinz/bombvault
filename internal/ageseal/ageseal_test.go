package ageseal

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
)

func TestWrapWriterRoundTrip(t *testing.T) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	plaintext := []byte("bombvault export payload \x00\x01\x02 with binary")

	var cipher bytes.Buffer
	w, err := WrapWriter(&cipher, []age.Recipient{id.Recipient()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(plaintext); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(cipher.Bytes(), plaintext) {
		t.Fatal("ciphertext must differ from plaintext")
	}

	r, err := age.Decrypt(bytes.NewReader(cipher.Bytes()), id)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("round-trip mismatch: got %q", got)
	}
}

func TestEncryptFileRoundTrip(t *testing.T) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "plain.bin")
	dst := filepath.Join(dir, "plain.bin.age")
	payload := bytes.Repeat([]byte("A"), 4096)
	if err := os.WriteFile(src, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EncryptFile(src, dst, []age.Recipient{id.Recipient()}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("EncryptFile must not remove the source")
	}
	cipher, err := os.ReadFile(dst) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(cipher, payload) {
		t.Fatal("ciphertext must differ from plaintext")
	}
	r, err := age.Decrypt(bytes.NewReader(cipher), id)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("decrypted file mismatch")
	}
}

func TestParseRecipients(t *testing.T) {
	id1, _ := age.GenerateX25519Identity()
	id2, _ := age.GenerateX25519Identity()

	t.Run("empty yields no recipients, no error", func(t *testing.T) {
		rs, err := ParseRecipients("   \n\t  ")
		if err != nil {
			t.Fatalf("empty must not error: %v", err)
		}
		if len(rs) != 0 {
			t.Fatalf("empty must yield no recipients, got %d", len(rs))
		}
	})

	t.Run("garbage errors", func(t *testing.T) {
		if _, err := ParseRecipients("garbage"); err == nil {
			t.Fatal("garbage must error")
		}
	})

	t.Run("multiple recipients with comments and blank lines", func(t *testing.T) {
		in := "# my keys\n" + id1.Recipient().String() + "\n\n" + id2.Recipient().String() + "\n"
		rs, err := ParseRecipients(in)
		if err != nil {
			t.Fatal(err)
		}
		if len(rs) != 2 {
			t.Fatalf("expected 2 recipients, got %d", len(rs))
		}
	})
}

func TestParseRecipientsRefusesWhatAgeCannotSealTo(t *testing.T) {
	classic, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	pq1, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	pq2, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	line := func(n int, r fmt.Stringer) string { return strings.Repeat(r.String()+"\n", n) }

	if rs, err := ParseRecipients(pq1.Recipient().String() + "\n" + pq2.Recipient().String()); err != nil || len(rs) != 2 {
		t.Fatalf("two post-quantum keys: %d recipients, %v", len(rs), err)
	}
	if rs, err := ParseRecipients(line(1024, classic.Recipient())); err != nil || len(rs) != 1024 {
		t.Fatalf("1024 keys: %d recipients, %v", len(rs), err)
	}
	for _, c := range []struct {
		name, list string
		want       error
	}{
		{"a classic and a post-quantum key", classic.Recipient().String() + "\n" + pq1.Recipient().String(), ErrMixedRecipients},
		{"1025 keys", line(1025, classic.Recipient()), ErrTooManyRecipients},
		{"something else", "garbage", ErrInvalidRecipient},
	} {
		if _, err := ParseRecipients(c.list); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

func TestParseRecipientsKeepsAPastedSecretKeyOutOfItsError(t *testing.T) {
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	_, err = ParseRecipients(id.Recipient().String() + "\n" + id.String())
	if !errors.Is(err, ErrInvalidRecipient) {
		t.Fatalf("a secret key among the recipients: %v, want %v", err, ErrInvalidRecipient)
	}
	if strings.Contains(err.Error(), id.String()) {
		t.Fatal("the error carries the secret key")
	}
}

// TestWrapWriterNoRecipients checks that no recipients is an error rather than
// a plaintext passthrough.
func TestWrapWriterNoRecipients(t *testing.T) {
	if _, err := WrapWriter(io.Discard, nil); err == nil {
		t.Fatal("WrapWriter with no recipients must error")
	}
	if err := EncryptFile("x", "y", nil); err == nil {
		t.Fatal("EncryptFile with no recipients must error")
	}
}
