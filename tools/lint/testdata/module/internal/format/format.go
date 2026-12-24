// SPDX-License-Identifier: Apache-2.0

// Package format breaks the format on purpose.
package format

func unformatted() {

	println() // want-file gofumpt
}

var _ = unformatted
