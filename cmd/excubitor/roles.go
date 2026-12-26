// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"sync"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/app/engine"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/app/notifier"
	"github.com/sonphfs/excubitorhq/internal/chat"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/httpapi"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/email"
	"github.com/sonphfs/excubitorhq/internal/notify/slack"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/store"
	"github.com/sonphfs/excubitorhq/migrations"
)

// clockInterval is how often a role without a loop of its own compares its
// clock with PostgreSQL.
// It is also how fast /readyz notices that ingest has lost the database.
const clockInterval = 5 * time.Second

// usageInterval is how often the role ingest saves what integrations have
// used of their quota.
const usageInterval = time.Second

// role returns the work of one role. It opens its own connections each time
// it starts, so a database that is down at first only delays it.
func role(name app.Role, c config.Config, upgrade *autoMigrate, status *app.Status, metrics *obs.Metrics, logger, audit *slog.Logger) app.RunFunc {
	door := doorOf(name, c, metrics, logger)
	return func(ctx context.Context) error {
		if door != nil {
			if err := door.Open(ctx); err != nil {
				return err
			}
		}
		ctx, cancel := context.WithCancel(ctx) // ends db.Hints when the role fails
		defer cancel()
		if c.AutoMigrate {
			if err := upgrade.run(ctx); err != nil {
				return fmt.Errorf("upgrade the schema: %w", err)
			}
		}
		options := poolOptions(name, c)
		options.Acquired = metrics.PoolAcquire(string(name))
		pool, err := db.Open(ctx, c.DatabaseURL, options)
		if err != nil {
			return err
		}
		defer pool.Close()
		defer metrics.WatchPool(string(name), func() (idle, inUse int32) {
			stat := pool.Stat()
			return stat.IdleConns(), stat.AcquiredConns()
		})()
		switch err := db.CheckSchema(ctx, pool, migrations.FS); {
		case errors.Is(err, db.ErrSchemaOld):
			return app.Fatal(fmt.Errorf("%w. Run \"excubitor migrate\"", err))
		case errors.Is(err, db.ErrSchemaNew):
			return app.Fatal(fmt.Errorf("%w. Install a newer release", err))
		case err != nil:
			return err
		}
		dbClock, err := clock.New(ctx, db.TimeSource(pool))
		if err != nil {
			return fmt.Errorf("read the time of the database: %w", err)
		}
		s := store.New(pool)
		err = s.CheckKeys(ctx, c.MasterKeys, store.Default.OrganizationID, dbClock.Now())
		if errors.Is(err, store.ErrMasterKey) {
			return app.Fatal(fmt.Errorf("%w. Put it into %s, or into %s while you change the key", err, config.MasterKey, config.OtherMasterKeys))
		}
		if err != nil {
			return err
		}
		hints := func(channel string) <-chan struct{} {
			if c.DatabasePollOnly {
				return nil
			}
			return db.Hints(ctx, pool, dbClock, logger.With("component", "hints"), channel)
		}

		switch name {
		case app.Ingest:
			// An event of a day without a partition cannot be stored.
			if err := db.EnsurePartitions(ctx, pool, dbClock.Now()); err != nil {
				return err
			}
			if err := s.EnsureDefault(ctx, c.IngestSourceType, dbClock.Now()); err != nil {
				return err
			}
			if err := s.SetDefaultToken(ctx, c.IngestToken, dbClock.Now()); err != nil {
				return fmt.Errorf("store the hash of the ingest token: %w", err)
			}
			return serveIngest(ctx, door, c, s, dbClock, status, metrics.Ingest(), logger.With("component", "ingest"))
		case app.API:
			api := httpapi.Config{Store: s, Clock: dbClock, Logger: logger.With("component", "api"), Audit: audit, Authenticate: httpapi.Authenticate(s, dbClock), Proxies: c.TrustedProxies}
			bot := chat.Bot{OrganizationID: store.Default.OrganizationID, Clock: dbClock, Logger: logger.With("component", "chat"), Refused: metrics.ChatRefusals()}
			mux := http.NewServeMux()
			work := []app.RunFunc{func(ctx context.Context) error {
				return serveAPI(ctx, door, mux, dbClock, status, api.Logger)
			}}
			if c.TelegramBotToken == "" && c.SlackBotToken == "" {
				api.Logger.Warn("nobody can link a chat account: neither " + config.TelegramBotToken + " nor " + config.SlackBotToken + " is set")
			}
			if c.TelegramBotToken != "" {
				channel := telegram.New(c.TelegramAPI, c.TelegramBotToken, c.Outbound)
				api.Telegram = channel
				work = append(work, telegramUpdates(c, channel, s, bot, metrics, mux))
			}
			if c.SlackBotToken != "" {
				api.Slack = true
				receiver := &chat.Slack{
					API: slack.New(c.SlackAPI, c.SlackBotToken, c.SlackAppToken, c.Outbound),
					Bot: bot, Store: s, Clock: dbClock, Logger: bot.Logger, SigningSecret: c.SlackSecret,
				}
				if c.SlackAppToken != "" {
					receiver.Connected = metrics.SlackConnected()
					work = append(work, receiver.Run)
				} else {
					mux.Handle("POST "+chat.SlackPath, receiver)
				}
			}
			mux.Handle("/", httpapi.New(api))
			return app.Together(ctx, work...)
		case app.Engine:
			defer watchQueue(metrics, obs.Inbox, s.InboxBacklog, dbClock, logger.With("component", "inbox"))()
			defer watchQueue(metrics, obs.Timers, s.TimerBacklog, dbClock, logger.With("component", "timer"))()
			s.ReportCreated(func(channel string, count int) { metrics.Engine().NotificationsCreated(obs.Channel(channel), count) })
			channel, chatID := string(obs.ChannelTelegram), c.TelegramChatID
			if chatID == "" {
				channel, chatID = string(obs.ChannelSlack), c.SlackChannelID
			}
			return (&engine.Engine{
				Metrics: metrics.Engine(),
				Inbox:   s, Timers: s, Clock: dbClock, Logger: logger.With("component", "inbox"), Status: status, OrganizationID: store.Default.OrganizationID,
				Channel: channel, ChatID: chatID, EmailCopies: c.SMTP.Address != "", RecordShifts: s.RecordShifts, Hints: hints(db.InboxChannel),
				MaintainPartitions: func(ctx context.Context, now time.Time) error {
					state, err := db.MaintainPartitions(ctx, pool, now, c.EventRetention)
					reportPartitions(state, metrics, logger.With("component", "inbox"))
					return err
				},
			}).Run(ctx)
		case app.Notifier:
			defer watchQueue(metrics, obs.Outbox, s.OutboxBacklog, dbClock, logger.With("component", "outbox"))()
			// observed counts the requests of a channel, without the wait for its limit.
			observed := func(name obs.Channel, channel notify.Channel) notify.Channel {
				return notify.Observed(channel, dbClock, func(o notify.Outcome, took time.Duration) {
					metrics.Notifier().Sent(name, obs.SendResult(o), took)
				})
			}
			// guarded leaves a provider alone that fails again and again.
			guarded := func(name obs.Channel, channel notify.Channel) notify.Channel {
				log := logger.With("component", "channel", "channel", string(name))
				return notify.Guarded(channel, dbClock, func(open bool, reason string) {
					metrics.Notifier().CircuitOpen(name, open)
					if open {
						log.Error("the provider fails, its messages are held back", "error", reason)
					} else {
						log.Info("the provider works again")
					}
				})
			}
			// People may still have accounts on a channel that was taken away.
			channels, paces := map[string]notify.Channel{"telegram": nil, "slack": nil, "email": nil}, map[string]func(string) notify.Pace{}
			if c.TelegramBotToken != "" {
				channels["telegram"] = guarded(obs.ChannelTelegram, notify.Limited(observed(obs.ChannelTelegram, telegram.New(c.TelegramAPI, c.TelegramBotToken, c.Outbound)), dbClock, telegram.Limit))
				paces["telegram"] = telegram.Pace
			}
			if c.SlackBotToken != "" {
				channels["slack"] = guarded(obs.ChannelSlack, notify.Limited(observed(obs.ChannelSlack, slack.New(c.SlackAPI, c.SlackBotToken, "", c.Outbound)), dbClock, slack.Limit))
				paces["slack"] = slack.Pace
			}
			if c.SMTP.Address != "" {
				channels["email"] = guarded(obs.ChannelEmail, observed(obs.ChannelEmail, email.New(c.SMTP, dbClock)))
			}
			return (&notifier.Notifier{
				Metrics: metrics.Notifier(),
				Outbox:  s, Clock: dbClock, Logger: logger.With("component", "notifier"), Status: status, OrganizationID: store.Default.OrganizationID,
				Channels: channels,
				Paces:    paces,
				Hints:    hints(db.OutboxChannel),
			}).Run(ctx)
		default:
			return fmt.Errorf("the role %s has no work", name)
		}
	}
}

