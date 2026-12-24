// SPDX-License-Identifier: Apache-2.0

// Package api is off the hot path but uses neither pgx nor River.
package api

import (
	_ "github.com/jackc/pgx/v5" // want depguard
	_ "github.com/riverqueue/river" // want depguard

	_ "github.com/sonphfs/excubitorhq/internal/incident"
)
