// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
)

// asProgram makes the test binary behave like excubitor, so that a test can
// kill a real process.
const asProgram = "EXCUBITOR_TEST_AS_PROGRAM"

func TestMain(m *testing.M) {
	if os.Getenv(asProgram) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

const ingestToken = "a-made-up-token-of-32-characters" //nolint:gosec // not a real token

type server struct {
	command *exec.Cmd
	address string        // set when the ingest role runs
	logged  chan struct{} // closed at the end of the log
}

// startServer runs "excubitor serve" and waits until it is listening.
func startServer(t *testing.T, databaseURL, telegramURL, roles string) *server {
	t.Helper()
	command := exec.CommandContext(t.Context(), os.Args[0], "serve", "--roles", roles) //nolint:gosec // this test binary itself
	command.Env = append(os.Environ(), asProgram+"=1",
		config.DatabaseURL+"="+databaseURL, config.ListenAddress+"=127.0.0.1:0", config.IngestToken+"="+ingestToken,
		config.TelegramBotToken+"=1:made-up", config.TelegramChatID+"=42", config.TelegramAPI+"="+telegramURL)
	stderr, err := command.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	s := &server{command: command, logged: make(chan struct{})}
	listening := make(chan string, 1)
	go func() {
		defer close(s.logged)
		lines := bufio.NewScanner(stderr)
		for lines.Scan() {
			t.Log(lines.Text())
			var entry struct{ Msg, Address string }
			if json.Unmarshal(lines.Bytes(), &entry) == nil && entry.Msg == "listening" {
				listening <- entry.Address
			}
		}
	}()
	t.Cleanup(func() {
		_ = command.Process.Kill()
		<-s.logged
		_ = command.Wait()
	})
	if strings.Contains(roles, "ingest") {
		select {
		case s.address = <-listening:
		case <-s.logged:
			t.Fatal("the server ended before it was listening")
		}
	}
	return s
}

func (s *server) sendAlert(t *testing.T, payload string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+s.address+ingest.Path, strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+ingestToken)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("status %d, want 202", response.StatusCode)
	}
}

func startTelegram(t *testing.T) (*faketelegram.Server, string) {
	t.Helper()
	fake := faketelegram.New(clock.NewSystem())
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, server.URL
}

func waitForMessages(t *testing.T, fake *faketelegram.Server, count int) []faketelegram.Request {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	for {
		if got := fake.Requests(); len(got) >= count {
			return got
		}
		if clock.NewSystem().Sleep(ctx, 20*time.Millisecond) != nil {
			t.Fatalf("%d messages arrived, want %d", len(fake.Requests()), count)
		}
	}
}

// The acceptance test of EXC-113, and of the last part of EXC-118.
func TestAnAlertReachesTelegram(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	fake.Inject(faketelegram.Fault{Status: http.StatusBadGateway})
	s := startServer(t, dbtest.New(t), telegramURL, "ingest,engine,notifier,api")
	s.sendAlert(t, `{"title":"Disk is full"}`)

	got := waitForMessages(t, fake, 2) // the first try fails
	if got[0].Status != http.StatusBadGateway || got[1].Status != http.StatusOK || !strings.Contains(string(got[1].Body), "Disk is full") {
		t.Errorf("requests = %+v", got)
	}

	if err := s.command.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	<-s.logged
	if err := s.command.Wait(); err != nil {
		t.Errorf("the server did not stop cleanly: %v", err)
	}
	if left := len(fake.Requests()); left != 2 {
		t.Errorf("%d requests, want 2", left)
	}
}

func TestAnAcceptedAlertSurvivesAKill(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	databaseURL := dbtest.New(t)

	// Only ingest runs, so nothing can be sent before the kill.
	first := startServer(t, databaseURL, telegramURL, "ingest")
	first.sendAlert(t, `{"title":"Sent before the crash"}`)
	if err := first.command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if len(fake.Requests()) != 0 {
		t.Fatal("a message was sent without a notifier")
	}

	startServer(t, databaseURL, telegramURL, "ingest,engine,notifier")
	got := waitForMessages(t, fake, 1)
	if !strings.Contains(string(got[0].Body), "Sent before the crash") {
		t.Errorf("message = %s", got[0].Body)
	}
}
