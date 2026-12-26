// SPDX-License-Identifier: Apache-2.0

package auth

// The roles of a user. Four roles for each team follow with EXC-701.
const (
	Admin = "admin"
	User  = "user"
)

// Permission says who may use an operation of the API. The zero value lets
// nobody in, so an operation without a declaration is closed.
type Permission string

// The permissions of the API, as x-permission in api/openapi.yaml.
const (
	Public      Permission = "public"        // anybody, also without signing in
	SignedIn    Permission = "signed_in"     // every user of the organization
	SelfOrAdmin Permission = "self_or_admin" // the user that the request is about, and admins
	AdminOnly   Permission = "admin"
)

// Allowed is the one place that decides. OwnerID is the user that a request
// is about, or empty if it is about none.
func Allowed(p Permission, role, userID, ownerID string) bool {
	if p == Public {
		return true
	}
	if userID == "" || role != Admin && role != User {
		return false
	}
	switch p {
	case SignedIn:
		return true
	case SelfOrAdmin:
		return role == Admin || userID == ownerID
	case AdminOnly:
		return role == Admin
	default:
		return false
	}
}

// InScope says whether the scope of a token allows an operation that Allowed
// lets its owner use. A session has no scope and may do everything.
func InScope(scope string, writes bool) bool {
	switch scope {
	case "", "write":
		return true
	case "read":
		return !writes
	default:
		return false
	}
}

// MayRespond says whether a user may acknowledge, snooze or resolve an alert
// group. Involved is true for the team that the group belongs to, and for
// people whom it has paged.
func MayRespond(role string, involved bool) bool {
	return role == Admin || role == User && involved
}
