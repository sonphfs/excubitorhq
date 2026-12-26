// SPDX-License-Identifier: Apache-2.0

// Package faketelegram imitates the part of the Telegram Bot API that the
// project uses. It records every request, fails on demand, and tells a test
// what it received (backlog task EXC-126). It never contacts Telegram.
package faketelegram

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// Request is one call to the Bot API, whether it succeeded or not.
type Request struct {
	ReceivedAt time.Time       `json:"received_at"`
	From       string          `json:"from"` // the address of the machine that called
	Token      string          `json:"token"`
	Method     string          `json:"method"` // for example sendMessage
	Body       json.RawMessage `json:"body"`
	Status     int             `json:"status"` // the answer; 0 if there was none
	// Shown is what people see of a text that was sent.
	Shown *Shown `json:"shown,omitempty"`
}

// Fault changes the answer to the next requests, except for getUpdates.
type Fault struct {
	// Times is how many requests the fault applies to. 0 means 1.
	Times int `json:"times"`
	// Status is the HTTP status of the answer, for example 429 or 502. 0
	// means a normal answer, which is useful together with DelayMillis.
	Status int `json:"status"`
	// RetryAfterSeconds is sent with status 429.
	RetryAfterSeconds int `json:"retry_after_seconds"`
	// DelayMillis is the wait before the answer.
	DelayMillis int `json:"delay_ms"`
	// NoAnswer accepts the message but never answers, so that the caller
	// runs into its timeout. This is how a duplicate page can arise.
	NoAnswer bool `json:"no_answer"`
}

// maxBody is far above the size of any message of the Bot API.
const maxBody = 1 << 20

// Server is an http.Handler. The Bot API is under /bot<token>/<method>, the
// API for tests under /_control/.
type Server struct {
	clock clock.Clock
	mux   *http.ServeMux

	mu       sync.Mutex
	requests []Request
	faults   []Fault
	lastID   int
	updates  []update
	lastRead int           // the number of the last update
	arrived  chan struct{} // closed when an update arrives
	polling  bool          // somebody waits in getUpdates
	webhook  webhook
}

type webhook struct {
	URL    string `json:"url"`
	Secret string `json:"secret_token"`
}

var webhookSecret = regexp.MustCompile(`^[A-Za-z0-9_-]{0,256}$`)

type update struct {
	id      int
	content map[string]any
}

// New returns a server that takes its timestamps from c.
func New(c clock.Clock) *Server {
	s := &Server{clock: c, mux: http.NewServeMux(), arrived: make(chan struct{})}
	s.mux.HandleFunc("GET /_control/requests", s.listRequests)
	s.mux.HandleFunc("DELETE /_control/requests", s.reset)
	s.mux.HandleFunc("POST /_control/faults", s.addFault)
	s.mux.HandleFunc("DELETE /_control/faults", s.endFaults)
	s.mux.HandleFunc("POST /_control/messages", s.addMessage)
	s.mux.HandleFunc("POST /_control/presses", s.addPress)
	s.mux.HandleFunc("POST /{bot}/getUpdates", s.getUpdates)
	s.mux.HandleFunc("POST /{bot}/{method}", s.call)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	s.mux.ServeHTTP(w, r)
}

// Requests returns the calls received so far, oldest first. Of getUpdates it
// has only those that failed.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// Inject queues a fault behind those already waiting.
func (s *Server) Inject(f Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for range max(f.Times, 1) {
		s.faults = append(s.faults, f)
	}
}

// EndFaults forgets the faults that are still waiting.
func (s *Server) EndFaults() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = nil
}

// Write sends a private message to the bot, as the person with this ID.
func (s *Server) Write(from int64, username, text string) {
	person := map[string]any{"id": from, "is_bot": false, "first_name": "Somebody", "username": username}
	s.Update(map[string]any{"message": map[string]any{
		"message_id": 1, "date": s.clock.Now().Unix(), "from": person, "text": text,
		"chat": map[string]any{"id": from, "type": "private"},
	}})
}

// Press presses a button of a message, as the person with this ID.
func (s *Server) Press(from, chatID, messageID int64, data string) {
	s.Update(map[string]any{"callback_query": map[string]any{
		"id": "press-" + rand.Text(), "from": map[string]any{"id": from, "is_bot": false, "first_name": "Somebody"}, "data": data,
		"message": map[string]any{"message_id": messageID, "chat": map[string]any{"id": chatID}},
	}})
}

// Update hands any update to the bot. Its number is added.
func (s *Server) Update(content map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastRead++
	content["update_id"] = s.lastRead
	s.updates = append(s.updates, update{s.lastRead, content})
	close(s.arrived)
	s.arrived = make(chan struct{})
}

