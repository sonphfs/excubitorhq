// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const maxUserName = 80

// email checks an address and returns it in lower case.
func (f *fields) email(pointer, address string) string {
	normal, err := auth.NormalizeEmail(address)
	if err != nil {
		f.add(pointer, err.Error())
	}
	return normal
}

func (f *fields) role(pointer string, role gen.UserRole) {
	if !role.Valid() {
		f.add(pointer, "must be admin or user")
	}
}

func (f *fields) zone(pointer, name string) {
	if _, err := schedule.Zone(name); err != nil {
		f.add(pointer, "must be the name of a time zone such as Europe/Berlin, or UTC")
	}
}

func toUser(u store.User) gen.User {
	return gen.User{
		Id: uuid.MustParse(u.ID), Email: u.Email, Name: u.Name, Role: gen.UserRole(u.Role), TimeZone: u.TimeZone,
		CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}

func toContactMethod(m store.ContactMethod) gen.ContactMethod {
	return gen.ContactMethod{
		Id: uuid.MustParse(m.ID), Type: gen.ContactMethodType(m.Type), Address: m.Address,
		VerifiedAt: m.VerifiedAt, CreatedAt: m.CreatedAt,
	}
}

func userError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newProblem(ctx, http.StatusNotFound, "not_found", "This user does not exist.")
	case errors.Is(err, store.ErrTaken):
		return newProblem(ctx, http.StatusConflict, "email_taken", "Another user has this email address.")
	case errors.Is(err, store.ErrInUse):
		return newProblem(ctx, http.StatusConflict, "in_use", "The user is part of a schedule or of an escalation policy.")
	}
	return err
}

func contactMethodError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrNoReference):
		return newProblem(ctx, http.StatusNotFound, "not_found", "This user or contact method does not exist.")
	case errors.Is(err, store.ErrTaken):
		return newProblem(ctx, http.StatusConflict, "contact_method_exists", "The user has this contact method already.")
	}
	return err
}

func (a *api) ListUsers(ctx context.Context, r gen.ListUsersRequestObject) (gen.ListUsersResponseObject, error) {
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toUser, func(after string, limit int32) ([]store.User, error) {
		return a.Store.Users(ctx, callerOf(ctx).OrganizationID, after, limit)
	}, func(u store.User) string { return u.Email })
	if err != nil {
		return nil, err
	}
	return gen.ListUsers200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) CreateUser(ctx context.Context, r gen.CreateUserRequestObject) (gen.CreateUserResponseObject, error) {
	var f fields
	f.text("/name", r.Body.Name, maxUserName)
	f.role("/role", gen.UserRole(r.Body.Role))
	f.zone("/time_zone", r.Body.TimeZone)
	u := store.User{Name: r.Body.Name, Role: string(r.Body.Role), TimeZone: r.Body.TimeZone, Email: f.email("/email", r.Body.Email)}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	user, err := once(ctx, a, r.Params.IdempotencyKey, "createUser", "", r.Body, func(s *store.Store) (gen.User, error) {
		return result(ctx, toUser, userError)(s.CreateUser(ctx, callerOf(ctx).OrganizationID, u, a.Clock.Now()))
	})
	if err != nil {
		return nil, err
	}
	location := baseURL + "/users/" + user.Id.String()
	return gen.CreateUser201JSONResponse{Body: user, Headers: gen.CreateUser201ResponseHeaders{Location: &location}}, nil
}

func (a *api) GetUser(ctx context.Context, r gen.GetUserRequestObject) (gen.GetUserResponseObject, error) {
	user, err := result(ctx, toUser, userError)(a.Store.User(ctx, callerOf(ctx).OrganizationID, r.UserId.String()))
	if err != nil {
		return nil, err
	}
	return gen.GetUser200JSONResponse(user), nil
}

