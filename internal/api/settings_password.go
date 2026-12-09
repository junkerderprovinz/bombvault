package api

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"filippo.io/age"
	"filippo.io/age/armor"
)

// settingsPasswordHeader carries the password that locks a settings export
// and opens a locked import. A header rather than the query, so it stays out
// of every access log that records a URL.
const settingsPasswordHeader = "X-Settings-Password"

// lockSettings seals an export with a password as an armored age file, which
// the age tool opens as well.
func lockSettings(body []byte, password string) ([]byte, error) {
	recipient, err := age.NewScryptRecipient(password)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	aw := armor.NewWriter(&out)
	w, err := age.Encrypt(aw, recipient)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(body); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	if err := aw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func settingsLocked(body []byte) bool {
	return bytes.HasPrefix(bytes.TrimSpace(body), []byte(armor.Header))
}

// unlockSettings opens a locked import. A missing or wrong password is the
// import-password problem, which the page answers by asking for it.
func unlockSettings(body []byte, password string) ([]byte, error) {
	wrong := &importProblem{code: "import-password", msg: "this settings file has a password, and the one given does not open it"}
	if password == "" {
		return nil, wrong
	}
	identity, err := age.NewScryptIdentity(password)
	if err != nil {
		return nil, wrong
	}
	r, err := age.Decrypt(armor.NewReader(bytes.NewReader(bytes.TrimSpace(body))), identity)
	if err != nil {
		if _, ok := errors.AsType[*age.NoIdentityMatchError](err); ok {
			return nil, wrong
		}
		return nil, &importProblem{code: "import-unreadable", msg: fmt.Sprintf("damaged settings file: %v", err)}
	}
	plain, err := io.ReadAll(r)
	if err != nil {
		return nil, &importProblem{code: "import-unreadable", msg: fmt.Sprintf("damaged settings file: %v", err)}
	}
	return plain, nil
}
