// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
)

// fields collects what is wrong with the fields of a body. The generated
// code checks the JSON types only.
type fields []gen.FieldError

func (f *fields) add(pointer, detail string) {
	*f = append(*f, gen.FieldError{Pointer: pointer, Detail: detail})
}

// text checks a text for people that must not be blank.
func (f *fields) text(pointer, value string, limit int) {
	switch {
	case strings.TrimSpace(value) == "":
		f.add(pointer, "must not be empty")
	case utf8.RuneCountInString(value) > limit:
		f.add(pointer, fmt.Sprintf("must have at most %d characters", limit))
	case !printable(value):
		f.add(pointer, "must not contain control characters")
	}
}

// problem returns the answer that lists every invalid field, or nil.
func (f *fields) problem(ctx context.Context) error {
	if len(*f) == 0 {
		return nil
	}
	return newProblem(ctx, http.StatusUnprocessableEntity, "invalid_field", "A field is not valid.", *f...)
}

// printable reports whether text has no control characters. PostgreSQL
// refuses one of them, the zero byte.
func printable(text string) bool { return !strings.ContainsFunc(text, unicode.IsControl) }

// set changes a field if the request has a value for it.
func set[T any](field, value *T) {
	if value != nil {
		*field = *value
	}
}
