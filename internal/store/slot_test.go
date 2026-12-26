// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store"
)

// queue stores messages such as "a 1" for the chat a.
func queue(t *testing.T, s *store.Store, messages ...string) {
	t.Helper()
	for i, m := range messages {
		insert(t, s, m)
		_, err := s.ProcessInbox(t.Context(), org, start.Add(time.Duration(i-len(messages))*time.Millisecond), 1, func(e store.Event) store.Decision {
			chat, _, _ := strings.Cut(string(e.Payload), " ")
			return store.Decision{Voice: store.Voice{Channel: "telegram", Recipient: chat}, Message: string(e.Payload)}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func texts(all []store.Notification) string {
	var got []string
	for _, n := range all {
		got = append(got, n.Message)
	}
	return strings.Join(got, ", ")
}

func TestAChatGetsOneMessageAtATime(t *testing.T) {
	t.Parallel()
	s, _ := setup(t)
	queue(t, s, "a 1", "a 2", "b 1", "a 3")
	after := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }
	first := claim(t, s, start)
	if len(first) != 2 || !strings.Contains(texts(first), "a 1") || !strings.Contains(texts(first), "b 1") {
		t.Fatalf("claimed %q, want the first of each chat", texts(first))
	}
	if got := claim(t, s, after(14)); len(got) != 0 {
		t.Errorf("claimed %q while the first ones are being sent", texts(got))
	}
	// The process has crashed. Its messages wait for their lease, the others
	// only for the chat.
	second := claim(t, s, after(15))
	if texts(second) != "a 2" {
		t.Errorf("claimed %q after a crash, want a 2", texts(second))
	}
	release(t, s, after(16), store.Release{}, first...) // too late: it is not theirs any more
	if got := claim(t, s, after(16)); texts(got) != "" && texts(got) != "b 1" {
		t.Errorf("claimed %q with a slot of somebody else", texts(got))
	}
	release(t, s, after(16), store.Release{PausedUntil: after(46)}, second...)
	if got := claim(t, s, after(45)); len(got) != 0 {
		t.Errorf("claimed %q during a pause", texts(got))
	}
	if got := claim(t, s, after(46)); texts(got) != "a 3" {
		t.Errorf("claimed %q after the pause, want a 3", texts(got))
	}
}

// A chat gets a burst, then one message each time, and a new burst after a
// quiet time. A page that nobody needs costs nothing.
func TestThePaceOfAChat(t *testing.T) {
	t.Parallel()
	s, _ := setup(t)
	var messages []string
	for i := range 9 {
		messages = append(messages, fmt.Sprintf("a %d", i))
	}
	queue(t, s, messages...)
	var sent []int
	run := func(from, to int, cost time.Duration) {
		for second := from; second < to; second++ {
			at := start.Add(time.Duration(second) * time.Second)
			for got := claim(t, s, at); len(got) > 0; got = claim(t, s, at) {
				if _, err := s.MarkSent(t.Context(), org, got[0], at, "1"); err != nil {
					t.Fatal(err)
				}
				release(t, s, at, store.Release{Cost: cost, Slack: 8 * time.Second}, got...)
				sent = append(sent, second)
			}
		}
	}
	run(0, 13, 4*time.Second)
	if got := fmt.Sprint(sent); got != "[0 0 0 4 8 12]" {
		t.Errorf("sent after %s seconds", got)
	}
	sent = nil
	run(100, 101, 4*time.Second)
	if len(sent) != 3 {
		t.Errorf("%d messages after a quiet time, want 3", len(sent))
	}
	queue(t, s, "b 1", "b 2", "b 3", "b 4", "b 5", "b 6")
	sent = nil
	run(200, 201, 0)
	if len(sent) != 6 {
		t.Errorf("%d messages that cost nothing, want 6", len(sent))
	}
}

func TestConcurrentNotifiersShareTheQueueOfAChat(t *testing.T) {
	t.Parallel()
	s, _ := setup(t)
	const messages = 40
	for i := range messages {
		queue(t, s, fmt.Sprint("a ", i))
	}
	var sending, sent atomic.Int32
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for sent.Load() < messages && t.Context().Err() == nil {
				got, err := s.ClaimNotifications(t.Context(), org, "telegram", start, time.Minute, 10)
				if err != nil {
					t.Error(err)
					return
				}
				if len(got) == 0 {
					continue // another one has the turn
				}
				if n := sending.Add(1); n != 1 || len(got) != 1 {
					t.Errorf("%d processes send to the chat, %d messages", n, len(got))
				}
				if _, err := s.MarkSent(t.Context(), org, got[0], start, "1"); err != nil {
					t.Error(err)
				}
				sent.Add(1)
				sending.Add(-1)
				release(t, s, start, store.Release{}, got...)
			}
		})
	}
	wg.Wait()
	if n := sent.Load(); n != messages {
		t.Errorf("%d messages sent, want %d", n, messages)
	}
}

