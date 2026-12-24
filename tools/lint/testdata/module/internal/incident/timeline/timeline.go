// SPDX-License-Identifier: Apache-2.0

// Package timeline uses the real time.
package timeline

import (
	"math/rand"
	"time"
)

// Wrong takes the time from the system.
func Wrong() time.Time { return time.Now() } // want forbidigo

// Wait sleeps on the system clock.
func Wait() { time.Sleep(time.Second) } // want forbidigo

// Pick is not random enough for a secret.
func Pick() int { return rand.Int() } // want gosec
