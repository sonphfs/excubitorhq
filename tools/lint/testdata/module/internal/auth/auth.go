// SPDX-License-Identifier: Apache-2.0

// Package auth knows no edge.
package auth

import (
	_ "github.com/sonphfs/excubitorhq/internal/apiclient" // want depguard
	_ "github.com/sonphfs/excubitorhq/internal/store"
)
