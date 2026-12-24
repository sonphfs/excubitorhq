// SPDX-License-Identifier: Apache-2.0

// Package telegram is an adapter.
package telegram

import (
	_ "github.com/sonphfs/excubitorhq/internal/chat" // want depguard
	_ "github.com/sonphfs/excubitorhq/internal/escalation" // want depguard
	_ "github.com/sonphfs/excubitorhq/internal/store" // want depguard
)
