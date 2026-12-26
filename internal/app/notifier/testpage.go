// SPDX-License-Identifier: Apache-2.0

package notifier

import (
	"context"
	"errors"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// TestPages is the part of the store that SendTestPage uses.
type TestPages interface {
	LogTestPage(ctx context.Context, organizationID, userID, channel string, a store.Attempt) error
}

// SendTestPage sends a test page to one address of a person, once, and logs
// it. It makes no alert group and does not go through the outbox, so it also
// works while no server runs. The error is a notify.SendError if the
// provider did not accept the message.
func SendTestPage(ctx context.Context, log TestPages, c clock.Clock, organizationID string, to store.User, name string, channel notify.Channel, address string) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	began := c.Now()
	_, err := channel.Send(ctx, notify.Message{Recipient: address, Content: TestPage(to.Name, name)})
	// The log has the send even if it took all the time, or somebody pressed
	// Ctrl+C.
	recording, stop := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer stop()
	return errors.Join(err, log.LogTestPage(recording, organizationID, to.ID, name, attempt(began, c.Now(), err)))
}

// TestPage words a test page. Nobody can take it for an alert.
func TestPage(person, channel string) notify.Content {
	return notify.Content{
		Head:  "TEST",
		Title: "Test page for " + person,
		Notes: []string{"Nothing is wrong, and you do not have to do anything.", "Messages about real alerts reach you in the same way."},
		More:  []notify.Field{{Name: "Channel", Value: channel}},
	}
}

func attempt(began, ended time.Time, err error) store.Attempt {
	a := store.Attempt{Outcome: store.Outcome(notify.OutcomeOf(err)), StartedAt: began, FinishedAt: ended}
	if err != nil {
		a.Error = notify.Advice(err).Reason
	}
	return a
}
