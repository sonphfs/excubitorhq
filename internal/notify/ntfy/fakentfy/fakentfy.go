// SPDX-License-Identifier: Apache-2.0

// Package fakentfy imitates the part of an ntfy server that takes messages,
// for tests. Its limits are the defaults of ntfy.
package fakentfy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Message is one that the server has accepted.
type Message struct {
	ID            string
	Authorization string `json:"-"`

	Topic    string   `json:"topic"`
	Title    string   `json:"title"`
	Message  string   `json:"message"`
	Priority int      `json:"priority"`
	Actions  []Action `json:"actions"`
	Sequence string   `json:"sequence_id"`
}

// Action is a button.
type Action struct {
	Action string `json:"action"`
	Label  string `json:"label"`
	URL    string `json:"url"`
}

// Shown is the text as a phone shows it.
func (m Message) Shown() string {
	if m.Title == "" {
		return m.Message
	}
	return m.Title + "\n" + m.Message
}

// Fault changes the answer to the next requests.
type Fault struct {
	Times      int // 0 means 1
	Status     int
	RetryAfter time.Duration
	NoAnswer   bool // the server takes the request and never answers
}

// Server is an http.Handler.
type Server struct {
	Token string // empty if everybody may publish

	mu       sync.Mutex
	messages []Message
	faults   []Fault
}

// Inject queues a fault.
func (s *Server) Inject(f Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for range max(f.Times, 1) {
		s.faults = append(s.faults, f)
	}
}

// Messages returns what was accepted, in that order.
func (s *Server) Messages() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Message(nil), s.messages...)
}

func (s *Server) next() (f Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.faults) > 0 {
		f, s.faults = s.faults[0], s.faults[1:]
	}
	return f
}

var topic = regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`)

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	refuse := func(status int, text string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"code": status * 100, "http": status, "error": text})
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return
	}
	if f := s.next(); f.NoAnswer {
		<-r.Context().Done()
		return
	} else if f.Status != 0 {
		if f.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(f.RetryAfter.Seconds())))
		}
		refuse(f.Status, strings.ToLower(http.StatusText(f.Status)))
		return
	}

	var m Message
	switch err := json.Unmarshal(body, &m); {
	case r.Method != http.MethodPost || r.URL.Path != "/":
		refuse(http.StatusNotFound, "page not found")
		return
	case s.Token != "" && r.Header.Get("Authorization") != "Bearer "+s.Token:
		refuse(http.StatusUnauthorized, "unauthorized")
		return
	case err != nil:
		refuse(http.StatusBadRequest, "invalid request: request body must be message JSON")
		return
	case !topic.MatchString(m.Topic):
		refuse(http.StatusBadRequest, "invalid request: topic invalid")
		return
	case len(m.Title) > 1024 || len(m.Message) > 4096:
		refuse(http.StatusRequestEntityTooLarge, "message too large") // or a file
		return
	case m.Priority < 0 || m.Priority > 5 || len(m.Actions) > 3:
		refuse(http.StatusBadRequest, "invalid request: priority or actions invalid")
		return
	}
	if m.Message == "" {
		m.Message = "triggered"
	}
	m.Authorization = r.Header.Get("Authorization")
	s.mu.Lock()
	defer s.mu.Unlock()
	m.ID = fmt.Sprintf("message%05d", len(s.messages)+1)
	s.messages = append(s.messages, m)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"id": m.ID, "event": "message", "topic": m.Topic, "message": m.Message})
}
