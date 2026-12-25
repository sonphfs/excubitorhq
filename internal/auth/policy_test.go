// SPDX-License-Identifier: Apache-2.0

package auth

import "testing"

func TestAllowed(t *testing.T) {
	t.Parallel()
	callers := []struct{ role, id string }{{Admin, "a"}, {User, "u"}, {User, "v"}, {"", ""}, {"owner", "x"}, {Admin, ""}}
	for permission, want := range map[Permission][]bool{ // for something that belongs to u
		Public:      {true, true, true, true, true, true},
		SignedIn:    {true, true, true, false, false, false},
		SelfOrAdmin: {true, true, false, false, false, false},
		AdminOnly:   {true, false, false, false, false, false},
		"":          make([]bool, 6),
		"everybody": make([]bool, 6),
	} {
		for i, c := range callers {
			if got := Allowed(permission, c.role, c.id, "u"); got != want[i] {
				t.Errorf("%q for the role %q with the ID %q: %t, want %t", permission, c.role, c.id, got, want[i])
			}
		}
	}
	if Allowed(SelfOrAdmin, User, "u", "") {
		t.Error("something without an owner belongs to nobody")
	}
}
