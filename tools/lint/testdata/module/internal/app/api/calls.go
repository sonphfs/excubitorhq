// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
)

var (
	// AC-N14-04.
	_ = http.DefaultClient // want forbidigo
	_ = http.DefaultTransport // want forbidigo
	_ = http.Get // want forbidigo
	_ = http.PostForm // want forbidigo
)
