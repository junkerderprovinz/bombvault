package api

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"
)

// settingsPasswordHeader carries the password that locks a settings export
// and opens a locked import. A header rather than the query, so it stays out
// of every access log that records a URL.
const settingsPasswordHeader = "X-Settings-Password"

// The phone apps lock their files with the same cost. Opening accepts up to
// age's default of 18, so a hostile file cannot make the server grind on a
// huge scrypt run.
const (
	settingsWorkFactor    = 16
	settingsMaxWorkFactor = 18
	settingsSaltSize      = 16
)

// lockSettings seals an export with a password as an armored age file, which
// the age tool opens as well.
func lockSettings(body []byte, password string) ([]byte, error) {
	recipient, err := age.NewScryptRecipient(password)
	if err != nil {
		return nil, err
	}
	recipient.SetWorkFactor(settingsWorkFactor)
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
	identity.SetMaxWorkFactor(settingsMaxWorkFactor)
	if _, _, err := scryptHeader(body); err != nil {
		return nil, &importProblem{code: "import-unreadable", msg: err.Error()}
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

// scryptHeader reads the salt and work factor from the scrypt stanza of an
// armored age file, and refuses the ones a password lock never produces.
func scryptHeader(body []byte) (salt []byte, factor int, err error) {
	raw, err := io.ReadAll(armor.NewReader(bytes.NewReader(bytes.TrimSpace(body))))
	if err != nil {
		return nil, 0, fmt.Errorf("damaged settings file: %w", err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "---") {
			break
		}
		args := strings.Fields(line)
		if len(args) != 4 || args[0] != "->" || args[1] != "scrypt" {
			continue
		}
		if salt, err = base64.RawStdEncoding.DecodeString(args[2]); err != nil || len(salt) != settingsSaltSize {
			return nil, 0, errors.New("damaged settings file: the salt has the wrong size")
		}
		if factor, err = strconv.Atoi(args[3]); err != nil || factor < 1 || factor > settingsMaxWorkFactor {
			return nil, 0, errors.New("settings file refused: its password lock is too costly to open")
		}
		return salt, factor, nil
	}
	return nil, 0, errors.New("damaged settings file: no password lock found")
}