func (a *api) UpdateUser(ctx context.Context, r gen.UpdateUserRequestObject) (gen.UpdateUserResponseObject, error) {
	var f fields
	if r.Body.Name != nil {
		f.text("/name", *r.Body.Name, maxUserName)
	}
	if r.Body.TimeZone != nil {
		f.zone("/time_zone", *r.Body.TimeZone)
	}
	if r.Body.Role != nil {
		f.role("/role", gen.UserRole(*r.Body.Role))
	}
	if r.Body.Email != nil {
		*r.Body.Email = f.email("/email", *r.Body.Email)
	}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	// The address is what a user signs in with, and the role is what they may do.
	if (r.Body.Role != nil || r.Body.Email != nil) && callerOf(ctx).Role != auth.Admin {
		return nil, newProblem(ctx, http.StatusForbidden, "forbidden", "Only an admin can change the role or the email address of a user.")
	}
	id := r.UserId.String()
	user, err := once(ctx, a, r.Params.IdempotencyKey, "updateUser", id, r.Body, func(s *store.Store) (gen.User, error) {
		return result(ctx, toUser, userError)(s.UpdateUser(ctx, callerOf(ctx).OrganizationID, id, a.Clock.Now(), func(u *store.User) {
			set(&u.Name, r.Body.Name)
			set(&u.TimeZone, r.Body.TimeZone)
			set(&u.Role, (*string)(r.Body.Role))
			set(&u.Email, r.Body.Email)
		}))
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateUser200JSONResponse(user), nil
}

func (a *api) DeleteUser(ctx context.Context, r gen.DeleteUserRequestObject) (gen.DeleteUserResponseObject, error) {
	if err := a.Store.DeleteUser(ctx, callerOf(ctx).OrganizationID, r.UserId.String()); err != nil {
		return nil, userError(ctx, err)
	}
	return gen.DeleteUser204Response{}, nil
}

func (a *api) ListContactMethods(ctx context.Context, r gen.ListContactMethodsRequestObject) (gen.ListContactMethodsResponseObject, error) {
	organization, id := callerOf(ctx).OrganizationID, r.UserId.String()
	if _, err := a.Store.User(ctx, organization, id); err != nil {
		return nil, userError(ctx, err)
	}
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toContactMethod, func(after string, limit int32) ([]store.ContactMethod, error) {
		return a.Store.ContactMethods(ctx, organization, id, after, limit)
	}, func(m store.ContactMethod) string { return m.ID })
	if err != nil {
		return nil, err
	}
	return gen.ListContactMethods200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) CreateContactMethod(ctx context.Context, r gen.CreateContactMethodRequestObject) (gen.CreateContactMethodResponseObject, error) {
	var f fields
	if !r.Body.Type.Valid() {
		f.add("/type", "must be email")
	}
	address := f.email("/address", r.Body.Address)
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	id, caller := r.UserId.String(), callerOf(ctx)
	method, err := once(ctx, a, r.Params.IdempotencyKey, "createContactMethod", id, r.Body, func(s *store.Store) (gen.ContactMethod, error) {
		// Without this rule a user could have pages copied to a stranger.
		verified := caller.Role == auth.Admin
		return result(ctx, toContactMethod, contactMethodError)(s.AddEmail(ctx, caller.OrganizationID, id, address, verified, a.Clock.Now()))
	})
	if err != nil {
		return nil, err
	}
	location := baseURL + "/users/" + id + "/contact_methods/" + method.Id.String()
	return gen.CreateContactMethod201JSONResponse{Body: method, Headers: gen.CreateContactMethod201ResponseHeaders{Location: &location}}, nil
}

func (a *api) DeleteContactMethod(ctx context.Context, r gen.DeleteContactMethodRequestObject) (gen.DeleteContactMethodResponseObject, error) {
	err := a.Store.DeleteContactMethod(ctx, callerOf(ctx).OrganizationID, r.UserId.String(), r.ContactMethodId.String(), a.Clock.Now())
	if err != nil {
		return nil, contactMethodError(ctx, err)
	}
	return gen.DeleteContactMethod204Response{}, nil
}
