// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// Status says whether one role is doing its work right now. The zero value
// and nil both mean that it is not.
type Status struct {
	ready   atomic.Bool
	changed func() // nil unless this is a part of another status
}

// Set records the state of the role. A nil Status ignores it.
func (s *Status) Set(ready bool) {
	if s != nil {
		s.ready.Store(ready)
		if s.changed != nil {
			s.changed()
		}
	}
}

// Split returns the status of each of several loops that do the work of the
// role together. The role is ready while all of them are.
func (s *Status) Split(count int) []*Status {
	var mu sync.Mutex
	parts := make([]*Status, count)
	for i := range parts {
		parts[i] = &Status{changed: func() {
			mu.Lock()
			defer mu.Unlock()
			s.Set(!slices.ContainsFunc(parts, func(part *Status) bool { return !part.ready.Load() }))
		}}
	}
	return parts
}

// Health collects the status of the roles of one process.
type Health struct{ roles map[Role]*Status }

// NewHealth returns a Health in which no role is ready yet.
func NewHealth(roles []Role) *Health {
	h := &Health{roles: map[Role]*Status{}}
	for _, role := range roles {
		h.roles[role] = &Status{}
	}
	return h
}

// Role returns the status of one role, or nil if it does not run here.
func (h *Health) Role(role Role) *Status { return h.roles[role] }

// Live answers GET /healthz: the process works. It stays 200 while the
// database is away, because a restart would not bring it back.
func (h *Health) Live(w http.ResponseWriter, _ *http.Request) {
	fmt.Fprintln(w, "ok")
}

// Ready answers GET /readyz: 200 when every role does its work, otherwise
// 503 and the names of those that do not.
func (h *Health) Ready(w http.ResponseWriter, _ *http.Request) {
	var missing []string
	for role, status := range h.roles {
		if !status.ready.Load() {
			missing = append(missing, string(role))
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprintf(w, "not ready: %s\n", strings.Join(missing, ", "))
		return
	}
	fmt.Fprintln(w, "ok")
}
