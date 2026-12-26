// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// AC-A1-05: the API shows what could not be read.
func TestUnmappableEvents(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann, other := f.client(t, "ann"), f.client(t, "eve")
	ctx, id := t.Context(), uuid.MustParse(defaultIntegration)
	if err := f.exec("SELECT alert_event_create_partition($1)", at); err != nil {
		t.Fatal(err)
	}
	payloads := []string{"first \xff", "good", "second", "third"}
	var events []store.NewEvent
	for i, payload := range payloads {
		events = append(events, store.NewEvent{IntegrationID: defaultIntegration, ReceivedAt: at, Payload: []byte(payload)})
		if i == 0 {
			events[0].ContentType = "text/plain"
		}
	}
	ids := must(f.store.InsertEvents(ctx, store.Default.OrganizationID, events))
	same(t, "before the engine has read them", len(must(ann.ListUnmappableEventsWithResponse(ctx, id, nil)).JSON200.Items), 0)
	must(f.store.ProcessInbox(ctx, store.Default.OrganizationID, at, 10, func(e store.Event) store.Decision {
		d := store.Decision{Voice: store.Voice{Channel: "telegram", Recipient: "42"}, Message: "x"}
		if string(e.Payload) != "good" {
			d.MappingError = fmt.Sprintf("cannot read %.6q", e.Payload)
		}
		return d
	}))

	params := apiclient.ListUnmappableEventsParams{Limit: ptr(int32(2))}
	first := must(ann.ListUnmappableEventsWithResponse(ctx, id, &params)).JSON200
	same(t, "the newest first", []int64{first.Items[0].Id, first.Items[1].Id}, []int64{ids[3], ids[2]})
	params.Cursor = first.NextCursor
	last := must(ann.ListUnmappableEventsWithResponse(ctx, id, &params)).JSON200
	same(t, "the last page", last, &apiclient.UnmappableEventList{Items: []apiclient.UnmappableEvent{
		{Id: ids[0], ReceivedAt: at, ContentType: ptr("text/plain"), PayloadSize: 7, Error: `cannot read "first "`},
	}})
	params.Cursor = ptr("eyJhZnRlciI6IngifQ") // {"after":"x"}
	wantCode(t, "a made-up cursor", must(ann.ListUnmappableEventsWithResponse(ctx, id, &params)).ApplicationproblemJSON400, "malformed_request")

	same(t, "one with its payload", must(ann.GetUnmappableEventWithResponse(ctx, id, ids[0])).JSON200, &apiclient.UnmappableEventDetail{
		Id: ids[0], ReceivedAt: at, ContentType: ptr("text/plain"), PayloadSize: 7, Error: `cannot read "first "`, Payload: "first \uFFFD",
	})
	wantCode(t, "one that was read", must(ann.GetUnmappableEventWithResponse(ctx, id, ids[1])).ApplicationproblemJSON404, "not_found")
	wantCode(t, "another integration", must(ann.GetUnmappableEventWithResponse(ctx, uuid.New(), ids[0])).ApplicationproblemJSON404, "not_found")
	wantCode(t, "another organization lists", must(other.ListUnmappableEventsWithResponse(ctx, id, nil)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "another organization reads", must(other.GetUnmappableEventWithResponse(ctx, id, ids[0])).ApplicationproblemJSON404, "not_found")
}
