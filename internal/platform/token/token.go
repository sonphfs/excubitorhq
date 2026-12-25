// SPDX-License-Identifier: Apache-2.0

// Package token makes the tokens that callers present, and hides them in
// logs (ADR-0020). The database keeps only their hashes.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"regexp"
)

// The prefixes tell what a token is for.
const (
	Integration = "exc_int_" // can only send alerts
	API         = "exc_api_" // stands for a user in the API
)

// New returns a token of the given type, with 256 random bits or more.
func New(prefix string) string { return prefix + rand.Text() + rand.Text() }

// Hash returns what the database stores and looks up. A salt would add
// nothing to a value this random.
func Hash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

// Text returns a hash of a secret as text. It is for a value that a caller may
// see and that must not tell the secret.
func Text(secret string) string { return base64.RawURLEncoding.EncodeToString(Hash(secret)) }

// Prefix returns the start of a token that New made. It is not secret.
func Prefix(token string) string {
	return tokens.FindStringSubmatch(token)[1]
}

var tokens = regexp.MustCompile(`(exc_[a-z]+_[A-Z2-7]{4})[A-Z2-7]{8,}`)

// Mask hides every token in a text and leaves its Prefix.
func Mask(text string) string { return tokens.ReplaceAllString(text, "$1...") }
