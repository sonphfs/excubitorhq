// SPDX-License-Identifier: Apache-2.0

// Package fakeslack imitates the part of Slack that the project uses: a few
// methods of the Web API, Socket Mode, and signed requests over HTTP. It
// records every call, fails on demand, and shows a message as people see it
// (backlog task EXC-319). It never contacts Slack.
package fakeslack

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// Request is one call to the Web API, whether it succeeded or not.
type Request struct {
	ReceivedAt time.Time
	Token      string
	Method     string // for example chat.postMessage
	Form       url.Values
	Status     int    // the answer; 0 if there was none
	Error      string // of an answer that says no
	// Shown is what people see of a message that was sent.
	Shown *Shown
}

// Fault changes the answer to the next requests.
type Fault struct {
	Times      int           // how many requests; 0 means 1
	Status     int           // for example 429 or 502; 0 for 200
	RetryAfter time.Duration // sent with status 429
	Error      string        // of an answer with status 200, for example channel_not_found
	Delay      time.Duration // before the answer
	NoAnswer   bool          // the message is taken, and the caller runs into its timeout
}

// maxBody is far above the size of any call.
const maxBody = 1 << 20

// Message is a message that is in a channel now.
type Message struct {
	Channel string
	At      string // what identifies it there
	Shown   Shown
	blocks  json.RawMessage
	text    string
}

// Server is an http.Handler. The Web API is under /api/, Socket Mode under
// /socket.
type Server struct {
	clock clock.Clock
	mux   *http.ServeMux

	mu       sync.Mutex
	requests []Request
	faults   []Fault
	messages []*Message
	lastTime int
	sockets  []*connection
	tickets  map[string]bool
}

// New returns a server that takes its times from c.
func New(c clock.Clock) *Server {
	s := &Server{clock: c, mux: http.NewServeMux(), tickets: map[string]bool{}}
	s.mux.HandleFunc("POST /api/{method}", s.call)
	s.mux.HandleFunc("GET /socket", s.connect)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// Requests returns the calls received so far, oldest first.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// Calls returns the calls of one method that succeeded.
func (s *Server) Calls(method string) (all []Request) {
	for _, r := range s.Requests() {
		if r.Method == method && r.Status == http.StatusOK && r.Error == "" {
			all = append(all, r)
		}
	}
	return all
}

// Messages returns what is in all channels now, oldest first.
func (s *Server) Messages() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := make([]Message, len(s.messages))
	for i, m := range s.messages {
		all[i] = *m
	}
	return all
}

// Inject queues a fault behind those already waiting.
func (s *Server) Inject(f Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for range max(f.Times, 1) {
		s.faults = append(s.faults, f)
	}
}

func (s *Server) nextFault() Fault {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.faults) == 0 {
		return Fault{}
	}
	f := s.faults[0]
	s.faults = s.faults[1:]
	return f
}

func (s *Server) call(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if token == "" {
		token = r.PostForm.Get("token")
	}
	recorded := Request{ReceivedAt: s.clock.Now(), Token: token, Method: r.PathValue("method"), Form: r.PostForm, Status: http.StatusOK}
	fault := s.nextFault()
	answer := map[string]any{}
	switch {
	case fault.Status >= 400:
		recorded.Status = fault.Status
	case fault.Error != "":
		recorded.Error = fault.Error
	default:
		answer, recorded.Shown, recorded.Error = s.answer(r, token)
	}
	if fault.NoAnswer {
		recorded.Status = 0
	}
	s.mu.Lock()
	s.requests = append(s.requests, recorded)
	s.mu.Unlock()

	if fault.NoAnswer {
		<-r.Context().Done() // until the caller gives up
		return
	}
	if fault.Delay > 0 && s.clock.Sleep(r.Context(), fault.Delay) != nil {
		return
	}
	if recorded.Status != http.StatusOK {
		if fault.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(fault.RetryAfter.Seconds())))
		}
		http.Error(w, "<html>"+http.StatusText(recorded.Status)+"</html>", recorded.Status)
		return
	}
	if recorded.Error != "" {
		answer = map[string]any{"ok": false, "error": recorded.Error}
	} else {
		answer["ok"] = true
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer)
}

