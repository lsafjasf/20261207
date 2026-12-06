package correl

import (
	"strings"
	"testing"
)

func TestHashIsIrreversibleAndKeyBound(t *testing.T) {
	secret := []byte("server-secret")
	key, err := NewMemoryKey()
	if err != nil {
		t.Fatal(err)
	}
	const value = "alice.private@example.com"

	h := Hash(secret, key, "value:email:"+value)
	if strings.Contains(h, value) {
		t.Fatal("hash contains raw value")
	}
	if !Equal(h, Hash(secret, key, "value:email:"+value)) {
		t.Fatal("same inputs must produce equal hashes")
	}

	other, err := NewMemoryKey()
	if err != nil {
		t.Fatal(err)
	}
	if Equal(h, Hash(secret, other, "value:email:"+value)) {
		t.Fatal("different per-memory keys must produce different hashes")
	}

	// After deletion the key is wiped; any later derivation with a zero key
	// cannot match the retained hash, breaking log association.
	wiped := make([]byte, len(key))
	copy(wiped, key)
	Wipe(wiped)
	if Equal(h, Hash(secret, wiped, "value:email:"+value)) {
		t.Fatal("wiped key must not reproduce the retained hash")
	}
}

func TestWipeZeroesKey(t *testing.T) {
	key, _ := NewMemoryKey()
	Wipe(key)
	for _, b := range key {
		if b != 0 {
			t.Fatal("wipe must overwrite every byte")
		}
	}
}
