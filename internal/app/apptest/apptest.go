// SPDX-License-Identifier: Apache-2.0

// Package apptest runs several replicas of the server inside one test. They
// share a real database and a fake clock, so a test decides when time passes
// (backlog task EXC-118).
package apptest

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/engine"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/app/notifier"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// Start is the time that the clock of a new cluster shows.
var Start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

// loopsBesideChannels is the number of loops of a replica that wait on the
// clock between two ticks: the inbox and the timers of the engine, and the
// edits of the notifier. The notifier has one more for each channel.
const loopsBesideChannels = 3

// ChatID receives every alert of a cluster.
const ChatID = "42"

// Cluster is a set of replicas on one database.
type Cluster struct {
	Clock    *clock.Fake
	Store    *store.Store
	Replicas []*Replica

	// StepWait is the wait of each step of Escalate, a minute at first.
	StepWait time.Duration

	// Link is between the replicas and the database, if they are ThroughLink.
	Link *dbtest.Link

	begin    func(t testing.TB, name string) *Replica
	pace     atomic.Pointer[notify.Pace]
	channels map[string]notify.Channel
	statuses func(ctx context.Context) (string, error)
	count    func(t testing.TB, sql string) int
	text     func(t testing.TB, sql string) string
	exec     func(t testing.TB, sql string, args ...any)
}

// Replica runs the roles ingest, without its HTTP server, engine and
// notifier on its own connections.
type Replica struct {
	// Channel receives what this replica sends.
	Channel *notifytest.Channel
	// Email receives the copies for people with an address, see AddEmail.
	Email *notifytest.Channel

	events    *ingest.Batcher
	stop      func()
	loseStore func()
	stopped   bool
	loops     int // that wait on the clock between two ticks
}

// Stop ends the replica the way SIGTERM does and waits for it.
func (r *Replica) Stop() {
	r.stop()
	r.stopped = true
}

// Kill ends the replica the way SIGKILL does: from now on nothing it does
// reaches the database. A send that the test holds goes on until release,
// and its result is lost, as if the provider had answered a dead process.
// Call it while the cluster is at rest. Pass nil if nothing is held.
func (r *Replica) Kill(release func()) {
	r.loseStore()
	if release != nil {
		release()
	}
	r.Stop()
}

// Alert stores an alert through the role ingest of this replica. It returns
// when the source would get its 202, and may run at the same time as others.
func (r *Replica) Alert(ctx context.Context, title string, at time.Time) error {
	_, err := r.events.Insert(ctx, store.Default.OrganizationID, newEvent(title, at))
	return err
}

func newEvent(title string, at time.Time) store.NewEvent {
	return store.NewEvent{IntegrationID: store.Default.ID, ReceivedAt: at, ContentType: "application/json", Payload: fmt.Appendf(nil, `{"title":%q}`, title)}
}

// Connection says how the replicas of a cluster reach the database.
type Connection int

// The ways to reach it.
const (
	Polling          Connection = iota // directly, but without hints: only Tick starts work
	WithHints                          // directly, as the server does by default
	ThroughPgBouncer                   // with PollOnly; needs dbtest.PgBouncerVariable
	ThroughLink                        // as Polling, over Cluster.Link, which can be cut
)

// NewWithChannels starts one replica that sends through these channels, by
// type, and not through Replica.Channel.
func NewWithChannels(t testing.TB, channels map[string]notify.Channel) *Cluster {
	t.Helper()
	return start(t, 1, Polling, channels)
}

// New starts count replicas that work only when the test calls Tick. They
// stop at the end of the test.
func New(t testing.TB, count int) *Cluster {
	t.Helper()
	if dbtest.AllThroughPgBouncer() {
		return NewConnected(t, count, ThroughPgBouncer)
	}
	return NewConnected(t, count, Polling)
}

// NewConnected is New with a choice of the connection.
func NewConnected(t testing.TB, count int, connection Connection) *Cluster {
	t.Helper()
	return start(t, count, connection, nil)
}

