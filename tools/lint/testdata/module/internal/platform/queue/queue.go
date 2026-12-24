// SPDX-License-Identifier: Apache-2.0

// Package queue may import River and pgx.
package queue

import (
	_ "github.com/jackc/pgx/v5"
	_ "github.com/riverqueue/river"
)
