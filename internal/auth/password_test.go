// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// AC-N8-03.
func TestAPasswordAndItsHash(t *testing.T) {
	t.Parallel()
	const password = "correct horse ☕ battery"
	stored, err := HashPassword(t.Context(), password)
	if err != nil || !strings.HasPrefix(stored, "$argon2id$v=19$m=19456,t=2,p=1$") || strings.Contains(stored, password) {
		t.Fatalf("hash %q, %v", stored, err)
	}
	if again, _ := HashPassword(t.Context(), password); again == stored {
		t.Error("two hashes of a password must differ")
	}
	for guess, want := range map[string]bool{
		password: true, "": false, password + " ": false, strings.ToUpper(password): false, strings.Repeat("a", 1<<20): false,
	} {
		if got, err := CheckPassword(t.Context(), guess, stored); err != nil || got != want {
			t.Errorf("a guess of %d bytes: %t, %v; want %t", len(guess), got, err, want)
		}
	}
}

// A hash that was made with 64 MiB and 4 threads.
func TestAHashKeepsItsCost(t *testing.T) {
	t.Parallel()
	const stored = "$argon2id$v=19$m=65536,t=2,p=4$c29tZXNhbHQ$GpZ3sK/oH9p7VIiV56G/64Zo/8GaUw434IimaPqxwCo"
	if got, err := CheckPassword(t.Context(), "password", stored); err != nil || !got {
		t.Errorf("%t, %v", got, err)
	}
}

func TestAnAccountWithoutAPassword(t *testing.T) {
	t.Parallel()
	for _, guess := range []string{"", "admin", "password", "excubitor"} {
		if got, err := CheckPassword(t.Context(), guess, ""); err != nil || got {
			t.Errorf("%q: %t, %v", guess, got, err)
		}
	}
	for _, broken := range []string{"x", "$argon2i$v=19$m=1,t=1,p=1$AAAA$AAAA", "$argon2id$v=19$m=8,t=0,p=1$AAAA$AAAA", "$argon2id$v=19$m=8,t=1,p=1$AAAA$AAAA"} {
		if got, err := CheckPassword(t.Context(), "x", broken); err == nil || got {
			t.Errorf("%q: %t, %v; want an error", broken, got, err)
		}
	}
}

func TestAWaitForASlotEnds(t *testing.T) {
	for range cap(slots) {
		slots <- struct{}{}
	}
	defer func() {
		for range cap(slots) {
			<-slots
		}
	}()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := HashPassword(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

func TestNewPasswords(t *testing.T) {
	t.Parallel()
	for password, ok := range map[string]bool{
		"": false, "eleven char": false, "twelve chars": true, strings.Repeat("é", 12): true,
		strings.Repeat("a", 256): true, strings.Repeat("a", 257): false, NewPassword(): true,
	} {
		if err := CheckNewPassword(password); (err == nil) != ok {
			t.Errorf("%q: %v", password, err)
		}
	}
	if a, b := NewPassword(), NewPassword(); a == b {
		t.Error("two passwords must differ")
	}
}

func TestEmailAddresses(t *testing.T) {
	t.Parallel()
	if got, err := NormalizeEmail("Ann.Lee@Example.com"); err != nil || got != "ann.lee@example.com" {
		t.Errorf("%q, %v", got, err)
	}
	for _, bad := range []string{"", "ann", "Ann <ann@example.com>", " ann@example.com", strings.Repeat("a", 250) + "@example.com"} {
		if got, err := NormalizeEmail(bad); err == nil {
			t.Errorf("%q became %q", bad, got)
		}
	}
}