func start(t testing.TB, count int, connection Connection, channels map[string]notify.Channel) *Cluster {
	t.Helper()
	databaseURL := dbtest.New(t)
	replicaURL := databaseURL
	if connection == ThroughPgBouncer {
		replicaURL = dbtest.ThroughPgBouncer(t, databaseURL)
	}
	var link *dbtest.Link
	if connection == ThroughLink {
		link, replicaURL = dbtest.NewLink(t, databaseURL)
	}
	pool := dbtest.Open(t, databaseURL)
	c := &Cluster{Clock: clock.NewFake(Start), Store: store.New(pool), StepWait: time.Minute, Link: link, channels: channels}
	c.begin = func(t testing.TB, name string) *Replica { return c.start(t, name, replicaURL, connection) }
	c.statuses = func(ctx context.Context) (counts string, err error) {
		err = pool.QueryRow(ctx, `SELECT coalesce(string_agg(status || ' ' || n, ', ' ORDER BY status), '')
			FROM (SELECT status, count(*) AS n FROM notification GROUP BY status) AS s`).Scan(&counts)
		return counts, err
	}
	read := func(t testing.TB, sql string, value any) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), sql).Scan(value); err != nil {
			t.Fatal(err)
		}
	}
	c.count = func(t testing.TB, sql string) (n int) { t.Helper(); read(t, sql, &n); return n }
	c.text = func(t testing.TB, sql string) (s string) { t.Helper(); read(t, sql, &s); return s }
	c.exec = func(t testing.TB, sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.EnsurePartitions(t.Context(), pool, Start); err != nil {
		t.Fatal(err)
	}
	if err := c.Store.EnsureDefault(t.Context(), "generic", Start); err != nil {
		t.Fatal(err)
	}
	for range count {
		c.AddReplica(t)
	}
	c.Settle(t)
	return c
}

// AddReplica starts one more replica, for example in place of a stopped one.
func (c *Cluster) AddReplica(t testing.TB) *Replica {
	t.Helper()
	r := c.begin(t, fmt.Sprint("replica-", len(c.Replicas)+1))
	c.Replicas = append(c.Replicas, r)
	return r
}

