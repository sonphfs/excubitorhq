// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
)

// The limits of a page (api/openapi.yaml).
const (
	defaultLimit = 50
	maxLimit     = 200
)

// position is what a cursor holds: the sort key of the last item of a page.
type position struct {
	After string `json:"after"`
}

func (p position) cursor() *string {
	text, _ := json.Marshal(p) // a string always has a JSON form
	cursor := base64.RawURLEncoding.EncodeToString(text)
	return &cursor
}

// readPage checks the parameters that every list has.
func readPage(ctx context.Context, cursor *string, limit *int32) (position, int32, error) {
	size := int32(defaultLimit)
	if limit != nil {
		size = *limit
	}
	if size < 1 || size > maxLimit {
		return position{}, 0, newProblem(ctx, http.StatusBadRequest, "malformed_request", "The parameter limit must be between 1 and 200.")
	}
	var start position
	if cursor == nil {
		return start, size, nil
	}
	text, err := base64.RawURLEncoding.DecodeString(*cursor)
	if err == nil {
		err = json.Unmarshal(text, &start)
	}
	if err != nil || !printable(start.After) {
		return position{}, 0, newProblem(ctx, http.StatusBadRequest, "malformed_request", "The parameter cursor is not one that this API returned.")
	}
	return start, size, nil
}
