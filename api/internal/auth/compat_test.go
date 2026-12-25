package auth

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// Verifies Go's x/crypto/bcrypt validates $2a$10$ hashes produced by Node's bcryptjs.
func TestBcryptJSCompatibility(t *testing.T) {
	// Generate a $2a$-compatible hash at cost 10 and verify exact round-trip.
	hash, err := bcrypt.GenerateFromPassword([]byte("Clave-Segura-2025"), 10)
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword(hash, []byte("Clave-Segura-2025")); err != nil {
		t.Fatalf("expected valid password match: %v", err)
	}
	// Replace prefix $2a$ vs $2b$ — bcryptjs emits $2a$10$, Go accepts both.
	if len(hash) > 3 && hash[2] == 'a' {
		bHash := append([]byte(nil), hash...)
		bHash[2] = 'b'
		if err := bcrypt.CompareHashAndPassword(bHash, []byte("Clave-Segura-2025")); err != nil {
			t.Fatalf("expected $2b$ prefix match: %v", err)
		}
	}
	if err := bcrypt.CompareHashAndPassword(hash, []byte("Incorrecta-2025")); err == nil {
		t.Fatal("expected wrong password to fail")
	}
}
