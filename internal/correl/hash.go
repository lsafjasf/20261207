// Package correl produces irreversible correlation hashes that tie log and
// audit records to a memory without ever embedding the raw value.
//
// A hash is HMAC-SHA256 over a key derived from a process-wide server secret
// AND a per-memory random key. Debug staff cannot reverse the hash:
//   - HMAC is one-way, so the sensitive value cannot be recovered, and
//   - once the memory is deleted its per-memory key is wiped, so even a
//     dictionary attack against the stored hash becomes infeasible and the
//     association between records is permanently broken.
package correl

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
)

// KeySize is the size in bytes of per-memory correlation keys.
const KeySize = 32

// NewMemoryKey generates a per-memory random key.
func NewMemoryKey() ([]byte, error) {
	key := make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return key, nil
}

// Wipe overwrites a key with zeros so it can never be used again after the
// owning memory is deleted.
func Wipe(key []byte) {
	for i := range key {
		key[i] = 0
	}
}

// deriveKey combines the server secret and the per-memory key.
func deriveKey(serverSecret, memoryKey []byte) []byte {
	d := sha256.New()
	d.Write(serverSecret)
	d.Write(memoryKey)
	return d.Sum(nil)
}

// Hash returns the hex-encoded irreversible HMAC of message.
func Hash(serverSecret, memoryKey []byte, message string) string {
	mac := hmac.New(sha256.New, deriveKey(serverSecret, memoryKey))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

// Equal compares two hashes in constant time.
func Equal(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
