// SPDX-License-Identifier: Apache-2.0

// Package auth holds what sign-in needs to know about people: their
// passwords and their email addresses (ADR-0030).
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"golang.org/x/crypto/argon2"
)

// The cost of a hash: 19 MiB of memory and two passes, the minimum that OWASP
// recommends for argon2id. A hash holds its own cost, so these can change.
const (
	memory  = 19 * 1024 // KiB
	passes  = 2
	threads = 1
	saltLen = 16
	hashLen = 32
)

const (
	minPassword = 12
	maxPassword = 256
	maxEmail    = 254
)

// slots limits the memory that sign-ins can take, and with it how fast
// anybody can guess.
var slots = make(chan struct{}, 2)

// CheckNewPassword returns why a password cannot be used, or nil.
func CheckNewPassword(password string) error {
	if n := len([]rune(password)); n < minPassword || len(password) > maxPassword {
		return fmt.Errorf("must have at least %d characters and at most %d bytes", minPassword, maxPassword)
	}
	return nil
}

// NewPassword returns a random password with 130 bits.
func NewPassword() string { return rand.Text() }

// HashPassword returns what the database stores: the argon2id hash in the
// usual text form, with its salt and its cost.
func HashPassword(ctx context.Context, password string) (string, error) {
	salt := make([]byte, saltLen)
	_, _ = rand.Read(salt) // never fails
	hash, err := derive(ctx, password, salt, passes, memory, threads, hashLen)
	if err != nil {
		return "", err
	}
	encode := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, passes, threads, encode(salt), encode(hash)), nil
}

// nobody is a hash that no password has. It costs as much to check as a real
// one.
var nobody = fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, passes, threads,
	base64.RawStdEncoding.EncodeToString(make([]byte, saltLen)), base64.RawStdEncoding.EncodeToString(make([]byte, hashLen)))

// CheckPassword returns whether a password belongs to a stored hash. Pass an
// empty hash for an account that does not exist or has no password: the
// answer is no, and takes as long as for a wrong password.
func CheckPassword(ctx context.Context, password, stored string) (bool, error) {
	if len(password) > maxPassword {
		return false, nil
	}
	if stored == "" {
		stored = nobody
	}
	parts := strings.Split(stored, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprint("v=", argon2.Version) {
		return false, errors.New("a stored password hash has an unknown form")
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || t == 0 || p == 0 {
		return false, errors.New("a stored password hash has an unknown cost")
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[4])
	want, wantErr := base64.RawStdEncoding.DecodeString(parts[5])
	if saltErr != nil || wantErr != nil || len(want) != hashLen {
		return false, errors.New("a stored password hash cannot be read")
	}
	got, err := derive(ctx, password, salt, t, m, p, hashLen)
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1, err
}

func derive(ctx context.Context, password string, salt []byte, t, m uint32, p uint8, length uint32) ([]byte, error) {
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
		return argon2.IDKey([]byte(password), salt, t, m, p, length), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// NormalizeEmail checks an address and returns it in lower case, as the
// database stores it.
func NormalizeEmail(address string) (string, error) {
	parsed, err := mail.ParseAddress(address)
	// ParseAddress also takes a name with an address, and spaces around it.
	if err != nil || parsed.Address != address || len(address) > maxEmail {
		return "", fmt.Errorf("must be an email address such as ann@example.com, with at most %d characters", maxEmail)
	}
	return strings.ToLower(address), nil
}