// telegramUpdates returns the work of reading what people do in Telegram. With
// a webhook it also adds that to mux.
func telegramUpdates(c config.Config, channel *telegram.Channel, s *store.Store, bot chat.Bot, metrics *obs.Metrics, mux *http.ServeMux) app.RunFunc {
	id, handle := telegram.BotID(c.TelegramBotToken), chat.ForTelegram(bot, channel)
	if c.WebhookURL == "" {
		return (&chat.Poller{
			Source: channel, Store: s, Clock: bot.Clock, Logger: bot.Logger, OrganizationID: bot.OrganizationID, BotID: id, Handle: handle,
			Held: metrics.ChatLease(),
		}).Run
	}
	webhook := &chat.Webhook{
		Bot: channel, Address: c.WebhookURL, Secret: c.WebhookSecret, Store: s, Clock: bot.Clock, Logger: bot.Logger,
		OrganizationID: bot.OrganizationID, BotID: id, Handle: handle,
	}
	mux.Handle("POST "+chat.WebhookPath, webhook)
	return webhook.Run
}

// watchQueue lets each scrape of the metrics read a queue until stop is
// called.
func watchQueue(metrics *obs.Metrics, q obs.Queue, read func(ctx context.Context, organizationID string, now time.Time) (store.Backlog, error), dbClock clock.Clock, logger *slog.Logger) (stop func()) {
	return metrics.WatchQueue(q, func(ctx context.Context) (obs.Backlog, error) {
		backlog, err := read(ctx, store.Default.OrganizationID, dbClock.Now())
		if err != nil {
			logger.Warn("the queue is missing in the metrics", "error", err.Error())
		}
		return obs.Backlog(backlog), err
	})
}

