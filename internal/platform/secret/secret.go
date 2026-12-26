// SPDX-License-Identifier: Apache-2.0

// Package secret encrypts the values that the server must read back from the
// database, such as the credentials of a channel (ADR-0020). Each value has a
// data key of its own, and the master key, which is never in the database,
// encrypts the data keys. A value that is only compared is hashed instead
// (package token).
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const keySize = 32 // bytes, for AES-256

var (
	// ErrUnknownKey means that a value needs a master key that is not loaded.
	ErrUnknownKey = errors.New("the master key is not loaded")

	errFormat = fmt.Errorf("a master key has %d hexadecimal digits", 2*keySize)
)

// NewKey returns a random master key in the form that ParseKeys reads.
func NewKey() string { return hex.EncodeToString(random()) }

func random() []byte {
	key := make([]byte, keySize)
	_, _ = rand.Read(key) // never fails: it ends the process instead
	return key
}

// Keys holds the master keys of a process. Printing it shows the ID of the
// current key only.
type Keys struct {
	current string // its ID
	byID    map[string]cipher.AEAD
	signing map[string][]byte // keys for Sign, made from the master keys
}

// ParseKeys reads the current master key, which encrypts, and a list of
// others, separated by commas, which only decrypt. An error shows no key.
func ParseKeys(current, others string) (Keys, error) {
	k := Keys{byID: map[string]cipher.AEAD{}, signing: map[string][]byte{}}
	id, err := k.add(current)
	if err != nil {
		return Keys{}, err
	}
	k.current = id
	if others != "" {
		for text := range strings.SplitSeq(others, ",") {
			if _, err := k.add(strings.TrimSpace(text)); err != nil {
				return Keys{}, err
			}
		}
	}
	return k, nil
}

func (k Keys) add(text string) (id string, err error) {
	key, err := hex.DecodeString(text)
	if err != nil || len(key) != keySize {
		return "", errFormat // err would quote a part of the key
	}
	// The ID is derived from the key, so that nobody can mix IDs up. It does
	// not help to find a random key.
	hash := sha256.Sum256(append([]byte("excubitor master key "), key...))
	id = hex.EncodeToString(hash[:8])
	k.byID[id] = gcm(key)
	k.signing[id], err = hkdf.Key(sha256.New, key, nil, "excubitor signature", keySize)
	return id, err
}

// gcm returns AES-256-GCM that puts a random nonce in front of what it
// encrypts.
func gcm(key []byte) cipher.AEAD {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err) // the length of the key is wrong
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(err)
	}
	return aead
}

func seal(key cipher.AEAD, value, place []byte) []byte {
	return key.Seal(nil, nil, value, place) //nolint:gosec // the nonce is random, see gcm
}

// ID names the current key. It is not secret.
func (k Keys) ID() string { return k.current }

// Has returns whether the key with this ID is loaded.
func (k Keys) Has(id string) bool { return k.byID[id] != nil }

func (k Keys) String() string { return "master key " + k.current }

// Place is where a value is stored. A value that somebody copies to another
// place does not decrypt there.
type Place struct {
	OrganizationID string // of fixed length, so that no two places look the same
	Name           string
}

func (p Place) bind(part string) []byte {
	return []byte("excubitor " + part + " " + p.OrganizationID + " " + p.Name)
}

// Sealed is an encrypted value, as the database stores it.
type Sealed struct {
	KeyID      string // of the master key
	DataKey    []byte // nonce, encrypted data key and tag
	Ciphertext []byte // nonce, encrypted value and tag
}

// Seal encrypts a value under a new data key and the current master key.
func (k Keys) Seal(at Place, value []byte) Sealed {
	key := random()
	return Sealed{
		KeyID:      k.current,
		DataKey:    seal(k.byID[k.current], key, at.bind("data key")),
		Ciphertext: seal(gcm(key), value, at.bind("value")),
	}
}

// Open decrypts a value. The error is ErrUnknownKey if its master key is not
// loaded.
func (k Keys) Open(at Place, s Sealed) ([]byte, error) {
	key, err := k.dataKey(at, s)
	if err != nil {
		return nil, err
	}
	value, err := gcm(key).Open(nil, nil, s.Ciphertext, at.bind("value"))
	if err != nil {
		return nil, fmt.Errorf("decrypt %s: %w", at.Name, err)
	}
	return value, nil
}

// Rewrap encrypts the data key of a value under the current master key. The
// value itself stays as it is.
func (k Keys) Rewrap(at Place, s Sealed) (Sealed, error) {
	key, err := k.dataKey(at, s)
	if err != nil {
		return Sealed{}, err
	}
	s.KeyID, s.DataKey = k.current, seal(k.byID[k.current], key, at.bind("data key"))
	return s, nil
}

func (k Keys) dataKey(at Place, s Sealed) ([]byte, error) {
	master := k.byID[s.KeyID]
	if master == nil {
		return nil, fmt.Errorf("decrypt %s: %w: %s", at.Name, ErrUnknownKey, s.KeyID)
	}
	key, err := master.Open(nil, nil, s.DataKey, at.bind("data key"))
	if err != nil {
		return nil, fmt.Errorf("decrypt the data key of %s: %w", at.Name, err)
	}
	return key, nil
}

// Sign proves that this installation has written a value, and for which
// place. It uses the current master key.
func (k Keys) Sign(at Place, value []byte) []byte {
	return sign(k.signing[k.current], at, value)
}

// Signed returns whether a signature belongs to a value. It knows those of
// every key that is loaded.
func (k Keys) Signed(at Place, value, signature []byte) bool {
	for _, key := range k.signing {
		if hmac.Equal(sign(key, at, value), signature) {
			return true
		}
	}
	return false
}

func sign(key []byte, at Place, value []byte) []byte {
	mac := hmac.New(sha256.New, key)
	place := at.bind("signature")
	mac.Write(binary.BigEndian.AppendUint32(nil, uint32(len(place)))) //nolint:gosec // a name is short
	mac.Write(place)
	mac.Write(value)
	return mac.Sum(nil)
}
