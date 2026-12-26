// SPDX-License-Identifier: Apache-2.0

// Package breakglass tells people that paging is down because PostgreSQL
// cannot be used (EXC-356, ADR-0033). It needs nothing from the database.
package breakglass

import (
	"context"
	"log/slog"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
)

// The message has to arrive within 90 seconds. In the worst case the outage
// begins right after a check, and the first check after Patience has to run
// into its timeout. That leaves time to send the message a second time.
const (
	// Patience is how long the database may be away before anybody hears of it.
	Patience     = 60 * time.Second
	checkEvery   = 10 * time.Second
	recheckAfter = 5 * time.Second // after a failure
	timeout      = 5 * time.Second // of a check, and of a message
	remindEvery  = time.Hour
)

// Watch checks the database from one process. Processes cannot agree on who
// reports an outage without a database, so each one does.
type Watch struct {
	// Check returns an error if the database cannot be used, for writes too.
	Check func(ctx context.Context) error
	// Channel is nil if nobody has set up the channel. Then only the log
	// tells about an outage.
	Channel   notify.Channel
	Recipient string
	Server    string // names this process in the messages
	Clock     clock.Clock
	Logger    *slog.Logger
}

// Run watches until ctx ends.
func (w *Watch) Run(ctx context.Context) error {
	var (
		usable   = w.Clock.Now() // the last time that a check succeeded
		began    time.Time       // of the outage that people know about
		told     bool            // people know about an outage, and not that it is over
		reported bool            // the log does
		reminded time.Time
	)
	for {
		if now := w.Clock.Now(); w.Channel == nil && now.Sub(reminded) >= remindEvery {
			w.Logger.Warn("nobody will hear of it when paging is down: the break-glass channel is not set up")
			reminded = now
		}
		err := w.check(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		now, wait := w.Clock.Now(), recheckAfter
		switch {
		case err == nil:
			if reported {
				w.Logger.Info("the database can be used again", "outage_began_at", began)
			}
			if told {
				told = !w.send(ctx, notify.Content{
					Head: "Paging works again",
					Notes: []string{
						"The server " + w.Server + " can use PostgreSQL again. It could not from " + clockTime(began) + " to " + clockTime(now) + ".",
						"Alerts that a source has given up on in this time are not in the system.",
					},
				})
			}
			reported, usable = false, now
			if !told {
				wait = checkEvery
			}
		case now.Sub(usable) >= Patience:
			if !reported {
				w.Logger.Error("paging is down: the database cannot be used", "error", err.Error(), "outage_began_at", usable)
				reported = true
				if !told { // else this outage goes on, for all that people know
					began = usable
				}
			}
			if !told {
				told = w.send(ctx, notify.Content{
					Head: "Paging is down",
					Notes: []string{
						"The server " + w.Server + " has not been able to use PostgreSQL since " + clockTime(began) + ".",
						"It accepts no alerts and pages nobody until this is over. Another message will say so.",
					},
				})
			}
		}
		if err := w.Clock.Sleep(ctx, wait); err != nil {
			return err
		}
	}
}

func clockTime(t time.Time) string { return t.UTC().Format("2006-01-02 15:04:05 UTC") }

func (w *Watch) check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return w.Check(ctx)
}

// send reports whether the message has arrived. If not, the next check sends
// it again.
func (w *Watch) send(ctx context.Context, content notify.Content) bool {
	if w.Channel == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if _, err := w.Channel.Send(ctx, notify.Message{Recipient: w.Recipient, Content: content}); err != nil {
		w.Logger.Error("break-glass message not sent, retrying", "error", err.Error())
		return false
	}
	w.Logger.Info("break-glass message sent", "message", content.Head)
	return true
}