func reportPartitions(state *db.Partitions, metrics *obs.Metrics, logger *slog.Logger) {
	if state == nil {
		return // unknown; the metrics keep what was true last
	}
	metrics.SetPartitions(state.TomorrowMissing, len(state.Overdue))
	if len(state.Dropped) > 0 {
		logger.Info("old events deleted", "partitions", state.Dropped)
	}
	if len(state.Overdue) > 0 {
		logger.Warn("old events not deleted", "partitions", state.Overdue)
	}
}

// doorOf returns the listener of a role that has one, or nil.
func doorOf(name app.Role, c config.Config, metrics *obs.Metrics, logger *slog.Logger) *app.Door {
	switch name {
	case app.Ingest:
		logger = logger.With("component", "ingest")
		mux := http.NewServeMux()
		mux.Handle(ingest.Path, &ingest.Handler{Tokens: ingest.NoDatabase, Clock: clock.NewSystem(), Logger: logger, MaxBody: c.IngestMaxBody, Metrics: metrics.Ingest()})
		return &app.Door{Address: c.ListenAddress, Closed: mux, Opened: func(address string) { logger.Info("listening", "address", address) }}
	case app.API:
		logger = logger.With("component", "api")
		return &app.Door{Address: c.APIAddress, Closed: httpapi.Unavailable, Opened: func(address string) { logger.Info("API listening", "address", address) }}
	default:
		return nil
	}
}

func serveIngest(ctx context.Context, door *app.Door, c config.Config, s *store.Store, dbClock clock.Clock, status *app.Status, metrics *obs.IngestMetrics, logger *slog.Logger) error {
	mux := http.NewServeMux()
	events := ingest.NewBatcher(s)
	events.Metrics = metrics
	limits := ingest.NewLimits(c.IngestRate, c.IngestDailyBytes, c.TrustedProxies, logger)
	mux.Handle(ingest.Path, &ingest.Handler{Tokens: s, Events: events, Clock: dbClock, Logger: logger, MaxBody: c.IngestMaxBody, Limits: limits, Metrics: metrics})
	door.Answer(mux)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var running sync.WaitGroup
	// Open requests outlive ctx, and they wait for the batcher.
	writing, stopWriting := context.WithCancel(context.WithoutCancel(ctx))
	defer stopWriting()
	running.Go(func() { events.Run(writing) })
	running.Go(func() {
		_ = app.Loop(ctx, dbClock, usageInterval, nil, logger, status, func(ctx context.Context, _ time.Time) error { return limits.Save(ctx, s) })
	})
	err := door.Wait(ctx)
	cancel()
	stopWriting()
	running.Wait()
	saving, stopSaving := context.WithTimeout(context.WithoutCancel(ctx), usageInterval)
	defer stopSaving()
	if err := limits.Save(saving, s); err != nil {
		logger.Warn("the last second is missing in the quota of the integrations", "error", err.Error())
	}
	return err
}

// serveAPI has a listener of its own, so that an operator can keep the API on
// a private network while alert sources reach the ingest endpoints.
func serveAPI(ctx context.Context, door *app.Door, handler http.Handler, dbClock clock.Clock, status *app.Status, logger *slog.Logger) error {
	door.Answer(handler)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var running sync.WaitGroup
	running.Go(func() {
		_ = app.Loop(ctx, dbClock, clockInterval, nil, logger, status, func(context.Context, time.Time) error { return nil })
	})
	err := door.Wait(ctx)
	cancel()
	running.Wait()
	return err
}

// startInternal serves what only the operator may see, on its own listener
// (docs/observability.md). It runs until stop is called, not until ctx ends.
func startInternal(ctx context.Context, address string, health *app.Health, metrics *obs.Metrics, logger *slog.Logger) (stop func(), err error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health.Live)
	mux.HandleFunc("GET /readyz", health.Ready)
	mux.Handle("GET /metrics", metrics.Handler())
	// The package also adds these to http.DefaultServeMux, which no listener
	// of this program uses.
	mux.HandleFunc("GET /debug/pprof/", pprof.Index)
	mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
	logger.Info("internal listener ready", "address", listener.Addr().String())

	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := app.ServeHTTP(ctx, listener, mux); ctx.Err() == nil {
			logger.Error("internal listener failed", "error", err.Error())
		}
	}()
	return func() { cancel(); <-done }, nil
}
