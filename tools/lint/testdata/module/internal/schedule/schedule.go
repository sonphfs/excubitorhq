// SPDX-License-Identifier: Apache-2.0

// Package schedule is pure core.
package schedule

import (
	_ "net/http" // want depguard

	_ "github.com/jackc/pgx/v5" // want depguard

	_ "github.com/sonphfs/excubitorhq/internal/clock"
	_ "github.com/sonphfs/excubitorhq/internal/store" // want depguard
)
