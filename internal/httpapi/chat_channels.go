// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const maxChatTitle = 100

// How the providers call a chat.
var (
	telegramChat = regexp.MustCompile(`^-?[1-9][0-9]{0,18}$`)
	slackChat    = regexp.MustCompile(`^[CG][A-Z0-9]{1,19}$`)
)

// chat checks which chat a chat channel stands for.
func (f *fields) chat(providerPointer, provider, chatPointer, chat string) {
	switch gen.ChatChannelProvider(provider) {
	case gen.ChatChannelProviderTelegram:
		if !telegramChat.MatchString(chat) {
			f.add(chatPointer, "must have at most 19 digits, with a leading minus for a group")
		}
	case gen.ChatChannelProviderSlack:
		if !slackChat.MatchString(chat) {
			f.add(chatPointer, "must be the ID of a channel, such as C0123ABCD, and not its name")
		}
	default:
		f.add(providerPointer, "must be telegram or slack")
	}
}

func toChatChannel(v store.ChatChannel) gen.ChatChannel {
	return gen.ChatChannel{
		Id: uuid.MustParse(v.ID), Provider: gen.ChatChannelProvider(v.Provider), ExternalChatId: v.ChatID, Title: v.Title,
		CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
}

func chatChannelError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newProblem(ctx, http.StatusNotFound, "not_found", "This chat channel does not exist.")
	case errors.Is(err, store.ErrTaken):
		return newProblem(ctx, http.StatusConflict, "chat_taken", "Another chat channel stands for this chat.")
	case errors.Is(err, store.ErrInUse):
		return newProblem(ctx, http.StatusConflict, "in_use", "A team or an escalation policy still sends messages to this chat channel.")
	}
	return err
}

func (a *api) ListChatChannels(ctx context.Context, r gen.ListChatChannelsRequestObject) (gen.ListChatChannelsResponseObject, error) {
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toChatChannel, func(after string, limit int32) ([]store.ChatChannel, error) {
		return a.Store.ChatChannels(ctx, callerOf(ctx).OrganizationID, after, limit)
	}, func(v store.ChatChannel) string { return v.ID })
	if err != nil {
		return nil, err
	}
	return gen.ListChatChannels200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) CreateChatChannel(ctx context.Context, r gen.CreateChatChannelRequestObject) (gen.CreateChatChannelResponseObject, error) {
	var f fields
	f.chat("/provider", string(r.Body.Provider), "/external_chat_id", r.Body.ExternalChatId)
	f.text("/title", r.Body.Title, maxChatTitle)
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	channel, err := once(ctx, a, r.Params.IdempotencyKey, "createChatChannel", "", r.Body, func(s *store.Store) (gen.ChatChannel, error) {
		v := store.ChatChannel{Provider: string(r.Body.Provider), ChatID: r.Body.ExternalChatId, Title: r.Body.Title}
		return result(ctx, toChatChannel, chatChannelError)(s.CreateChatChannel(ctx, callerOf(ctx).OrganizationID, v, a.Clock.Now()))
	})
	if err != nil {
		return nil, err
	}
	location := baseURL + "/chat_channels/" + channel.Id.String()
	return gen.CreateChatChannel201JSONResponse{Body: channel, Headers: gen.CreateChatChannel201ResponseHeaders{Location: &location}}, nil
}

func (a *api) GetChatChannel(ctx context.Context, r gen.GetChatChannelRequestObject) (gen.GetChatChannelResponseObject, error) {
	channel, err := result(ctx, toChatChannel, chatChannelError)(a.Store.ChatChannel(ctx, callerOf(ctx).OrganizationID, r.ChatChannelId.String()))
	if err != nil {
		return nil, err
	}
	return gen.GetChatChannel200JSONResponse(channel), nil
}

func (a *api) UpdateChatChannel(ctx context.Context, r gen.UpdateChatChannelRequestObject) (gen.UpdateChatChannelResponseObject, error) {
	var f fields
	if r.Body.Title != nil {
		f.text("/title", *r.Body.Title, maxChatTitle)
	}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	id := r.ChatChannelId.String()
	channel, err := once(ctx, a, r.Params.IdempotencyKey, "updateChatChannel", id, r.Body, func(s *store.Store) (gen.ChatChannel, error) {
		organization := callerOf(ctx).OrganizationID
		if r.Body.Title == nil { // nothing to change
			return result(ctx, toChatChannel, chatChannelError)(s.ChatChannel(ctx, organization, id))
		}
		return result(ctx, toChatChannel, chatChannelError)(s.RenameChatChannel(ctx, organization, id, *r.Body.Title, a.Clock.Now()))
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateChatChannel200JSONResponse(channel), nil
}

func (a *api) DeleteChatChannel(ctx context.Context, r gen.DeleteChatChannelRequestObject) (gen.DeleteChatChannelResponseObject, error) {
	if err := a.Store.DeleteChatChannel(ctx, callerOf(ctx).OrganizationID, r.ChatChannelId.String()); err != nil {
		return nil, chatChannelError(ctx, err)
	}
	return gen.DeleteChatChannel204Response{}, nil
}
