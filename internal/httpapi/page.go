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

func badCursor(ctx context.Context) error {
	return newProblem(ctx, http.StatusBadRequest, "malformed_request", "The parameter cursor is not one that this API returned.")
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
		return position{}, 0, badCursor(ctx)
	}
	return start, size, nil
}

// list answers a list request. Read returns up to limit rows after a sort
// key, and key returns that of a row.
func list[Row, Item any](ctx context.Context, cursor *string, limit *int32, convert func(Row) Item, read func(after string, limit int32) ([]Row, error), key func(Row) string) ([]Item, *string, error) {
	start, size, err := readPage(ctx, cursor, limit)
	if err != nil {
		return nil, nil, err
	}
	// One more than asked for shows whether there is another page.
	rows, err := read(start.After, size+1)
	if err != nil {
		return nil, nil, err
	}
	var next *string
	if len(rows) > int(size) {
		rows = rows[:size]
		next = position{After: key(rows[size-1])}.cursor()
	}
	items := make([]Item, len(rows)) // never nil, which would be null in JSON
	for i, row := range rows {
		items[i] = convert(row)
	}
	return items, next, nil
}

// result returns a function that turns what the store returns for one row
// into an answer.
func result[Row, Item any](ctx context.Context, convert func(Row) Item, asProblem func(context.Context, error) error) func(Row, error) (Item, error) {
	return func(row Row, err error) (Item, error) {
		if err != nil {
			var none Item
			return none, asProblem(ctx, err)
		}
		return convert(row), nil
	}
}
