// SPDX-License-Identifier: Apache-2.0

// Package engine is on the hot path.
package engine

import (
	_ "github.com/prometheus/client_golang/prometheus" // want depguard
	_ "github.com/sonphfs/excubitorhq/internal/incident" // want depguard
	_ "github.com/sonphfs/excubitorhq/internal/store"
)
