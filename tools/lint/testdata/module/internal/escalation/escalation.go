// SPDX-License-Identifier: Apache-2.0

// Package escalation is pure core on the hot path.
package escalation

import (
	_ "github.com/sonphfs/excubitorhq/internal/incident" // want depguard
	_ "github.com/sonphfs/excubitorhq/internal/schedule"
)