// answer does what a method says. The errors are those of Slack.
func (s *Server) answer(r *http.Request, token string) (answer map[string]any, shown *Shown, problem string) {
	form := r.PostForm
	if method := r.PathValue("method"); method == "apps.connections.open" {
		if !strings.HasPrefix(token, "xapp-") {
			return nil, nil, "not_allowed_token_type"
		}
		ticket := rand.Text()
		s.mu.Lock()
		s.tickets[ticket] = true
		s.mu.Unlock()
		return map[string]any{"url": "ws://" + r.Host + "/socket?ticket=" + ticket}, nil, ""
	}
	if !strings.HasPrefix(token, "xoxb-") {
		return nil, nil, "invalid_auth"
	}
	channel := form.Get("channel")
	if channel == "" {
		return nil, nil, "channel_not_found"
	}
	seen, err := show(form.Get("text"), form.Get("parse"), form.Get("link_names") == "1" || form.Get("link_names") == "true", form.Get("blocks"))
	if err != nil {
		return nil, nil, err.Error()
	}
	if form.Get("unfurl_links") != "false" || form.Get("unfurl_media") != "false" {
		seen.Previews = true
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	switch r.PathValue("method") {
	case "chat.postMessage":
		if strings.HasPrefix(channel, "U") || strings.HasPrefix(channel, "W") {
			channel = DirectMessage(channel)
		}
		s.lastTime++
		m := &Message{Channel: channel, At: fmt.Sprintf("%d.%06d", s.clock.Now().Unix(), s.lastTime), Shown: seen, blocks: json.RawMessage(form.Get("blocks")), text: form.Get("text")}
		s.messages = append(s.messages, m)
		return map[string]any{"channel": m.Channel, "ts": m.At}, &seen, ""
	case "chat.update":
		i := slices.IndexFunc(s.messages, func(m *Message) bool { return m.Channel == channel && m.At == form.Get("ts") })
		if i < 0 {
			return nil, nil, "message_not_found"
		}
		m := s.messages[i]
		m.Shown, m.blocks, m.text = seen, json.RawMessage(form.Get("blocks")), form.Get("text")
		return map[string]any{"channel": m.Channel, "ts": m.At, "text": m.text}, &seen, ""
	case "chat.postEphemeral":
		if form.Get("user") == "" {
			return nil, nil, "user_not_in_channel"
		}
		return map[string]any{"message_ts": "1.0"}, &seen, ""
	default:
		return nil, nil, "unknown_method"
	}
}

// DirectMessage returns the channel in which the app writes to a person.
func DirectMessage(user string) string { return "D" + user[1:] }

// connection is one open Socket Mode connection.
type connection struct {
	write sync.Mutex
	conn  *websocket.Conn
	acks  chan ack
}

type ack struct {
	Envelope string          `json:"envelope_id"`
	Payload  json.RawMessage `json:"payload"`
}

func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	ticket := r.URL.Query().Get("ticket")
	s.mu.Lock()
	valid := s.tickets[ticket]
	delete(s.tickets, ticket) // works once
	s.mu.Unlock()
	if !valid {
		http.Error(w, "unknown ticket", http.StatusForbidden)
		return
	}
	conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &connection{conn: conn, acks: make(chan ack, 100)}
	_ = c.send(map[string]any{"type": "hello", "num_connections": 1})
	s.mu.Lock()
	s.sockets = append(s.sockets, c)
	s.mu.Unlock()
	for {
		var a ack
		if err := conn.ReadJSON(&a); err != nil {
			break
		}
		c.acks <- a
	}
	close(c.acks)
	_ = conn.Close()
	s.mu.Lock()
	s.sockets = slices.DeleteFunc(s.sockets, func(other *connection) bool { return other == c })
	s.mu.Unlock()
}

func (c *connection) send(v any) error {
	c.write.Lock()
	defer c.write.Unlock()
	return c.conn.WriteJSON(v)
}

// Connections returns how many Socket Mode connections there are.
func (s *Server) Connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sockets)
}

// Refresh asks every connection to open a new one, as Slack does every few
// hours.
func (s *Server) Refresh() {
	s.mu.Lock()
	sockets := slices.Clone(s.sockets)
	s.mu.Unlock()
	for _, c := range sockets {
		_ = c.send(map[string]any{"type": "disconnect", "reason": "refresh_requested"})
	}
}

// Action is what a person does.
type Action struct {
	kind    string // of the envelope
	payload map[string]any
}

