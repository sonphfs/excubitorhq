// SPDX-License-Identifier: Apache-2.0

package faketelegram

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

var start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

const hello = `{"chat_id":42,"text":"Disk is full"}`

func newServer(t *testing.T) (*clock.Fake, string) {
	t.Helper()
	fake := clock.NewFake(start)
	server := httptest.NewServer(New(fake))
	t.Cleanup(server.Close)
	return fake, server.URL
}

func request(ctx context.Context, method, url, body string) (int, string, error) {
	r, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	content, err := io.ReadAll(resp.Body)
	return resp.StatusCode, string(content), err
}

func do(t *testing.T, method, url, body string, wantStatus int) string {
	t.Helper()
	status, content, err := request(t.Context(), method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	if status != wantStatus {
		t.Fatalf("%s %s: status %d, want %d: %s", method, url, status, wantStatus, content)
	}
	return content
}

func received(t *testing.T, url string) []Request {
	t.Helper()
	var requests []Request
	if err := json.Unmarshal([]byte(do(t, "GET", url+"/_control/requests", "", 200)), &requests); err != nil {
		t.Fatal(err)
	}
	return requests
}

// The acceptance test of EXC-126: send one message and read it back.
func TestSendOneMessageAndReadItBack(t *testing.T) {
	_, url := newServer(t)
	answer := do(t, "POST", url+"/bot1:secret/sendMessage", hello, 200)
	if !strings.Contains(answer, `"ok":true`) || !strings.Contains(answer, `"message_id":1`) {
		t.Errorf("answer = %s", answer)
	}

	got := received(t, url)
	if len(got) != 1 {
		t.Fatalf("%d requests, want 1", len(got))
	}
	r := got[0]
	if r.Token != "1:secret" || r.Method != "sendMessage" || string(r.Body) != hello || r.Status != 200 || !r.ReceivedAt.Equal(start) {
		t.Errorf("recorded %+v", r)
	}

	do(t, "DELETE", url+"/_control/requests", "", 204)
	if left := received(t, url); len(left) != 0 {
		t.Errorf("%d requests after the reset", len(left))
	}
}

func TestFaultsApplyInOrderAndThenEnd(t *testing.T) {
	_, url := newServer(t)
	do(t, "POST", url+"/_control/faults", `{"status":429,"retry_after_seconds":7}`, 204)
	do(t, "POST", url+"/_control/faults", `{"status":502,"times":2}`, 204)

	if answer := do(t, "POST", url+"/botx/sendMessage", hello, 429); !strings.Contains(answer, `"retry_after":7`) {
		t.Errorf("answer = %s", answer)
	}
	do(t, "POST", url+"/botx/sendMessage", hello, 502)
	do(t, "POST", url+"/botx/sendMessage", hello, 502)
	do(t, "POST", url+"/botx/sendMessage", hello, 200)
	if got := len(received(t, url)); got != 4 {
		t.Errorf("%d requests recorded, want 4: failed ones count too", got)
	}
}

func TestADelayWaitsOnTheClock(t *testing.T) {
	fake, url := newServer(t)
	do(t, "POST", url+"/_control/faults", `{"delay_ms":1500}`, 204)
	status := make(chan int, 1)
	go func() {
		code, _, _ := request(t.Context(), "POST", url+"/botx/sendMessage", hello)
		status <- code
	}()
	fake.BlockUntil(1)
	select {
	case code := <-status:
		t.Fatalf("answered %d before the delay", code)
	default:
	}
	fake.Advance(1500 * time.Millisecond)
	if code := <-status; code != 200 {
		t.Errorf("status %d, want 200", code)
	}
}

func TestNoAnswerMakesTheCallerTimeOut(t *testing.T) {
	_, url := newServer(t)
	do(t, "POST", url+"/_control/faults", `{"no_answer":true}`, 204)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, _, err := request(ctx, "POST", url+"/botx/sendMessage", hello); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want a timeout", err)
	}
	if got := received(t, url); len(got) != 1 || got[0].Status != 0 {
		t.Errorf("recorded %+v, want one request without an answer", got)
	}
}

func TestWrongRequestsAreRefused(t *testing.T) {
	_, url := newServer(t)
	for _, tt := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/botx/sendMessage", `{"text":"nobody"}`, 400},
		{"POST", "/botx/sendMessage", `{"chat_id":1}`, 400},
		{"POST", "/botx/sendMessage", `not json`, 400},
		{"POST", "/botx/launchRocket", `{}`, 404},
		{"POST", "/other/sendMessage", hello, 404},
		{"POST", "/_control/faults", `{"stat":500}`, 400},
		{"POST", "/_control/faults", `{"status":200}`, 400},
		{"POST", "/_control/faults", `{"times":-1}`, 400},
	} {
		do(t, tt.method, url+tt.path, tt.body, tt.want)
	}
	do(t, "POST", url+"/botx/getMe", "", 200)
}

func TestFaultsEnd(t *testing.T) {
	_, url := newServer(t)
	do(t, "POST", url+"/_control/faults", `{"status":500,"times":1000}`, 204)
	do(t, "POST", url+"/botx/sendMessage", hello, 500)
	do(t, "DELETE", url+"/_control/faults", "", 204)
	do(t, "POST", url+"/botx/sendMessage", hello, 200)
}
