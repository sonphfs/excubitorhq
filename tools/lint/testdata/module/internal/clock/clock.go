// SPDX-License-Identifier: Apache-2.0

// Package clock may use the real time.
package clock

import (
	"time"
)

// Now is allowed here.
func Now() time.Time { return time.Now() }