// Deliver sends the updates that wait to the webhook, the oldest first, until
// one is refused, and returns the status of the last answer. The request goes
// to base, which stands for the proxy in front of the server, for example
// http://127.0.0.1:8082.
func (s *Server) Deliver(ctx context.Context, base string) (status int, err error) {
	for {
		s.mu.Lock()
		hook, waiting := s.webhook, slices.Clone(s.updates)
		s.mu.Unlock()
		if len(waiting) == 0 {
			return status, nil
		}
		address, err := url.Parse(hook.URL)
		if err != nil || hook.URL == "" {
			return 0, errors.New("there is no webhook")
		}
		body, err := json.Marshal(waiting[0].content)
		if err != nil {
			return 0, err
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, base+address.Path, bytes.NewReader(body))
		if err != nil {
			return 0, err
		}
		request.Header.Set("Content-Type", "application/json")
		if hook.Secret != "" {
			request.Header.Set("X-Telegram-Bot-Api-Secret-Token", hook.Secret)
		}
		response, err := new(http.Client).Do(request) // to the server under test, on this machine
		if err != nil {
			return 0, err
		}
		_ = response.Body.Close()
		if status = response.StatusCode; status/100 != 2 {
			return status, nil
		}
		s.mu.Lock()
		s.updates = slices.DeleteFunc(s.updates, func(u update) bool { return u.id == waiting[0].id })
		s.mu.Unlock()
	}
}

// Reset forgets all requests and faults.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests, s.faults = nil, nil
}

