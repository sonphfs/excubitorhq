// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store"
)

var (
	start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	org   = store.Default.OrganizationID
)

func setup(t *testing.T) (*store.Store, *pgxpool.Pool) {
	t.Helper()
	pool := dbtest.Pool(t)
	return setupOn(t, pool), pool
}

func setupOn(t *testing.T, pool *pgxpool.Pool) *store.Store {
	t.Helper()
	// Only the days that the tests use: eight for each test take longer than
	// most of the tests.
	if _, err := pool.Exec(t.Context(), "SELECT alert_event_create_partition($1::date + day) FROM generate_series(0, 1) AS day", start); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	for range 2 { // every start of the server repeats it
		if err := s.EnsureDefault(t.Context(), "generic", start); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func insert(t *testing.T, s *store.Store, payload string) int64 {
	t.Helper()
	ids, err := s.InsertEvents(t.Context(), org, []store.NewEvent{{IntegrationID: store.Default.ID, ReceivedAt: start, Payload: []byte(payload)}})
	if err != nil {
		t.Fatal(err)
	}
	return ids[0]
}

func toChat(e store.Event) store.Decision {
	return store.Decision{Voice: store.Voice{Channel: "telegram", Recipient: "42"}, Message: string(e.Payload)}
}

func claim(t *testing.T, s *store.Store, now time.Time) []store.Notification {
	t.Helper()
	var all []store.Notification
	for _, channel := range []string{"telegram", "email"} {
		claimed, err := s.ClaimNotifications(t.Context(), org, channel, now, time.Minute, 10)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, claimed...)
	}
	return all
}

func release(t *testing.T, s *store.Store, now time.Time, r store.Release, all ...store.Notification) {
	t.Helper()
	for _, n := range all {
		if err := s.ReleaseSlot(t.Context(), org, n.Slot, now, r); err != nil {
			t.Error(err)
		}
	}
}

func TestEventsAreProcessedOnceAndInOrder(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	var want []string
	for i := range 5 {
		want = append(want, fmt.Sprint("alert ", i))
		insert(t, s, want[i])
	}
	insert(t, s, "") // an empty body is still an event

	var got []string
	decide := func(e store.Event) store.Decision {
		got = append(got, string(e.Payload))
		if len(e.Payload) == 0 {
			d := toChat(e)
			d.MappingError = "empty"
			return d
		}
		return toChat(e)
	}
	for _, wantCount := range []int{4, 2, 0} {
		count, err := s.ProcessInbox(t.Context(), org, start, 4, decide)
		if err != nil || count != wantCount {
			t.Fatalf("processed %d, %v; want %d", count, err, wantCount)
		}
	}
	if !slices.Equal(got, append(want, "")) {
		t.Errorf("order = %q", got)
	}
	var notifications, unmappable int
	if err := pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM notification),
		(SELECT count(*) FROM alert_event WHERE outcome = 'unmappable' AND mapping_error = 'empty')`).Scan(&notifications, &unmappable); err != nil {
		t.Fatal(err)
	}
	if notifications != 6 || unmappable != 1 {
		t.Errorf("%d notifications and %d unmappable events, want 6 and 1", notifications, unmappable)
	}
}

func TestABatchKeepsItsOrder(t *testing.T) {
	s, pool := setup(t)
	testBatch(t, s, pool)
}

// Without prepared statements pgx has to encode the arrays in another way.
func TestABatchThroughPgBouncer(t *testing.T) {
	databaseURL := dbtest.New(t)
	throughPgBouncer := dbtest.ThroughPgBouncer(t, databaseURL)
	direct := dbtest.Open(t, databaseURL)
	pool, err := db.Open(t.Context(), throughPgBouncer, db.Options{Name: "test", MaxConns: 2, StatementTimeout: 30 * time.Second, PollOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.EnsurePartitions(t.Context(), direct, start); err != nil {
		t.Fatal(err)
	}
	testBatch(t, store.New(pool), direct)
}

func testBatch(t *testing.T, s *store.Store, pool *pgxpool.Pool) {
	t.Helper()
	contentTypes := map[string]string{ // sent: stored
		"application/json": "application/json", "": "<null>", "a\x00b\xff\xfec": "abc",
		strings.Repeat("a", 199) + "\u00e9": strings.Repeat("a", 199),
	}
	var events []store.NewEvent
	for sent := range contentTypes {
		events = append(events, store.NewEvent{IntegrationID: store.Default.ID, ReceivedAt: start, ContentType: sent, Payload: []byte(sent)})
	}
	for i := range 60 {
		events = append(events, store.NewEvent{IntegrationID: store.Default.ID, ReceivedAt: start, Payload: fmt.Append(nil, i)})
	}
	events = append(events, store.NewEvent{IntegrationID: store.Default.ID, ReceivedAt: start.AddDate(0, 0, 1)}) // another partition, no payload
	ids, err := s.InsertEvents(t.Context(), org, events)
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range events {
		var contentType string
		var payload []byte
		var size int
		err := pool.QueryRow(t.Context(), "SELECT coalesce(content_type, '<null>'), raw_payload, payload_size FROM alert_event WHERE id = $1", ids[i]).
			Scan(&contentType, &payload, &size)
		if err != nil {
			t.Fatal(err)
		}
		if contentType != contentTypes[e.ContentType] || string(payload) != string(e.Payload) || size != len(e.Payload) || i > 0 && ids[i] <= ids[i-1] {
			t.Errorf("event %d (ID %d) is stored as %q, %q, %d bytes", i, ids[i], contentType, payload, size)
		}
	}

	// A batch is stored as a whole or not at all.
	events = []store.NewEvent{
		{IntegrationID: store.Default.ID, ReceivedAt: start, Payload: []byte("good")},
		{IntegrationID: store.Default.ID, ReceivedAt: start.AddDate(1, 0, 0), Payload: []byte("no partition")},
	}
	if _, err := s.InsertEvents(t.Context(), org, events); err == nil {
		t.Error("an event of a day without a partition was stored")
	}
	var count int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM alert_event WHERE raw_payload = 'good'").Scan(&count); err != nil || count != 0 {
		t.Errorf("%d events of the failed batch are stored, %v", count, err)
	}
}

// What an integration uses counts for the UTC day.
func TestTheUseOfAnIntegration(t *testing.T) {
	t.Parallel()
	s, _ := setup(t)
	raw := token.New(token.Integration)
	if err := s.SetDefaultToken(t.Context(), raw, start); err != nil {
		t.Fatal(err)
	}
	midnight, elsewhere := start.Truncate(24*time.Hour), time.FixedZone("", 14*3600)
	for _, add := range []struct {
		at    time.Time
		bytes int64
	}{{midnight.Add(-time.Microsecond), 7}, {midnight, 2}, {start.In(elsewhere), 3}} {
		if err := s.AddUsage(t.Context(), store.Default, add.at, add.bytes); err != nil {
			t.Fatal(err)
		}
	}
	for at, want := range map[time.Time]int64{midnight.Add(-time.Hour): 7, start: 5, midnight.AddDate(0, 0, 1): 0} {
		if got, err := s.IntegrationOfToken(t.Context(), raw, at.In(elsewhere)); err != nil || got.UsedToday != want {
			t.Errorf("%v: %d bytes, %v; want %d", at, got.UsedToday, err, want)
		}
	}
	if err := s.AddUsage(t.Context(), store.Integration{OrganizationID: org, ID: uuid.NewString()}, start, 1); err != nil {
		t.Errorf("an integration that is gone: %v", err)
	}
}

func TestACrashWhileProcessingLosesNothing(t *testing.T) {
	t.Parallel()
	s, _ := setup(t)
	insert(t, s, "first")
	insert(t, s, "second")
	func() {
		defer func() { _ = recover() }()
		_, _ = s.ProcessInbox(t.Context(), org, start, 10, func(e store.Event) store.Decision {
			if string(e.Payload) == "second" {
				panic("crash")
			}
			return toChat(e)
		})
	}()
	if left := claim(t, s, start); len(left) != 0 {
		t.Errorf("%d notifications of the broken transaction were kept", len(left))
	}
	if count, err := s.ProcessInbox(t.Context(), org, start, 10, toChat); err != nil || count != 2 {
		t.Errorf("processed %d, %v; want both events", count, err)
	}
}

func TestTwoEnginesDoNotShareAnIntegration(t *testing.T) {
	t.Parallel()
	s, _ := setup(t)
	insert(t, s, "one")
	count, err := s.ProcessInbox(t.Context(), org, start, 10, func(e store.Event) store.Decision {
		other, err := s.ProcessInbox(t.Context(), org, start, 10, toChat)
		if err != nil || other != 0 {
			t.Errorf("the second engine processed %d, %v; want 0", other, err)
		}
		return toChat(e)
	})
	if err != nil || count != 1 {
		t.Errorf("processed %d, %v; want 1", count, err)
	}
}

func TestConcurrentNotifiersNeverClaimTheSameRow(t *testing.T) {
	t.Parallel()
	s, _ := setup(t)
	for i := range 60 {
		insert(t, s, fmt.Sprint(i))
	}
	toTen := func(e store.Event) store.Decision {
		d := toChat(e)
		d.Recipient = string(e.Payload[len(e.Payload)-1:])
		return d
	}
	if _, err := s.ProcessInbox(t.Context(), org, start, 100, toTen); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	seen := map[string]int{}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for {
				claimed, err := s.ClaimNotifications(t.Context(), org, "telegram", start, time.Minute, 7)
				if err != nil {
					t.Error(err)
				}
				mu.Lock()
				if len(claimed) == 0 && (len(seen) == 60 || t.Failed() || t.Context().Err() != nil) {
					mu.Unlock()
					return
				}
				for _, n := range claimed {
					seen[n.ID]++
				}
				mu.Unlock()
				release(t, s, start, store.Release{}, claimed...)
			}
		})
	}
	wg.Wait()
	for id, times := range seen {
		if times != 1 {
			t.Errorf("%s was claimed %d times", id, times)
		}
	}
	if len(seen) != 60 {
		t.Errorf("%d rows claimed, want 60", len(seen))
	}
}

func TestAnExpiredLeaseIsTakenOver(t *testing.T) {
	t.Parallel()
	s, _ := setup(t)
	insert(t, s, "x")
	if _, err := s.ProcessInbox(t.Context(), org, start, 1, toChat); err != nil {
		t.Fatal(err)
	}
	first := claim(t, s, start)
	if len(first) != 1 || first[0].Attempt != 1 || first[0].Message != "x" || first[0].Recipient != "42" {
		t.Fatalf("claimed %+v", first)
	}
	if early := claim(t, s, start.Add(59*time.Second)); len(early) != 0 {
		t.Fatal("claimed again before the lease ended")
	}
	second := claim(t, s, start.Add(time.Minute))
	if len(second) != 1 || second[0].Attempt != 2 || !second[0].TakenOver || first[0].TakenOver {
		t.Fatalf("claimed %+v, want the second attempt", second)
	}
	// The first process wakes up and must not overwrite the second.
	if err := s.MarkFailed(t.Context(), org, first[0], start, "late"); !errors.Is(err, store.ErrLeaseLost) {
		t.Errorf("error = %v, want ErrLeaseLost", err)
	}
	if _, err := s.MarkSent(t.Context(), org, second[0], start, "7"); err != nil {
		t.Error(err)
	}
	if left := claim(t, s, start.Add(time.Hour)); len(left) != 0 {
		t.Error("a sent notification was claimed again")
	}
}

func TestRetryAndFailure(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	insert(t, s, "x")
	if _, err := s.ProcessInbox(t.Context(), org, start, 1, toChat); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkRetry(t.Context(), org, claim(t, s, start)[0], start.Add(30*time.Second), "busy"); err != nil {
		t.Fatal(err)
	}
	if early := claim(t, s, start.Add(29*time.Second)); len(early) != 0 {
		t.Fatal("tried again too early")
	}
	due := claim(t, s, start.Add(30*time.Second))
	if len(due) != 1 || due[0].Attempt != 2 || due[0].TakenOver {
		t.Fatal("not tried again")
	}
	if err := s.MarkFailed(t.Context(), org, due[0], start.Add(31*time.Second), "blocked"); err != nil {
		t.Fatal(err)
	}
	var status, reason string
	if err := pool.QueryRow(t.Context(), "SELECT status, last_error FROM notification").Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || reason != "blocked" || len(claim(t, s, start.Add(time.Hour))) != 0 {
		t.Errorf("status %s, reason %s", status, reason)
	}
}

func TestOnce(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	s := store.New(pool)
	ctx, now := t.Context(), time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	if err := s.EnsureDefault(ctx, "generic", now); err != nil {
		t.Fatal(err)
	}
	request := store.IdempotentRequest{OrganizationID: org, UserID: org, Key: "k"}
	never := func(*store.Store) ([]byte, error) { t.Error("the request ran again"); return nil, nil }

	broken := errors.New("broken")
	if _, err := s.Once(ctx, request, now, func(tx *store.Store) ([]byte, error) {
		if _, err := tx.CreateTeam(ctx, org, "Core", now); err != nil {
			t.Error(err)
		}
		return nil, broken
	}); !errors.Is(err, broken) {
		t.Errorf("a failed request: %v", err)
	}

	// The team of the failed request must be gone, or the name is taken.
	if _, err := s.Once(ctx, request, now, func(tx *store.Store) ([]byte, error) {
		if _, err := tx.CreateTeam(ctx, org, "Core", now); err != nil {
			t.Error(err)
		}
		if _, err := s.Once(ctx, request, now, never); !errors.Is(err, store.ErrKeyInUse) {
			t.Errorf("a repeat during the request: %v", err)
		}
		return []byte(`{"a": 1}`), nil
	}); err != nil {
		t.Fatal(err)
	}
	if answer, err := s.Once(ctx, request, now, never); err != nil || string(answer) != `{"a": 1}` {
		t.Errorf("a repeat: %s, %v", answer, err)
	}
	other := request
	other.Hash[0] = 1
	if _, err := s.Once(ctx, other, now, never); !errors.Is(err, store.ErrKeyReused) {
		t.Errorf("another request with the key: %v", err)
	}

	// A later request with a key removes the expired ones.
	other.Key = "k2"
	if _, err := s.Once(ctx, other, now.Add(25*time.Hour), func(*store.Store) ([]byte, error) { return []byte("{}"), nil }); err != nil {
		t.Fatal(err)
	}
	var keys string
	if err := pool.QueryRow(ctx, "SELECT string_agg(key, ',') FROM idempotency_key").Scan(&keys); err != nil || keys != "k2" {
		t.Errorf("keys left: %q, %v", keys, err)
	}
}