// Press is a person pressing a button of a message that is in a channel. The
// value is that of the button; one that no button has is sent too, as from an
// attacker.
func (s *Server) Press(user string, m Message, value string) Action {
	id := "excubitor_0"
	for _, b := range m.Shown.Buttons {
		if b.Value == value {
			id = b.ID
		}
	}
	return Action{"interactive", map[string]any{
		"type": "block_actions", "user": map[string]any{"id": user, "username": "somebody"}, "channel": map[string]any{"id": m.Channel, "name": "alerts"},
		"container": map[string]any{"type": "message", "message_ts": m.At, "channel_id": m.Channel},
		"message":   map[string]any{"type": "message", "ts": m.At, "text": m.text, "blocks": m.blocks},
		"actions":   []any{map[string]any{"type": "button", "action_id": id, "block_id": "b", "value": value}},
	}}
}

// Command is a person writing "/excubitor <text>".
func Command(user, username, text string) Action {
	return Action{"slash_commands", map[string]any{"command": "/excubitor", "text": text, "user_id": user, "user_name": username, "channel_id": "C1"}}
}

// Interaction is any other thing that a person can do in Slack, such as
// using a shortcut.
func Interaction(payload map[string]any) Action { return Action{"interactive", payload} }

// patience is how long Slack waits before the person sees an error.
const patience = 3 * time.Second

// ErrNoAnswer means that the person sees an error.
var ErrNoAnswer = errors.New("there was no answer within 3 seconds")

// Deliver sends an action to one of the open connections and returns the
// answer that only the person sees; nil if there is none.
func (s *Server) Deliver(ctx context.Context, a Action) (*Shown, error) {
	s.mu.Lock()
	if len(s.sockets) == 0 {
		s.mu.Unlock()
		return nil, errors.New("there is no connection")
	}
	c := s.sockets[len(s.sockets)-1]
	s.mu.Unlock()
	id := rand.Text()
	if err := c.send(map[string]any{"type": a.kind, "envelope_id": id, "accepts_response_payload": true, "payload": a.payload}); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	for {
		select {
		case answer, open := <-c.acks:
			if !open {
				return nil, ErrNoAnswer
			}
			if answer.Envelope != id {
				c.acks <- answer // for somebody else
				continue
			}
			return showReply(answer.Payload)
		case <-ctx.Done():
			return nil, ErrNoAnswer
		}
	}
}

// Signed makes the request with which Slack delivers an action over HTTP.
func (a Action) Signed(ctx context.Context, address, secret string, at time.Time) (*http.Request, error) {
	form := url.Values{}
	if a.kind == "interactive" {
		payload, err := json.Marshal(a.payload)
		if err != nil {
			return nil, err
		}
		form.Set("payload", string(payload))
	} else {
		for name, value := range a.payload {
			form.Set(name, fmt.Sprint(value))
		}
	}
	body := form.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	Sign(request.Header, body, secret, at)
	return request, nil
}

// Sign adds the headers with which Slack signs a body.
func Sign(header http.Header, body, secret string, at time.Time) {
	seconds := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = io.WriteString(mac, "v0:"+seconds+":"+body)
	header.Set("X-Slack-Request-Timestamp", seconds)
	header.Set("X-Slack-Signature", "v0="+hex.EncodeToString(mac.Sum(nil)))
}

// DeliverTo sends an action over HTTP and returns the status, and the answer
// that only the person sees.
func (a Action) DeliverTo(ctx context.Context, address, secret string, at time.Time) (int, *Shown, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	request, err := a.Signed(ctx, address, secret, at)
	if err != nil {
		return 0, nil, err
	}
	response, err := new(http.Client).Do(request) // to the server under test, on this machine
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK {
		return response.StatusCode, nil, err
	}
	shown, err := showReply(body)
	return response.StatusCode, shown, err
}

func showReply(body json.RawMessage) (*Shown, error) {
	if len(body) == 0 || string(body) == "null" {
		return nil, nil
	}
	var reply struct {
		Type   string          `json:"response_type"`
		Text   string          `json:"text"`
		Blocks json.RawMessage `json:"blocks"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, err
	}
	if reply.Type != "ephemeral" {
		return nil, errors.New("everybody sees the reply")
	}
	shown, err := show(reply.Text, "none", false, string(reply.Blocks)) // people see the blocks
	return &shown, err
}
