// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// ChatChannel is a chat that can receive messages for a team.
type ChatChannel struct {
	ID        string
	Provider  string // telegram
	ChatID    string // what the provider calls it
	Title     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func toChatChannel(row gen.ChatChannel, err error) (ChatChannel, error) {
	if err != nil {
		return ChatChannel{}, translate(err)
	}
	return ChatChannel{
		ID: row.ID, Provider: row.Provider, ChatID: row.ExternalChatID, Title: row.Title,
		CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
	}, nil
}

// CreateChatChannel stores a new chat. The ID and the times of v are not
// used. The error is ErrTaken if the organization has the chat already.
func (s *Store) CreateChatChannel(ctx context.Context, organizationID string, v ChatChannel, now time.Time) (ChatChannel, error) {
	return toChatChannel(s.queries.InsertChatChannel(ctx, gen.InsertChatChannelParams{
		OrganizationID: organizationID, ID: newID(), Provider: v.Provider, ExternalChatID: v.ChatID, Title: v.Title, CreatedAt: now,
	}))
}

// ChatChannel returns one chat.
func (s *Store) ChatChannel(ctx context.Context, organizationID, id string) (ChatChannel, error) {
	return toChatChannel(s.queries.GetChatChannel(ctx, gen.GetChatChannelParams{OrganizationID: organizationID, ID: id}))
}

// ChatChannels returns up to limit chats in the order of their IDs, starting
// after the given one.
func (s *Store) ChatChannels(ctx context.Context, organizationID, after string, limit int32) ([]ChatChannel, error) {
	rows, err := s.queries.ListChatChannels(ctx, gen.ListChatChannelsParams{OrganizationID: organizationID, AfterID: after, MaxRows: limit})
	return all(rows, err, toChatChannel)
}

// RenameChatChannel changes the title of a chat.
func (s *Store) RenameChatChannel(ctx context.Context, organizationID, id, title string, now time.Time) (ChatChannel, error) {
	return toChatChannel(s.queries.UpdateChatChannelTitle(ctx, gen.UpdateChatChannelTitleParams{
		OrganizationID: organizationID, ID: id, Title: title, UpdatedAt: now,
	}))
}

// DeleteChatChannel removes a chat. It is ErrInUse while a team or a step of
// a policy points to it.
func (s *Store) DeleteChatChannel(ctx context.Context, organizationID, id string) error {
	return deleted(s.queries.DeleteChatChannel(ctx, gen.DeleteChatChannelParams{OrganizationID: organizationID, ID: id}))
}
