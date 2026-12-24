// SPDX-License-Identifier: Apache-2.0

// Package migrations embeds the goose SQL files of the database schema, so
// that the binary carries them (ADR-0031).
package migrations

import "embed"

// FS holds the SQL files.
//
//go:embed *.sql
var FS embed.FS
