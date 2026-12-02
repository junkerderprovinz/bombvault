package ageseal

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
	"filippo.io/age/armor"
)

// The keys the files in testdata are sealed to. They were made for these files
// and open nothing else.
const (
	fixtureX25519Identity = "AGE-SECRET-KEY-1DW32V9T4MAPRHUJ8HVPRAAPDTR04WAJKHKX6HD8YTRQZ3WJEAH8QYLU0PM"
	fixtureHybridIdentity = "AGE-SECRET-KEY-PQ-1RZHPTLK4DSUVQNPHZ8W226FXMTWCNH7SKPEYA95G3Q9C927T46XSDKL84C"
)

// TestOpensFilesSealedByEarlierReleases opens what BombVault 10.7.2 sealed with
// age 1.3.2: an export from EncryptFile, a recovery kit from SealArmored and an
// export streamed through WrapWriter to a post-quantum key. Installs keep such
// files for years, so every later age has to open them.
func TestOpensFilesSealedByEarlierReleases(t *testing.T) {
	x25519, err := age.ParseX25519Identity(fixtureX25519Identity)
	if err != nil {
		t.Fatal(err)
	}
	hybrid, err := age.ParseHybridIdentity(fixtureHybridIdentity)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		file    string
		armored bool
		id      age.Identity
		want    []byte
	}{
		// Exactly one 64 KiB chunk, the length at which age has to retry the
		// last chunk as the final one.
		{"x25519.age", false, x25519, bytes.Repeat([]byte("0123456789abcdef"), 4096)},
		{"x25519-kit.age", true, x25519, []byte("# BombVault recovery kit\n\nA kit sealed for the fixture.\n")},
		{"hybrid.age", false, hybrid, []byte("An export sealed to a post-quantum key.\n")},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			sealed, err := os.ReadFile(filepath.Join("testdata", c.file))
			if err != nil {
				t.Fatal(err)
			}
			var src io.Reader = bytes.NewReader(sealed)
			if c.armored {
				src = armor.NewReader(src)
			}
			r, err := age.Decrypt(src, c.id)
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, c.want) {
				t.Fatalf("opened to %d bytes that differ from the %d sealed", len(got), len(c.want))
			}
		})
	}
}
