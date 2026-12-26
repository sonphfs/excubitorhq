// SPDX-License-Identifier: Apache-2.0

package main

import (
	"time"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
)

// budget is what one role may take from PostgreSQL. A role that is slow uses
// up its own connections and nobody else's (ADR-0002, ADR-0011).
type budget struct {
	pool             int32 // most connections of the pool
	listen           int32 // connections outside the pool, for LISTEN
	statementTimeout time.Duration
}

// mainRole is what every process does, whatever its roles are.
const mainRole app.Role = "main"

// budgets add up to 25 connections for a process with all roles. The table
// in docs/running.md shows the same numbers. They are not measured yet.
var budgets = map[app.Role]budget{
	// A source gives up after a while, so ingest rather answers 503 early.
	app.Ingest:   {pool: 8, statementTimeout: 5 * time.Second},
	app.Engine:   {pool: 5, listen: 1, statementTimeout: 10 * time.Second},
	app.Notifier: {pool: 3, listen: 1, statementTimeout: 5 * time.Second},
	app.API:      {pool: 6, statementTimeout: 10 * time.Second},
	mainRole:     {pool: 1, statementTimeout: 4 * time.Second}, // the watch of the database
}

// transactionPause bounds how long a replica that hangs keeps the timers, the
// messages and the locks of its open transactions from the others.
const transactionPause = 5 * time.Second

func poolOptions(name app.Role, c config.Config) db.Options {
	b := budgets[name]
	return db.Options{
		Name: string(name), MaxConns: b.pool, StatementTimeout: b.statementTimeout, TransactionPause: transactionPause, PollOnly: c.DatabasePollOnly,
	}
}
