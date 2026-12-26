// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
)

func createUser(t *testing.T, c *apiclient.ClientWithResponses, email string) apiclient.User {
	t.Helper()
	got := must(c.CreateUserWithResponse(t.Context(), nil, apiclient.UserCreate{
		Email: email, Name: "Ann", Role: apiclient.UserCreateRoleUser, TimeZone: "Asia/Ho_Chi_Minh",
	}))
	if got.JSON201 == nil {
		t.Fatalf("create %s: %d %s", email, got.StatusCode(), got.Body)
	}
	return *got.JSON201
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: %+v, want %+v", what, got, want)
	}
}

// pointers returns the wrong fields that an answer names.
func pointers(p *apiclient.UnprocessableContent) string {
	if p == nil || p.Errors == nil {
		return "nothing"
	}
	var all []string
	for _, e := range *p.Errors {
		all = append(all, e.Pointer)
	}
	slices.Sort(all)
	return strings.Join(all, " ")
}

func TestUserFromCreationToDeletion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	ctx := t.Context()

	user := createUser(t, ann, "Ann.Lee@Example.com")
	same(t, "created", user, apiclient.User{
		Id: user.Id, Email: "ann.lee@example.com", Name: "Ann", Role: "user", TimeZone: "Asia/Ho_Chi_Minh", CreatedAt: at, UpdatedAt: at,
	})
	same(t, "get", must(ann.GetUserWithResponse(ctx, user.Id)).JSON200, &user)

	f.clock.Advance(time.Hour)
	same(t, "an empty update", must(ann.UpdateUserWithResponse(ctx, user.Id, nil, apiclient.UserUpdate{})).JSON200, &user)
	user.Name, user.UpdatedAt = "Ann Lee", at.Add(time.Hour)
	same(t, "a new name", must(ann.UpdateUserWithResponse(ctx, user.Id, nil, apiclient.UserUpdate{Name: &user.Name})).JSON200, &user)
	user.Email, user.Role, user.TimeZone = "lee@example.com", "admin", "UTC"
	same(t, "the other fields", must(ann.UpdateUserWithResponse(ctx, user.Id, nil, apiclient.UserUpdate{
		Email: ptr("LEE@example.com"), Role: ptr(apiclient.UserUpdateRoleAdmin), TimeZone: ptr("UTC"),
	})).JSON200, &user)

	other := createUser(t, ann, "bob@example.com")
	taken := must(ann.UpdateUserWithResponse(ctx, other.Id, nil, apiclient.UserUpdate{Email: ptr("Lee@Example.com")}))
	wantCode(t, "taken address", taken.ApplicationproblemJSON409, "email_taken")

	same(t, "delete", must(ann.DeleteUserWithResponse(ctx, user.Id)).StatusCode(), 204)
	wantCode(t, "second delete", must(ann.DeleteUserWithResponse(ctx, user.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "get after delete", must(ann.GetUserWithResponse(ctx, user.Id)).ApplicationproblemJSON404, "not_found")
}

func TestUserPages(t *testing.T) {
	t.Parallel()
	ann := newFixture(t).client(t, "ann")
	want := []string{"a@example.com", "b@example.com", "c@example.com"}
	for _, i := range []int{1, 2, 0} {
		createUser(t, ann, want[i])
	}
	var got []string
	for cursor := (*string)(nil); ; {
		page := must(ann.ListUsersWithResponse(t.Context(), &apiclient.ListUsersParams{Limit: ptr(int32(2)), Cursor: cursor})).JSON200
		for _, user := range page.Items {
			got = append(got, user.Email)
		}
		if cursor = page.NextCursor; cursor == nil {
			break
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
}

func TestContactMethods(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann, eve := f.client(t, "ann"), f.client(t, "eve")
	ctx := t.Context()
	user, other := createUser(t, ann, "ann@example.com"), createUser(t, ann, "bob@example.com")
	add := func(c *apiclient.ClientWithResponses, id uuid.UUID, address string) *apiclient.CreateContactMethodResponse {
		return must(c.CreateContactMethodWithResponse(ctx, id, nil, apiclient.ContactMethodCreate{Type: "email", Address: address}))
	}

	created := add(ann, user.Id, "Pager@Example.com")
	if created.JSON201 == nil {
		t.Fatalf("add: %d %s", created.StatusCode(), created.Body)
	}
	method := *created.JSON201
	same(t, "created", method, apiclient.ContactMethod{Id: method.Id, Type: "email", Address: ptr("pager@example.com"), VerifiedAt: ptr(at), CreatedAt: at})
	same(t, "location", created.HTTPResponse.Header.Get("Location"), "/v1/users/"+user.Id.String()+"/contact_methods/"+method.Id.String())
	wantCode(t, "the same address", add(ann, user.Id, "pager@example.com").ApplicationproblemJSON409, "contact_method_exists")
	wantCode(t, "a user of another organization", add(eve, user.Id, "eve@example.com").ApplicationproblemJSON404, "not_found")
	add(ann, user.Id, "second@example.com")
	add(ann, other.Id, "pager@example.com") // two people may share an address

	var got []string
	params := apiclient.ListContactMethodsParams{Limit: ptr(int32(1))}
	for {
		page := must(ann.ListContactMethodsWithResponse(ctx, user.Id, &params)).JSON200
		got = append(got, *page.Items[0].Address)
		if params.Cursor = page.NextCursor; params.Cursor == nil {
			break
		}
	}
	slices.Sort(got)
	same(t, "listed", got, []string{"pager@example.com", "second@example.com"})
	wantCode(t, "list for another organization", must(eve.ListContactMethodsWithResponse(ctx, user.Id, nil)).ApplicationproblemJSON404, "not_found")

	wantCode(t, "delete with another user", must(ann.DeleteContactMethodWithResponse(ctx, other.Id, method.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "delete from another organization", must(eve.DeleteContactMethodWithResponse(ctx, user.Id, method.Id)).ApplicationproblemJSON404, "not_found")
	same(t, "delete", must(ann.DeleteContactMethodWithResponse(ctx, user.Id, method.Id)).StatusCode(), 204)
	same(t, "a user with a contact method is deleted", must(ann.DeleteUserWithResponse(ctx, user.Id)).StatusCode(), 204)
}

func TestInvalidUsers(t *testing.T) {
	t.Parallel()
	ann := newFixture(t).client(t, "ann")
	ctx := t.Context()
	user := createUser(t, ann, "ann@example.com")
	created := must(ann.CreateUserWithResponse(ctx, nil, apiclient.UserCreate{Name: " ", Role: "owner", TimeZone: "+07:00"}))
	same(t, "every field is wrong", pointers(created.ApplicationproblemJSON422), "/email /name /role /time_zone")
	updated := must(ann.UpdateUserWithResponse(ctx, user.Id, nil, apiclient.UserUpdate{
		Email: ptr(""), Name: ptr(strings.Repeat("é", 81)), Role: ptr(apiclient.UserUpdateRole("")), TimeZone: ptr("Local"),
	}))
	same(t, "every new value is wrong", pointers(updated.ApplicationproblemJSON422), "/email /name /role /time_zone")
	for _, address := range []string{"ann", "Ann <ann@example.com>", " ann@example.com", "ann@example.com\x00", strings.Repeat("a", 250) + "@b.cd"} {
		got := must(ann.UpdateUserWithResponse(ctx, user.Id, nil, apiclient.UserUpdate{Email: &address}))
		same(t, "address "+address, pointers(got.ApplicationproblemJSON422), "/email")
	}
	method := must(ann.CreateContactMethodWithResponse(ctx, user.Id, nil, apiclient.ContactMethodCreate{Type: "telegram", Address: "1"}))
	same(t, "a contact method of another type", pointers(method.ApplicationproblemJSON422), "/address /type")
	same(t, "after all", must(ann.GetUserWithResponse(ctx, user.Id)).JSON200, &user)
}
