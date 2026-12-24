// SPDX-License-Identifier: Apache-2.0

// Package store may import pgx, but no edge.
package store

import (
	_ "github.com/jackc/pgx/v5"

	_ "github.com/sonphfs/excubitorhq/internal/httpapi" // want depguard
)
