// Package ageseal seals BombVault's plain exports (the tar.gz, xml and zip files
// written outside restic) with age, so they can be stored or moved off the box.
// The server holds only the recipients' public keys, and the exports are opened
// off the box with the matching private key.
package ageseal

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"
)

// maxRecipients is the most recipients age writes into the header of a file.
const maxRecipients = 1024

var (
	// ErrInvalidRecipient is returned for an entry that is not an age public key.
	ErrInvalidRecipient = errors.New("not an age public key")
	// ErrMixedRecipients is returned for post-quantum and classic keys in one
	// list, which age refuses to seal to together.
	ErrMixedRecipients = errors.New("post-quantum (age1pq1...) and classic (age1...) recipients cannot be mixed")
	// ErrTooManyRecipients is returned for a list longer than age seals to.
	ErrTooManyRecipients = fmt.Errorf("more than %d recipients", maxRecipients)
)

// ParseRecipients parses age public keys (age1... or age1pq1...) separated by
// whitespace and refuses a list age would not seal to. A blank string yields no
// recipients, while a non-blank one without a valid recipient is an error, so a
// caller that requires encryption never goes on with none.
func ParseRecipients(s string) ([]age.Recipient, error) {
	var recipients []age.Recipient
	postQuantum := 0
	for _, line := range strings.Split(s, "\n") {
		// A '#' comment is line-level (matching age's own recipients-file format),
		// so a whole line beginning with '#' is skipped before tokenizing.
		if trimmed := strings.TrimSpace(line); trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		for _, tok := range strings.Fields(line) {
			rs, err := age.ParseRecipients(strings.NewReader(tok)) //nolint:staticcheck // SA1019: installs have age1 X25519 recipients configured
			if err != nil {
				// The entry stays out of the error: a secret key pasted here by
				// mistake would otherwise reach logs and run history.
				return nil, fmt.Errorf("recipient %d: %w", len(recipients)+1, ErrInvalidRecipient)
			}
			for _, r := range rs {
				if _, ok := r.(*age.HybridRecipient); ok {
					postQuantum++
				}
			}
			recipients = append(recipients, rs...)
		}
	}
	switch {
	case strings.TrimSpace(s) != "" && len(recipients) == 0:
		return nil, errors.New("no valid age recipients found")
	case len(recipients) > maxRecipients:
		return nil, ErrTooManyRecipients
	case postQuantum > 0 && postQuantum < len(recipients):
		return nil, ErrMixedRecipients
	}
	return recipients, nil
}

// WrapWriter returns a WriteCloser that age-encrypts everything written to it to
// recipients, emitting ciphertext into dst. The caller MUST Close the returned
// writer to flush and finalize the age stream (Close does not close dst). It
// errors on an empty recipient set so encryption is never a no-op.
func WrapWriter(dst io.Writer, recipients []age.Recipient) (io.WriteCloser, error) {
	if len(recipients) == 0 {
		return nil, errors.New("ageseal: no recipients")
	}
	return age.Encrypt(dst, recipients...)
}

// EncryptFile streams the plaintext file at srcPath into a new age-encrypted file
// at dstPath (0600), written beside it and renamed into place, so a failure leaves
// the file that was there and a sync tool never sees half of one. The caller owns
// srcPath and removes it.
func EncryptFile(srcPath, dstPath string, recipients []age.Recipient) (err error) {
	if len(recipients) == 0 {
		return errors.New("ageseal: no recipients")
	}
	src, err := os.Open(srcPath) //nolint:gosec // G304: srcPath is a BombVault-owned export temp file
	if err != nil {
		return err
	}
	defer src.Close() //nolint:errcheck // read-only source

	tmp := dstPath + ".tmp"
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // G304: dstPath is under the operator-configured export dir
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = dst.Close()
			_ = os.Remove(tmp)
		}
	}()

	w, err := age.Encrypt(dst, recipients...)
	if err != nil {
		return err
	}
	if _, err = io.Copy(w, src); err != nil {
		return err
	}
	if err = w.Close(); err != nil { // flush the age stream
		return err
	}
	if err = dst.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dstPath)
}

// SealArmored encrypts plain to recipients and returns ASCII-armored ciphertext
// (the "-----BEGIN AGE ENCRYPTED FILE-----" form).
//
// Armored rather than binary because of where the sealed artifact goes. The
// recovery kit's whole job is to survive the machine: it gets pasted into a
// password manager, printed, or typed out from a photo. A binary blob is
// technically sealed and practically unusable for all three, while armored text
// survives copy-paste, email and a printer.
//
// It errors on an empty recipient set for the same reason WrapWriter does: a
// caller that asked for encryption must never receive plaintext back.
func SealArmored(plain []byte, recipients []age.Recipient) ([]byte, error) {
	if len(recipients) == 0 {
		return nil, errors.New("ageseal: no recipients")
	}
	var out bytes.Buffer
	aw := armor.NewWriter(&out)
	w, err := age.Encrypt(aw, recipients...)
	if err != nil {
		return nil, fmt.Errorf("ageseal: encrypt: %w", err)
	}
	if _, err := w.Write(plain); err != nil {
		return nil, fmt.Errorf("ageseal: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("ageseal: finalize: %w", err)
	}
	if err := aw.Close(); err != nil {
		return nil, fmt.Errorf("ageseal: finalize armor: %w", err)
	}
	return out.Bytes(), nil
}