// A page to a chat goes before the changes of older messages, and both keep
// to the same queue.
func TestAnEditWaitsForAPage(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	queue(t, s, "a 1", "a 2", "b 1")
	for _, n := range claim(t, s, start) {
		if _, err := s.MarkSent(t.Context(), org, n, start, "1"); err != nil {
			t.Fatal(err)
		}
		release(t, s, start, store.Release{}, n)
	}
	exec(t, pool, "UPDATE notification SET edit_due_at = $1 WHERE status = 'sent'", start)
	edit := func(at time.Time) string {
		e, err := s.ClaimEdit(t.Context(), org, at, time.Minute)
		if err != nil {
			return err.Error()
		}
		return e.Message
	}
	if got := edit(start); got != "b 1" {
		t.Errorf("the first edit: %s, want b 1", got)
	}
	if got := edit(start); got != store.ErrNotFound.Error() {
		t.Errorf("an edit in a chat with a waiting page: %s", got)
	}
	page := claim(t, s, start)
	if texts(page) != "a 2" {
		t.Fatalf("claimed %q", texts(page))
	}
	if got := edit(start); got != store.ErrNotFound.Error() {
		t.Errorf("an edit while a page is being sent: %s", got)
	}
	if _, err := s.MarkSent(t.Context(), org, page[0], start, "2"); err != nil {
		t.Fatal(err)
	}
	release(t, s, start, store.Release{}, page...)
	if got := edit(start); got != "a 1" {
		t.Errorf("an edit after the page: %s, want a 1", got)
	}
	queue(t, s, "a 3")
	if got := claim(t, s, start); len(got) != 0 {
		t.Errorf("claimed %q during an edit", texts(got))
	}
}

// Two processes want the same slot at the same moment. The second one waits
// for the row, and must then see what the first one did.
func TestTheSecondForASlot(t *testing.T) {
	t.Parallel()
	for name, first := range map[string]string{
		"the first one still sends": "UPDATE send_slot SET free_at = free_at + interval '15 seconds'",
		"an edit":                   "UPDATE send_slot SET free_at = free_at + interval '15 seconds'",
		"the first one has sent":    "UPDATE send_slot SET free_at = free_at; UPDATE notification SET status = 'sent', sent_at = created_at WHERE status = 'pending'",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, pool := setup(t)
			queue(t, s, "a 1", "a 2")
			one := claim(t, s, start)
			if _, err := s.MarkSent(t.Context(), org, one[0], start, "1"); err != nil {
				t.Fatal(err)
			}
			release(t, s, start, store.Release{}, one...)

			if name == "an edit" {
				exec(t, pool, "UPDATE notification SET status = 'sent', sent_at = created_at, edit_due_at = $1", start)
			}

			tx, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(t.Context()) }()
			if _, err := tx.Exec(t.Context(), first); err != nil {
				t.Fatal(err)
			}
			second := make(chan []store.Notification, 1)
			go func() {
				if name == "an edit" {
					e, err := s.ClaimEdit(t.Context(), org, start, time.Minute)
					if !errors.Is(err, store.ErrNotFound) {
						t.Errorf("claimed the edit %q, %v", e.Message, err)
					}
					second <- nil
					return
				}
				got, err := s.ClaimNotifications(t.Context(), org, "telegram", start, time.Minute, 10)
				if err != nil {
					t.Error(err)
				}
				second <- got
			}()
			for waiting := 0; waiting == 0; {
				if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting); err != nil {
					t.Fatal(err)
				}
			}
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			if got := <-second; len(got) != 0 {
				t.Errorf("claimed %q", texts(got))
			}
			if strings.HasSuffix(name, "has sent") {
				queue(t, s, "a 3")
				if got := claim(t, s, start); texts(got) != "a 3" {
					t.Errorf("claimed %q, want a 3 at once: nobody uses the slot", texts(got))
				}
			}
		})
	}
}

// EXC-358: a page does not wait for other messages, whether they go to the
// same chat or to others.
func TestPagesGoFirst(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "dan")
	messages := []string{"dan notice"}
	for i := range 12 {
		messages = append(messages, fmt.Sprintf("chat%d notice", i))
	}
	exec(t, o.pool, "UPDATE integration SET escalation_policy_id = NULL")
	queue(t, o.Store, messages...)
	exec(t, o.pool, "UPDATE integration SET escalation_policy_id = $1", o.policy.ID)
	o.receive(t, 0, "a firing")
	first := claim(t, o.Store, start)
	if len(first) != 10 {
		t.Fatalf("claimed %d messages, want a full batch", len(first))
	}
	var page store.Notification
	for _, n := range first {
		if n.IsPage {
			page = n
		}
	}
	if page.Recipient != "dan" {
		t.Fatalf("claimed %q, want the page among them", texts(first))
	}
	if _, err := o.MarkSent(t.Context(), org, page, start, "1"); err != nil {
		t.Fatal(err)
	}
	release(t, o.Store, start, store.Release{}, first...)
	if rest := texts(claim(t, o.Store, start)); !strings.Contains(rest, "dan notice") {
		t.Errorf("claimed %q after the page, want the notice too", rest)
	}
}

// EXC-358: a storm fills the outbox before PostgreSQL has counted its rows
// again. The next message must still be found at once.
func TestAClaimAtTheStartOfAStorm(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	exec(t, pool, "ALTER TABLE notification SET (autovacuum_enabled = false)")
	queue(t, s, "a 1")
	exec(t, pool, "ANALYZE notification")
	exec(t, pool, `INSERT INTO notification (organization_id, id, alert_event_id, alert_event_received_at, channel, recipient, message, next_attempt_at, created_at)
		SELECT o.id, gen_random_uuid(), -n, $1, 'telegram', 'a', 'Storm', $1, $1 FROM organization AS o, generate_series(1, 30000) AS n`, start)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	got, err := s.ClaimNotifications(ctx, org, "telegram", start, time.Minute, 10)
	if err != nil {
		t.Fatal(err)
	}
	if texts(got) != "a 1" {
		t.Errorf("claimed %q, want the oldest message", texts(got))
	}
}
