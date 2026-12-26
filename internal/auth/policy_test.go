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

func TestMayRespond(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		role     string
		involved bool
		want     bool
	}{{Admin, false, true}, {Admin, true, true}, {User, true, true}, {User, false, false}, {"", true, false}, {"owner", true, false}} {
		if got := MayRespond(tt.role, tt.involved); got != tt.want {
			t.Errorf("%q, involved %t: %t", tt.role, tt.involved, got)
		}
	}
}

func TestInScope(t *testing.T) {
	t.Parallel()
	for scope, want := range map[string][2]bool{"": {true, true}, "write": {true, true}, "read": {true, false}, "all": {false, false}} {
		if got := [2]bool{InScope(scope, false), InScope(scope, true)}; got != want {
			t.Errorf("%q may read and write: %v, want %v", scope, got, want)
		}
	}
}
