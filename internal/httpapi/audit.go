// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// changesNothing lists the operations that change nothing although they are
// no GET. They leave no audit record.
var changesNothing = map[string]bool{
	"TestMapping":  true,
	"PreviewAlert": true,
}

// ownTransaction lists the operations that wait for something other than the
// database, such as a password hash or another server. A connection must not
// stay busy that long, so their handlers call api.change around their writes.
var ownTransaction = map[string]bool{
	"CreateSession":          true,
	"ChangePassword":         true,
	"CreateTelegramLinkCode": true,
}

// auditedValues lists the fields of a body whose value goes into the audit
// record. Of all others it names the field only, so a new field cannot leak
// a secret.
var auditedValues = []string{"role", "scope"}

// entry is the audit record of the request that runs.
type entry struct {
	record    store.AuditRecord
	unchanged bool
}

// entryOf returns the audit record of the request. It panics in a request
// that leaves none.
func entryOf(ctx context.Context) *entry { return ctx.Value(entryKey).(*entry) }

// by names the user that a request without a caller has turned out to be from.
func (e *entry) by(userID string) { e.record.Actor, e.record.UserID = store.ActorUser, userID }

// nothingChanged says that the request leaves no audit record: it was a
// preview, a repeat with an Idempotency-Key, or a configuration that the
// server already has.
func nothingChanged(ctx context.Context) { entryOf(ctx).unchanged = true }

// audit writes one record for each request that changes something. The change
// and the record are in one transaction, so there is never one without the
// other. A handler needs to know nothing about it.
func (a *api) audit(next gen.StrictHandlerFunc, operation string) gen.StrictHandlerFunc {
	if changesNothing[operation] {
		return next
	}
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		if safe(r.Method) {
			return next(ctx, w, r, request)
		}
		e := &entry{record: store.AuditRecord{
			OrganizationID: store.Default.OrganizationID, // of a sign-in
			At:             a.Clock.Now(), Actor: store.ActorAnonymous,
			Action: strings.ToLower(operation[:1]) + operation[1:], Resource: strings.TrimPrefix(r.URL.Path, baseURL+"/"),
			Outcome: store.OutcomeDone, Detail: detailOf(request),
		}}
		e.record.Address, _ = ctx.Value(addressKey).(string)
		if caller, ok := ctx.Value(callerKey).(Caller); ok {
			e.record.OrganizationID, e.record.APITokenID = caller.OrganizationID, caller.apiToken
			if e.record.Actor = store.ActorService; caller.UserID != "" {
				e.by(caller.UserID)
			}
		}
		ctx = context.WithValue(ctx, entryKey, e)
		if ownTransaction[operation] {
			return next(ctx, w, r, request)
		}
		var response any
		err := a.change(ctx, func(ctx context.Context) (err error) {
			response, err = next(ctx, w, r, request)
			if id := idOf(response); id != "" && r.Method == http.MethodPost {
				e.record.Resource += "/" + id
			}
			return err
		})
		if err != nil {
			return nil, err
		}
		return response, nil
	}
}

// change runs do and writes the audit record of the request, both in one
// transaction. Do must use the context that it receives.
func (a *api) change(ctx context.Context, do func(ctx context.Context) error) error {
	e := entryOf(ctx)
	err := a.Store.Transaction(ctx, func(ctx context.Context) error {
		if err := do(ctx); err != nil || e.unchanged {
			return err
		}
		var err error
		e.record, err = a.Store.WriteAudit(ctx, e.record)
		return err
	})
	if err != nil || e.unchanged {
		return err
	}
	r := e.record
	a.Audit.InfoContext(ctx, "audit", "request_id", requestID(ctx), "audit_id", r.ID, "organization_id", r.OrganizationID,
		"occurred_at", r.At.UTC(), "actor", r.Actor, "user_id", r.UserID, "api_token_id", r.APITokenID, "address", r.Address,
		"action", r.Action, "resource", r.Resource, "outcome", r.Outcome, "detail", r.Detail)
	return nil
}

// refused writes the audit record of a wrong password. UserID is the account
// that it was for, or empty if there is none.
func (a *api) refused(ctx context.Context, userID string) error {
	e := entryOf(ctx)
	e.record.Outcome, e.record.Detail = store.OutcomeRefused, map[string]any{}
	if userID != "" {
		e.record.Detail["account"] = userID
	}
	return a.change(ctx, func(context.Context) error { return nil })
}

// detailOf returns which fields the body of a request has.
func detailOf(request any) map[string]any {
	body := reflect.Indirect(reflect.ValueOf(request)).FieldByName("Body")
	if !body.IsValid() || body.IsNil() {
		return nil
	}
	var fields map[string]any
	text, err := json.Marshal(body.Interface())
	if err != nil || json.Unmarshal(text, &fields) != nil {
		return nil
	}
	detail := map[string]any{"fields": slices.Sorted(maps.Keys(fields))}
	for _, name := range auditedValues {
		if value, found := fields[name]; found {
			detail[name] = value
		}
	}
	return detail
}

// idOf returns the ID of the object in an answer, if it is about one.
func idOf(response any) string {
	v := reflect.ValueOf(response)
	if v.Kind() != reflect.Struct {
		return ""
	}
	if body := v.FieldByName("Body"); body.IsValid() {
		v = body
	}
	if v.Kind() != reflect.Struct {
		return ""
	}
	if id := v.FieldByName("Id"); id.IsValid() {
		if id, ok := id.Interface().(uuid.UUID); ok {
			return id.String()
		}
	}
	return ""
}