func (s *Server) call(w http.ResponseWriter, r *http.Request) {
	token, isBot := strings.CutPrefix(r.PathValue("bot"), "bot")
	if !isBot {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	received := s.clock.Now()
	from, _, _ := net.SplitHostPort(r.RemoteAddr)
	fault := s.nextFault()

	status, answer := s.answer(r.PathValue("method"), body, received, fault)
	recorded := Request{ReceivedAt: received, From: from, Token: token, Method: r.PathValue("method"), Status: status, Shown: shownIn(body)}
	if json.Valid(body) {
		recorded.Body = body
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
	if fault.DelayMillis > 0 {
		if s.clock.Sleep(r.Context(), time.Duration(fault.DelayMillis)*time.Millisecond) != nil {
			return
		}
	}
	writeJSON(w, status, answer)
}

// getUpdates waits for an update like Telegram, and like Telegram it lets
// only one caller wait.
func (s *Server) getUpdates(w http.ResponseWriter, r *http.Request) {
	var parameters struct {
		Offset  int `json:"offset"`
		Limit   int `json:"limit"`
		Timeout int `json:"timeout"`
	}
	if err := json.NewDecoder(r.Body).Decode(&parameters); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	if s.polling || s.webhook.URL != "" {
		reason := "terminated by other getUpdates request"
		if !s.polling {
			reason = "can't use getUpdates method while webhook is active"
		}
		s.requests = append(s.requests, Request{ReceivedAt: s.clock.Now(), Token: strings.TrimPrefix(r.PathValue("bot"), "bot"), Method: "getUpdates", Status: http.StatusConflict})
		s.mu.Unlock()
		status, answer := failure(http.StatusConflict, "Conflict: "+reason, 0)
		writeJSON(w, status, answer)
		return
	}
	s.polling = true
	s.updates = slices.DeleteFunc(s.updates, func(u update) bool { return u.id < parameters.Offset })
	arrived, empty := s.arrived, len(s.updates) == 0
	s.mu.Unlock()

	if empty && parameters.Timeout > 0 {
		waiting, stop := context.WithCancel(r.Context())
		go func() {
			defer stop()
			_ = s.clock.Sleep(waiting, time.Duration(parameters.Timeout)*time.Second)
		}()
		select {
		case <-arrived:
		case <-waiting.Done():
		}
		stop()
	}
	s.mu.Lock()
	s.polling = false
	found := []map[string]any{}
	for _, u := range s.updates[:min(len(s.updates), max(parameters.Limit, 1))] {
		found = append(found, u.content)
	}
	s.mu.Unlock()
	status, answer := success(found)
	writeJSON(w, status, answer)
}

func (s *Server) addMessage(w http.ResponseWriter, r *http.Request) {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var m struct {
		From     int64  `json:"from"`
		Username string `json:"username"`
		Text     string `json:"text"`
	}
	if err := decoder.Decode(&m); err != nil || m.From <= 0 || m.Text == "" {
		http.Error(w, "from must be a positive number, and text not empty", http.StatusBadRequest)
		return
	}
	s.Write(m.From, m.Username, m.Text)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) addPress(w http.ResponseWriter, r *http.Request) {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var p struct {
		From      int64  `json:"from"`
		ChatID    int64  `json:"chat_id"`
		MessageID int64  `json:"message_id"`
		Data      string `json:"data"`
	}
	if err := decoder.Decode(&p); err != nil || p.From <= 0 || p.Data == "" {
		http.Error(w, "from must be a positive number, and data not empty", http.StatusBadRequest)
		return
	}
	s.Press(p.From, p.ChatID, p.MessageID, p.Data)
	w.WriteHeader(http.StatusNoContent)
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

func (s *Server) answer(method string, body []byte, now time.Time, fault Fault) (int, any) {
	if fault.Status >= 400 {
		return failure(fault.Status, http.StatusText(fault.Status), fault.RetryAfterSeconds)
	}
	switch method {
	case "getMe":
		return success(map[string]any{"id": 1, "is_bot": true, "first_name": "Fake", "username": "fake_bot"})
	case "sendMessage":
		var m struct {
			ChatID any    `json:"chat_id"`
			Text   string `json:"text"`
			Mode   string `json:"parse_mode"`
			Markup markup `json:"reply_markup"`
		}
		if json.Unmarshal(body, &m) != nil || m.ChatID == nil {
			return failure(http.StatusBadRequest, "Bad Request: chat_id is empty", 0)
		}
		shown, err := show(m.Text, m.Mode)
		if err != nil {
			return failure(http.StatusBadRequest, "Bad Request: "+err.Error(), 0)
		}
		if !m.Markup.valid() {
			return failure(http.StatusBadRequest, "Bad Request: BUTTON_DATA_INVALID", 0)
		}
		s.mu.Lock()
		s.lastID++
		id := s.lastID
		s.mu.Unlock()
		return success(map[string]any{
			"message_id": id, "date": now.Unix(), "chat": map[string]any{"id": m.ChatID, "type": "private"}, "text": shown.Text,
		})
	case "setWebhook", "deleteWebhook":
		var hook webhook
		if method == "setWebhook" {
			if json.Unmarshal(body, &hook) != nil || !strings.HasPrefix(hook.URL, "https://") || !webhookSecret.MatchString(hook.Secret) {
				return failure(http.StatusBadRequest, "Bad Request: bad webhook: an HTTPS URL must be provided for webhook", 0)
			}
		}
		s.mu.Lock()
		s.webhook = hook
		s.mu.Unlock()
		return success(true)
	case "answerCallbackQuery":
		var m struct {
			ID   string `json:"callback_query_id"`
			Text string `json:"text"`
		}
		if json.Unmarshal(body, &m) != nil || m.ID == "" || utf8.RuneCountInString(m.Text) > 200 {
			return failure(http.StatusBadRequest, "Bad Request: query is too old and response timeout expired or query ID is invalid", 0)
		}
		return success(true)
	case "editMessageReplyMarkup", "editMessageText":
		var m struct {
			ChatID    any    `json:"chat_id"`
			MessageID int    `json:"message_id"`
			Text      string `json:"text"`
			Mode      string `json:"parse_mode"`
			Markup    markup `json:"reply_markup"`
		}
		s.mu.Lock()
		last := s.lastID
		s.mu.Unlock()
		if json.Unmarshal(body, &m) != nil || m.ChatID == nil || m.MessageID < 1 || m.MessageID > last || !m.Markup.valid() {
			return failure(http.StatusBadRequest, "Bad Request: message to edit not found", 0)
		}
		if method == "editMessageText" {
			if _, err := show(m.Text, m.Mode); err != nil {
				return failure(http.StatusBadRequest, "Bad Request: "+err.Error(), 0)
			}
		}
		return success(map[string]any{"message_id": m.MessageID})
	default:
		return failure(http.StatusNotFound, "Not Found", 0)
	}
}

// shownIn returns nil for a request without a text that Telegram takes.
func shownIn(body []byte) *Shown {
	var m struct {
		Text string `json:"text"`
		Mode string `json:"parse_mode"`
	}
	if json.Unmarshal(body, &m) != nil {
		return nil
	}
	if shown, err := show(m.Text, m.Mode); err == nil {
		return &shown
	}
	return nil
}

type markup struct {
	Rows [][]struct {
		Text string `json:"text"`
		Data string `json:"callback_data"`
	} `json:"inline_keyboard"`
}

// valid checks the limits of the Bot API.
func (m markup) valid() bool {
	for _, row := range m.Rows {
		for _, b := range row {
			if b.Text == "" || b.Data == "" || len(b.Data) > 64 {
				return false
			}
		}
	}
	return true
}

func success(result any) (int, any) {
	return http.StatusOK, map[string]any{"ok": true, "result": result}
}

func failure(status int, description string, retryAfter int) (int, any) {
	answer := map[string]any{"ok": false, "error_code": status, "description": description}
	if status == http.StatusTooManyRequests {
		answer["description"] = fmt.Sprintf("Too Many Requests: retry after %d", retryAfter)
		answer["parameters"] = map[string]any{"retry_after": retryAfter}
	}
	return status, answer
}

func (s *Server) listRequests(w http.ResponseWriter, _ *http.Request) {
	requests := s.Requests()
	if requests == nil {
		requests = []Request{}
	}
	writeJSON(w, http.StatusOK, requests)
}

func (s *Server) reset(w http.ResponseWriter, _ *http.Request) {
	s.Reset()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) endFaults(w http.ResponseWriter, _ *http.Request) {
	s.EndFaults()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) addFault(w http.ResponseWriter, r *http.Request) {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var f Fault
	if err := decoder.Decode(&f); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if f.Times < 0 || f.Times > 1000 || f.DelayMillis < 0 || f.Status != 0 && (f.Status < 400 || f.Status > 599) {
		http.Error(w, "times must be 0 to 1000, delay_ms not negative, status 0 or 400 to 599", http.StatusBadRequest)
		return
	}
	s.Inject(f)
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value) // the caller may have gone away
}
