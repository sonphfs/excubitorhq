// SPDX-License-Identifier: Apache-2.0

package secret_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/platform/secret"
)

// The signature of a link comes back from outside. Only the one that this
// installation made for the same value in the same place is accepted.
func FuzzSigned(f *testing.F) {
	keys, err := secret.ParseKeys(secret.NewKey(), secret.NewKey())
	if err != nil {
		f.Fatal(err)
	}
	f.Add("o1", "ack", []byte("value"), []byte("signature"), uint8(0))
	f.Add("", "", []byte{}, []byte{}, uint8(255))
	f.Fuzz(func(t *testing.T, organization, name string, value, signature []byte, place uint8) {
		at := secret.Place{OrganizationID: organization, Name: name}
		right := keys.Sign(at, value)
		if !keys.Signed(at, value, right) {
			t.Error("the right signature is refused")
		}
		if !bytes.Equal(signature, right) && keys.Signed(at, value, signature) {
			t.Errorf("%x is accepted", signature)
		}
		changed := slices.Clone(right)
		changed[int(place)%len(changed)] ^= 1 << (place % 8)
		if keys.Signed(at, value, changed) || keys.Signed(at, append(slices.Clone(value), place), right) || keys.Signed(secret.Place{OrganizationID: organization, Name: name + "x"}, value, right) {
			t.Error("a signature is accepted for something else")
		}
	})
}
