package models

import "testing"

func TestHashEmailForPromo_DeterministicAndNormalized(t *testing.T) {
	h1 := HashEmailForPromo("  HocSinh@Example.COM ")
	h2 := HashEmailForPromo("hocsinh@example.com")
	if h1 != h2 {
		t.Fatalf("expected normalized hashes to match, got %s vs %s", h1, h2)
	}
	if len(h1) != 64 {
		t.Fatalf("expected 64-char SHA-256 hex digest, got len=%d", len(h1))
	}
	if h1 == "hocsinh@example.com" {
		t.Fatal("hash must not equal plaintext email")
	}
}
