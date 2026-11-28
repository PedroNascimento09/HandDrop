// Package pinauth stores and verifies the six-digit Access PIN without
// writing the PIN itself to disk. The PIN is short and human-typed, so a slow
// memory-hard KDF is used instead of a plain hash.
package pinauth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"

	"golang.org/x/crypto/scrypt"
)

const (
	saltLen = 16
	keyLen  = 32
	n       = 1 << 15
	r       = 8
	p       = 1
)

// Valid reports whether value is exactly six decimal digits.
func Valid(value string) bool {
	if len(value) != 6 {
		return false
	}
	for index := 0; index < len(value); index++ {
		if value[index] < '0' || value[index] > '9' {
			return false
		}
	}
	return true
}

// Hash returns a random salt and a scrypt hash, both base64 encoded.
func Hash(pin string) (salt, hash string, err error) {
	if !Valid(pin) {
		return "", "", errors.New("PIN must be exactly six digits")
	}
	rawSalt := make([]byte, saltLen)
	if _, err := rand.Read(rawSalt); err != nil {
		return "", "", err
	}
	key, err := scrypt.Key([]byte(pin), rawSalt, n, r, p, keyLen)
	if err != nil {
		return "", "", err
	}
	return base64.RawStdEncoding.EncodeToString(rawSalt),
		base64.RawStdEncoding.EncodeToString(key), nil
}

// Verify compares a PIN with a stored salt and hash in constant time.
func Verify(pin, salt, hash string) bool {
	if !Valid(pin) || salt == "" || hash == "" {
		return false
	}
	rawSalt, err := base64.RawStdEncoding.DecodeString(salt)
	if err != nil || len(rawSalt) != saltLen {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(hash)
	if err != nil || len(want) != keyLen {
		return false
	}
	got, err := scrypt.Key([]byte(pin), rawSalt, n, r, p, keyLen)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

// WellFormed reports whether a salt/hash pair has the expected shape.
func WellFormed(salt, hash string) bool {
	if salt == "" || hash == "" {
		return false
	}
	rawSalt, err := base64.RawStdEncoding.DecodeString(salt)
	if err != nil || len(rawSalt) != saltLen {
		return false
	}
	rawHash, err := base64.RawStdEncoding.DecodeString(hash)
	return err == nil && len(rawHash) == keyLen
}