func (c *Cluster) start(t testing.TB, name, databaseURL string, connection Connection) *Replica {
	t.Helper()
	pool, err := db.Open(t.Context(), databaseURL, db.Options{
		Name: name, MaxConns: 4, StatementTimeout: 30 * time.Second, PollOnly: connection == ThroughPgBouncer,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	s := store.New(pool)
	r := &Replica{Channel: notifytest.New(c.Clock), Email: notifytest.New(c.Clock), events: ingest.NewBatcher(s), loseStore: pool.Close}
	logger := slog.New(slog.NewTextHandler(t.Output(), nil)).With("replica", name)
	hints := func(channel string) <-chan struct{} {
		if connection != WithHints {
			return nil
		}
		return db.Hints(ctx, pool, c.Clock, logger, channel)
	}
	channels := c.channels
	if channels == nil {
		channels = map[string]notify.Channel{"telegram": r.Channel, "email": r.Email}
	}
	guarded := make(map[string]notify.Channel, len(channels))
	for name, channel := range channels {
		guarded[name] = notify.Guarded(channel, c.Clock, func(bool, string) {})
	}
	r.loops = loopsBesideChannels + len(guarded)
	roles := []func(context.Context) error{
		(&engine.Engine{
			Inbox: s, Timers: s, Clock: c.Clock, Logger: logger, OrganizationID: store.Default.OrganizationID, ChatID: ChatID, EmailCopies: true, Hints: hints(db.InboxChannel),
			MaintainPartitions: func(ctx context.Context, now time.Time) error {
				_, err := db.MaintainPartitions(ctx, pool, now, 90)
				return err
			},
			RecordShifts: s.RecordShifts,
		}).Run,
		(&notifier.Notifier{
			Outbox: s, Clock: c.Clock, Logger: logger, OrganizationID: store.Default.OrganizationID,
			Channels: guarded, Hints: hints(db.OutboxChannel),
			Paces: map[string]func(string) notify.Pace{"telegram": c.paceOf},
		}).Run,
	}

	var running sync.WaitGroup
	for _, run := range roles {
		running.Go(func() { _ = run(ctx) }) // always the error of ctx
	}
	running.Go(func() { r.events.Run(ctx) })
	r.stop = func() { cancel(); running.Wait() }
	t.Cleanup(r.stop)
	return r
}

// Escalate sends every alert through a policy with one step for each Telegram
// account, and returns the users in the same order. An account can come twice.
func (c *Cluster) Escalate(t testing.TB, repeat int, accounts ...string) []string {
	t.Helper()
	return c.EscalateOn(t, "telegram", repeat, accounts...)
}

// EscalateOn is Escalate for the accounts of another chat provider.
func (c *Cluster) EscalateOn(t testing.TB, provider string, repeat int, accounts ...string) []string {
	t.Helper()
	org := store.Default.OrganizationID
	team, err := c.Store.CreateTeam(t.Context(), org, "Core", Start)
	if err != nil {
		t.Fatal(err)
	}
	policy := store.Policy{TeamID: team.ID, Name: "Default", Policy: escalation.Policy{Repeat: repeat}}
	var users []string
	for i, account := range accounts {
		if earlier := slices.Index(accounts, account); earlier < i {
			users = append(users, users[earlier])
			continue
		}
		user, err := c.Store.CreateUser(t.Context(), org, store.User{Email: account, Name: account, Role: "user", TimeZone: "UTC"}, Start)
		if err != nil {
			t.Fatal(err)
		}
		c.addAccount(t, provider, user.ID, account)
		users = append(users, user.ID)
	}
	for _, user := range users {
		policy.Steps = append(policy.Steps, escalation.Step{Kind: escalation.User, TargetID: user, Wait: c.StepWait})
	}
	if policy, err = c.Store.CreatePolicy(t.Context(), org, policy, Start); err != nil {
		t.Fatal(err)
	}
	c.exec(t, "UPDATE integration SET escalation_policy_id = $1", policy.ID)
	return users
}

// AddEmail gives a user a verified address.
func (c *Cluster) AddEmail(t testing.TB, userID, address string) {
	t.Helper()
	c.exec(t, `INSERT INTO contact_method (organization_id, id, user_id, type, address, verified_at, created_at)
		VALUES ($1, gen_random_uuid(), $2, 'email', $3, $4, $4)`, store.Default.OrganizationID, userID, address, Start)
}

// AddAccount links another Telegram account of a user.
func (c *Cluster) AddAccount(t testing.TB, userID, account string) {
	t.Helper()
	c.addAccount(t, "telegram", userID, account)
}

func (c *Cluster) addAccount(t testing.TB, provider, userID, account string) {
	t.Helper()
	c.exec(t, `WITH i AS (
			INSERT INTO chat_identity (organization_id, id, user_id, provider, external_user_id, linked_at)
			VALUES ($1, gen_random_uuid(), $2, $5, $3, $4) RETURNING *)
		INSERT INTO contact_method (organization_id, id, user_id, type, chat_identity_id, verified_at, created_at)
		SELECT organization_id, id, user_id, provider, id, linked_at, linked_at FROM i`, store.Default.OrganizationID, userID, account, Start, provider)
}

// Alert stores an alert, as the role ingest does before it answers 202.
func (c *Cluster) Alert(t testing.TB, title string) {
	t.Helper()
	if _, err := c.Store.InsertEvents(t.Context(), store.Default.OrganizationID, []store.NewEvent{newEvent(title, c.Clock.Now())}); err != nil {
		t.Fatal(err)
	}
}

// SetPace limits the messages for each recipient, on all replicas. There is no
// limit without it.
func (c *Cluster) SetPace(p notify.Pace) { c.pace.Store(&p) }

func (c *Cluster) paceOf(string) notify.Pace {
	if p := c.pace.Load(); p != nil {
		return *p
	}
	return notify.Pace{}
}

// Tick lets d pass and waits until every loop has done its work. Loops that
// fall due run at the same time, as on separate machines.
func (c *Cluster) Tick(t testing.TB, d time.Duration) {
	t.Helper()
	c.Clock.Advance(d)
	c.Settle(t)
}

// Settle waits until every loop waits on the clock or hangs in a send that
// the test holds.
func (c *Cluster) Settle(t testing.TB) {
	t.Helper()
	// This catches a loop that hangs. It says nothing about speed: on a busy
	// machine 200 sends through PgBouncer have taken more than 20 seconds.
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	for {
		running, resting := 0, 0
		for _, r := range c.Replicas {
			if !r.stopped {
				running += r.loops
			}
			for _, channel := range []*notifytest.Channel{r.Channel, r.Email} {
				if channel.Held() > 0 {
					resting++
				}
			}
		}
		if resting+c.Clock.Waiting() >= running {
			return
		}
		if clock.NewSystem().Sleep(ctx, time.Millisecond) != nil {
			t.Fatal("the replicas do not come to rest")
		}
	}
}

// Statuses counts the notifications by status, for example "failed 1, sent 3".
func (c *Cluster) Statuses(t testing.TB) string {
	t.Helper()
	counts, err := c.statuses(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return counts
}

// Sent counts the sends of all replicas by the text of the message.
func (c *Cluster) Sent() map[string]int {
	count := map[string]int{}
	for _, r := range c.Replicas {
		for _, sent := range r.Channel.Sent() {
			count[sent.Content.Text()]++
		}
	}
	return count
}
