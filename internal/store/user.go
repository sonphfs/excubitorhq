// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// User is a person of the organization.
type User struct {
	ID        string
	Email     string // in lower case
	Name      string
	Role      string // admin or user
	TimeZone  string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ContactMethod is a way to reach a user.
type ContactMethod struct {
	ID         string
	Type       string // email, telegram or slack
	Address    *string
	VerifiedAt *time.Time
	CreatedAt  time.Time
}

func toUser(row gen.User, err error) (User, error) {
	if err != nil {
		return User{}, translate(err)
	}
	return User{
		ID: row.ID, Email: row.Email, Name: row.Name, Role: row.Role, TimeZone: row.TimeZone,
		CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
	}, nil
}

func toContactMethod(row gen.ContactMethod, err error) (ContactMethod, error) {
	if err != nil {
		return ContactMethod{}, translate(err)
	}
	m := ContactMethod{ID: row.ID, Type: row.Type, Address: row.Address, CreatedAt: row.CreatedAt.UTC()}
	if row.VerifiedAt != nil {
		at := row.VerifiedAt.UTC()
		m.VerifiedAt = &at
	}
	return m, nil
}

// CreateUser stores a new user. The ID and the times of u are not used.
func (s *Store) CreateUser(ctx context.Context, organizationID string, u User, now time.Time) (User, error) {
	return toUser(s.queries.InsertUser(ctx, gen.InsertUserParams{
		OrganizationID: organizationID, ID: newID(), Email: u.Email, Name: u.Name, Role: u.Role, TimeZone: u.TimeZone, CreatedAt: now,
	}))
}

// User returns one user.
func (s *Store) User(ctx context.Context, organizationID, id string) (User, error) {
	return toUser(s.queries.GetUser(ctx, gen.GetUserParams{OrganizationID: organizationID, ID: id}))
}

// Users returns up to limit users in the order of their email addresses,
// starting after the given one.
func (s *Store) Users(ctx context.Context, organizationID, after string, limit int32) ([]User, error) {
	rows, err := s.queries.ListUsers(ctx, gen.ListUsersParams{OrganizationID: organizationID, AfterEmail: after, MaxRows: limit})
	return all(rows, err, toUser)
}

// UpdateUser lets change edit a user and stores the result. Nobody else can
// change the user in between.
func (s *Store) UpdateUser(ctx context.Context, organizationID, id string, now time.Time, change func(*User)) (User, error) {
	return update(ctx, s, change, func(q *gen.Queries) (User, error) {
		return toUser(q.LockUser(ctx, gen.LockUserParams{OrganizationID: organizationID, ID: id}))
	}, func(q *gen.Queries, u User) (User, error) {
		return toUser(q.UpdateUser(ctx, gen.UpdateUserParams{
			OrganizationID: organizationID, ID: id, Email: u.Email, Name: u.Name, Role: u.Role, TimeZone: u.TimeZone, UpdatedAt: now,
		}))
	})
}

// DeleteUser removes a user with their contact methods and chat accounts.
func (s *Store) DeleteUser(ctx context.Context, organizationID, id string) error {
	return deleted(s.queries.DeleteUser(ctx, gen.DeleteUserParams{OrganizationID: organizationID, ID: id}))
}

// AddEmail stores an email address, in lower case, as a contact method.
// Pages are copied to a verified one only.
func (s *Store) AddEmail(ctx context.Context, organizationID, userID, address string, verified bool, now time.Time) (ContactMethod, error) {
	var verifiedAt *time.Time
	if verified {
		verifiedAt = &now
	}
	return toContactMethod(s.queries.InsertEmailMethod(ctx, gen.InsertEmailMethodParams{
		OrganizationID: organizationID, ID: newID(), UserID: userID, Address: &address, VerifiedAt: verifiedAt, CreatedAt: now,
	}))
}

// ContactMethods returns up to limit contact methods of a user in the order
// of their IDs, starting after the given one.
func (s *Store) ContactMethods(ctx context.Context, organizationID, userID, after string, limit int32) ([]ContactMethod, error) {
	rows, err := s.queries.ListContactMethods(ctx, gen.ListContactMethodsParams{
		OrganizationID: organizationID, UserID: userID, AfterID: after, MaxRows: limit,
	})
	return all(rows, err, toContactMethod)
}

// DeleteContactMethod removes a contact method of a user. That of a chat
// account also ends the link, so that the account cannot act for the user.
func (s *Store) DeleteContactMethod(ctx context.Context, organizationID, userID, id string, now time.Time) error {
	return s.inTx(ctx, func(q *gen.Queries) error {
		identityID, err := q.DeleteContactMethod(ctx, gen.DeleteContactMethodParams{OrganizationID: organizationID, UserID: userID, ID: id})
		if err != nil {
			return translate(err)
		}
		if identityID == nil {
			return nil
		}
		return q.UnlinkChatIdentity(ctx, gen.UnlinkChatIdentityParams{OrganizationID: organizationID, ID: *identityID, UnlinkedAt: &now})
	})
}
