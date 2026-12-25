// SPDX-License-Identifier: Apache-2.0

package token

import (
	"bytes"
	"strings"
	"testing"
)

func TestTokens(t *testing.T) {
	a, b := New(Integration), New(Integration)
	if a == b || bytes.Equal(Hash(a), Hash(b)) || !bytes.Equal(Hash(a), Hash(a)) || len(Hash(a)) != 32 {
		t.Error("two tokens must differ, and a hash must not change")
	}
	// Each character of base 32 holds 5 bits.
	secret := strings.TrimPrefix(a, Integration)
	if secret == a || len(secret)*5 < 256 {
		t.Errorf("the token has the prefix %q and %d bits", a[:8], len(secret)*5)
	}
	prefix := Prefix(a)
	if !strings.HasPrefix(a, prefix) || len(prefix) != len(Integration)+4 {
		t.Errorf("prefix %q", prefix)
	}
	if got, want := Mask("POST /v1/ingest/generic/"+a+"?x="+b+" failed"), "POST /v1/ingest/generic/"+prefix+"...?x="+Prefix(b)+"... failed"; got != want {
		t.Errorf("Mask: %s, want %s", got, want)
	}
}
