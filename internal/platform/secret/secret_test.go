// SPDX-License-Identifier: Apache-2.0

package secret_test

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/platform/secret"
)

var place = secret.Place{OrganizationID: "00000000-0000-4000-8000-000000000001", Name: "bot"}

func parse(t *testing.T, current, others string) secret.Keys {
	t.Helper()
	keys, err := secret.ParseKeys(current, others)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestAValueIsReadBackWithItsKeyOnly(t *testing.T) {
	first, second := secret.NewKey(), secret.NewKey()
	keys := parse(t, first, "")
	sealed := keys.Seal(place, []byte("bot token"))

	if value, err := keys.Open(place, sealed); err != nil || string(value) != "bot token" {
		t.Errorf("Open = %q, %v", value, err)
	}
	if sealed.KeyID != keys.ID() || bytes.Contains(sealed.Ciphertext, []byte("bot token")) {
		t.Errorf("sealed = %+v", sealed)
	}
	if _, err := parse(t, second, "").Open(place, sealed); !errors.Is(err, secret.ErrUnknownKey) {
		t.Errorf("with another key: %v", err)
	}
	if value, err := parse(t, second, first).Open(place, sealed); err != nil || string(value) != "bot token" {
		t.Errorf("with its key among the others: %q, %v", value, err)
	}
	// The same value never looks the same twice.
	again := keys.Seal(place, []byte("bot token"))
	if bytes.Equal(again.Ciphertext, sealed.Ciphertext) || bytes.Equal(again.DataKey, sealed.DataKey) {
		t.Error("two encryptions are equal")
	}
}

func TestAChangedOrMovedValueIsRefused(t *testing.T) {
	keys := parse(t, secret.NewKey(), "")
	flip := func(b []byte, at int) []byte {
		b = bytes.Clone(b)
		b[at] ^= 1
		return b
	}
	good, other := keys.Seal(place, []byte("value")), keys.Seal(place, []byte("other"))
	for name, s := range map[string]secret.Sealed{
		"nonce":                {KeyID: good.KeyID, DataKey: good.DataKey, Ciphertext: flip(good.Ciphertext, 0)},
		"value":                {KeyID: good.KeyID, DataKey: good.DataKey, Ciphertext: flip(good.Ciphertext, 12)},
		"data key":             {KeyID: good.KeyID, DataKey: flip(good.DataKey, 12), Ciphertext: good.Ciphertext},
		"data key of another":  {KeyID: good.KeyID, DataKey: other.DataKey, Ciphertext: good.Ciphertext},
		"value as data key":    {KeyID: good.KeyID, DataKey: good.Ciphertext, Ciphertext: good.Ciphertext},
		"nothing":              {KeyID: good.KeyID},
		"cut off after a byte": {KeyID: good.KeyID, DataKey: good.DataKey, Ciphertext: good.Ciphertext[:1]},
	} {
		if value, err := keys.Open(place, s); err == nil {
			t.Errorf("%s: %q was accepted", name, value)
		}
	}
	for _, at := range []secret.Place{{OrganizationID: place.OrganizationID, Name: "smtp"}, {OrganizationID: "00000000-0000-4000-8000-000000000002", Name: place.Name}} {
		if _, err := keys.Open(at, good); err == nil {
			t.Errorf("it was accepted at %v", at)
		}
		if _, err := keys.Rewrap(at, good); err == nil {
			t.Errorf("it was rewrapped at %v", at)
		}
	}
}

func TestRewrapLeavesTheOldKeyBehind(t *testing.T) {
	first, second := secret.NewKey(), secret.NewKey()
	sealed := parse(t, first, "").Seal(place, []byte("value"))
	moved, err := parse(t, second, first).Rewrap(place, sealed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(moved.Ciphertext, sealed.Ciphertext) {
		t.Error("the value was encrypted again")
	}
	if value, err := parse(t, second, "").Open(place, moved); err != nil || string(value) != "value" {
		t.Errorf("with the new key alone: %q, %v", value, err)
	}
	if _, err := parse(t, first, "").Open(place, moved); !errors.Is(err, secret.ErrUnknownKey) {
		t.Errorf("with the old key: %v", err)
	}
	if _, err := parse(t, second, "").Rewrap(place, sealed); !errors.Is(err, secret.ErrUnknownKey) {
		t.Errorf("without the old key: %v", err)
	}
}

func TestParseKeysAcceptsOneFormat(t *testing.T) {
	good := secret.NewKey()
	for name, c := range map[string]struct {
		current, others string
		ok              bool
	}{
		"one key":        {good, "", true},
		"upper case":     {strings.ToUpper(good), "", true},
		"three keys":     {good, secret.NewKey() + ", " + secret.NewKey(), true},
		"none":           {"", "", false},
		"too short":      {good[:62], "", false},
		"too long":       {good + "00", "", false},
		"not hex":        {"zz" + good[2:], "", false},
		"a wrong other":  {good, "zz" + good[2:], false},
		"a stray comma":  {good, good + ",", false},
		"others alone":   {"", good, false},
		"a trailing end": {good + "\n", "", false},
	} {
		keys, err := secret.ParseKeys(c.current, c.others)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil && c.current != "" && strings.Contains(err.Error(), good[2:20]) {
			t.Errorf("%s: the error shows the key: %v", name, err)
		}
		if shown := fmt.Sprintf("%v %+v", keys, struct{ K secret.Keys }{keys}); c.ok && (strings.Contains(shown, good[:8]) || strings.Contains(shown, "map")) {
			t.Errorf("%s: printed as %s", name, shown)
		}
	}
}

func TestSignatures(t *testing.T) {
	first, second := secret.NewKey(), secret.NewKey()
	keys := func(current, others string) secret.Keys { return parse(t, current, others) }
	at, value := secret.Place{OrganizationID: "o1", Name: "ack"}, []byte("value")
	old := keys(first, "")
	signature := old.Sign(at, value)
	if !old.Signed(at, value, signature) || !keys(second, first).Signed(at, value, signature) {
		t.Error("a good signature is refused")
	}
	changed := slices.Clone(signature)
	changed[0] ^= 1
	for name, ok := range map[string]bool{
		"another value":        old.Signed(at, []byte("valuf"), signature),
		"another organization": old.Signed(secret.Place{OrganizationID: "o2", Name: "ack"}, value, signature),
		"another place":        old.Signed(secret.Place{OrganizationID: "o1", Name: "acl"}, value, signature),
		"a shifted border":     old.Signed(secret.Place{OrganizationID: "o1", Name: "ackv"}, []byte("alue"), signature),
		"a changed signature":  old.Signed(at, value, changed),
		"half a signature":     old.Signed(at, value, signature[:16]),
		"no signature":         old.Signed(at, value, nil),
		"a key that is gone":   keys(second, "").Signed(at, value, signature),
	} {
		if ok {
			t.Errorf("%s is accepted", name)
		}
	}
}
