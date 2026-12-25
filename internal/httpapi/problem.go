// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
)

// problem is an RFC 9457 answer. A handler returns it as its error.
type problem struct {
	gen.Problem
	retryAfter time.Duration // for the header Retry-After; 0 for none
}

func (p *problem) Error() string { return p.Title }

// newProblem returns the answer for status. Detail is shown to the caller,
// so it must hold nothing internal.
func newProblem(ctx context.Context, status int32, code, detail string, fields ...gen.FieldError) *problem {
	p := &problem{Problem: gen.Problem{Type: "about:blank", Title: http.StatusText(int(status)), Status: status, Code: &code, Detail: &detail}}
	if id := requestID(ctx); id != "" {
		p.RequestId = &id
	}
	if len(fields) > 0 {
		p.Errors = &fields
	}
	return p
}

func write(w http.ResponseWriter, p *problem) {
	w.Header().Set("Content-Type", "application/problem+json")
	if p.Status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	if p.retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(p.retryAfter.Seconds()))))
	}
	w.WriteHeader(int(p.Status))
	_ = json.NewEncoder(w).Encode(p.Problem) // the caller may have gone away
}
