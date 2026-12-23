package lockbox

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"

	"golang.org/x/crypto/nacl/secretbox"
)

// rcloneMark is the line rclone writes above a config it encrypted.
const rcloneMark = "RCLONE_ENCRYPT_V0:"

// rclonePassword is the password of the rclone config, derived from appKey.
func rclonePassword(appKey string) string {
	mac := hmac.New(sha256.New, []byte(appKey))
	mac.Write([]byte("bombvault:rclone-config"))
	return hex.EncodeToString(mac.Sum(nil))
}

// RcloneEnv is the variable rclone opens the sealed config with. rclone ignores
// it for a config in the clear.
func RcloneEnv(appKey string) string { return "RCLONE_CONFIG_PASS=" + rclonePassword(appKey) }

// rcloneKey is the key rclone makes of a password.
func rcloneKey(password string) *[32]byte {
	key := sha256.Sum256([]byte("[" + password + "][rclone-config]"))
	return &key
}

// SealRclone returns conf encrypted the way rclone encrypts its own config.
func SealRclone(appKey string, conf []byte) []byte {
	var nonce [24]byte
	_, _ = rand.Read(nonce[:])
	box := secretbox.Seal(nonce[:], conf, &nonce, rcloneKey(rclonePassword(appKey)))
	return fmt.Appendf(nil, "# Encrypted rclone configuration File\n\n%s\n%s", rcloneMark, base64.StdEncoding.EncodeToString(box))
}

// OpenRclone returns the rclone config raw holds, encrypted or not.
func OpenRclone(appKey string, raw []byte) ([]byte, error) {
	_, box, sealed := bytes.Cut(raw, []byte(rcloneMark))
	if !sealed {
		return raw, nil
	}
	data, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(box)))
	if err != nil || len(data) < 24 {
		return nil, errors.New("the rclone config is damaged")
	}
	plain, ok := secretbox.Open(nil, data[24:], (*[24]byte)(data), rcloneKey(rclonePassword(appKey)))
	if !ok {
		return nil, errors.New("the key does not open the rclone config")
	}
	return plain, nil
}
