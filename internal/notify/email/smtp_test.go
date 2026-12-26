// SPDX-License-Identifier: Apache-2.0

package email

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"html"
	"net"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/email/fakesmtp"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
)

const (
	password  = "a made-up password" //nolint:gosec // not a real password
	recipient = "ann@example.com"
)

// certificate returns one for 127.0.0.1, and what trusts it.
func certificate(t *testing.T) (server *tls.Config, roots *x509.CertPool) {
	t.Helper()
	s := httptest.NewTLSServer(nil)
	t.Cleanup(s.Close)
	roots = x509.NewCertPool()
	roots.AddCert(s.Certificate())
	return &tls.Config{Certificates: s.TLS.Certificates, MinVersion: tls.VersionTLS12}, roots
}

// setup returns a server that asks for a password, and a channel that has it.
func setup(t *testing.T, security Security) (*fakesmtp.Server, *Channel) {
	t.Helper()
	config, roots := certificate(t)
	fake := fakesmtp.New(t, fakesmtp.Options{Username: "pager", Password: password, TLS: config, OnlyTLS: security == TLS})
	channel := New(Settings{
		Address: fake.Address, Security: security, Username: "pager", Password: password, From: "pager@example.org", Installation: "pager.example",
	}, clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)))
	channel.tls.RootCAs = roots
	return fake, channel
}

// AC-B6-10.
func TestTheContractOfAChannel(t *testing.T) {
	notifytest.Contract(t, func(t *testing.T) notifytest.Provider {
		t.Helper()
		fake, channel := setup(t, StartTLS)
		return notifytest.Provider{
			Channel: channel, Recipient: recipient, Secret: password,
			Delivered: func() (all []notifytest.Delivered) {
				for _, m := range fake.Mails() {
					text, ok := strings.CutSuffix(m.Text, "\n\n"+cannotAcknowledge+"\nSent by Excubitor at pager.example.\n")
					if !ok {
						t.Errorf("the end of the mail is missing: %q", m.Text)
					}
					all = append(all, notifytest.Delivered{Recipient: m.To, Text: text})
				}
				return all
			},
			Fail: func(f notifytest.Failure) {
				fake.Inject(map[notifytest.Failure]fakesmtp.Fault{
					notifytest.Unavailable: {Command: "BODY", Answer: "451 4.3.0 Local problem"},
					notifytest.Refused:     {Command: "RCPT", Answer: "550 5.1.1 No such user"},
					notifytest.Throttled:   {Command: "RCPT", Answer: "450 4.7.1 Too many mails, try again in 7 seconds"},
					notifytest.Silent:      {Command: "CONNECT"},
				}[f])
			},
		}
	})
}

func TestAMail(t *testing.T) {
	t.Parallel()
	for _, security := range []Security{StartTLS, TLS} {
		fake, channel := setup(t, security)
		content := notify.Content{Head: "FIRING critical", Title: "ディスク 🔥", About: []notify.Field{{Name: "Service", Value: "billing"}}}
		id, err := channel.Send(t.Context(), notify.Message{Recipient: recipient, Content: content, Thread: "g1"})
		if err != nil {
			t.Fatal(err)
		}
		again, err := channel.Send(t.Context(), notify.Message{Recipient: recipient, Content: content, Thread: "g1"})
		if err != nil || id == again {
			t.Errorf("identifiers %s and %s, %v", id, again, err)
		}
		m := fake.Mails()[0]
		want := Render(content, "pager.example")
		if m.Subject != want.Subject || m.Text != want.Text || m.HTML != want.HTML {
			t.Errorf("mail %+v, want %+v", m, want)
		}
		if !m.Secure || m.From != "pager@example.org" || m.To != recipient {
			t.Errorf("%s: mail %+v", security, m)
		}
		for name, value := range map[string]string{
			"From": `"Excubitor" <pager@example.org>`, "To": "<" + recipient + ">", "Date": "Mon, 04 Jan 2027 09:00:00 +0000", "Message-Id": id,
			"In-Reply-To": "<alert-group.g1@example.org>", "References": "<alert-group.g1@example.org>", "Auto-Submitted": "auto-generated",
		} {
			if got := m.Header.Get(name); got != value {
				t.Errorf("%s is %q, want %q", name, got, value)
			}
		}
		for line := range strings.Lines(m.Raw) {
			if len(line) > 200 {
				t.Errorf("a line of %d bytes", len(line))
			}
		}
	}
}

func TestErrorsSayHowToGoOn(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		command, answer string
		permanent       bool
		wait            time.Duration
	}{
		{"RCPT", "550 5.1.1 No such user", true, 0},
		{"RCPT", "553 5.1.3 Bad address", true, 0},
		{"RCPT", "530 5.7.0 Sign in first", false, 0},
		{"RCPT", "450 4.2.0 Greylisted, please try again in 5 minutes", false, 5 * time.Minute},
		{"RCPT", "450 4.2.0 Try again in 99999 minutes", false, time.Hour},
		{"RCPT", "450 4.2.0 Mailbox busy", false, 0},
		{"DATA", "554 5.7.1 Refused", true, 0},
		{"BODY", "552 5.3.4 Too big", true, 0},
		{"BODY", "452 4.3.1 Disk full", false, 0},
		// An operator can correct these while the mail waits.
		{"MAIL", "550 5.7.1 This sender is not allowed", false, 0},
		{"AUTH", "535 5.7.8 Wrong password", false, 0},
		{"CONNECT", "554 5.7.1 Go away", false, 0},
		{"EHLO", "421 4.3.2 Closing down", false, 0},
	} {
		t.Run(tt.command+" "+tt.answer, func(t *testing.T) {
			t.Parallel()
			fake, channel := setup(t, StartTLS)
			fake.Inject(fakesmtp.Fault{Command: tt.command, Answer: tt.answer})
			if tt.command == "EHLO" { // the client then tries HELO, which fails too
				tt.answer = ""
			}
			_, err := channel.Send(t.Context(), notify.Message{Recipient: recipient, Content: notify.Plain("x")})
			if err == nil {
				t.Fatal("no error")
			}
			if advice := notify.Advice(err); advice.Permanent != tt.permanent || advice.RetryAfter != tt.wait || !strings.Contains(advice.Reason, strings.SplitN(tt.answer, " ", 2)[0]) {
				t.Errorf("advice %+v", advice)
			}
			if len(fake.Mails()) != 0 {
				t.Error("the mail arrived")
			}
		})
	}
}

// A mail with a wrong recipient could carry headers of somebody else.
func TestMalformedMessages(t *testing.T) {
	t.Parallel()
	fake, channel := setup(t, StartTLS)
	for _, m := range []notify.Message{
		{Recipient: "ann@example.com>\r\nBcc: <eve@example.com"},
		{Recipient: "Ann <ann@example.com>"},
		{Recipient: "42"},
		{},
		{Recipient: recipient, Replaces: "<1@example.org>"},
	} {
		if _, err := channel.Send(t.Context(), m); err == nil || !notify.Advice(err).Permanent {
			t.Errorf("%+v: %v", m, err)
		}
	}
	if len(fake.Mails()) != 0 {
		t.Error("a mail arrived")
	}
}

// A server that stops in the middle does not hold the notifier up.
func TestSilenceInTheMiddle(t *testing.T) {
	t.Parallel()
	fake, channel := setup(t, StartTLS)
	fake.Inject(fakesmtp.Fault{Command: "EHLO"})
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err := channel.Send(ctx, notify.Message{Recipient: recipient, Content: notify.Plain("x")})
	if err == nil || !strings.Contains(err.Error(), "did not answer in time") || notify.OutcomeOf(err) != notify.TimedOut {
		t.Error(err)
	}
}

// The password goes to nobody but the server, over TLS.
func TestThePasswordIsSafe(t *testing.T) {
	t.Parallel()
	send := func(channel *Channel) string {
		t.Helper()
		_, err := channel.Send(t.Context(), notify.Message{Recipient: recipient, Content: notify.Plain("x")})
		if err == nil {
			t.Fatal("no error")
		}
		if strings.Contains(err.Error(), password) || notify.Advice(err).Permanent {
			t.Errorf("advice %+v", notify.Advice(err))
		}
		return err.Error()
	}

	_, stranger := setup(t, StartTLS)
	stranger.tls.RootCAs = x509.NewCertPool()
	if got := send(stranger); !strings.Contains(got, "certificate") {
		t.Errorf("an unknown certificate: %s", got)
	}

	fake := fakesmtp.New(t, fakesmtp.Options{Username: "pager", Password: password})
	settings := Settings{Address: fake.Address, Security: StartTLS, Username: "pager", Password: password, From: "a@example.org"}
	if got := send(New(settings, clock.NewSystem())); !strings.Contains(got, "STARTTLS") {
		t.Errorf("a server without TLS: %s", got)
	}

	_, wrong := setup(t, StartTLS)
	wrong.settings.Password = "wrong" // the fake repeats the right one
	if got := send(wrong); !strings.Contains(got, "535") {
		t.Errorf("a wrong password: %s", got)
	}

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	settings.Address = listener.Addr().String()
	_ = listener.Close()
	if got := send(New(settings, clock.NewSystem())); !strings.Contains(got, "refused") {
		t.Errorf("nobody listens: %s", got)
	}
}

// AC-N17-01 for a mail as a mail program reads it.
func TestHostilePayloadsInAMail(t *testing.T) {
	t.Parallel()
	fake, channel := setup(t, StartTLS)
	tag := regexp.MustCompile(`<[^>]*>`)
	texts := append([]string{"=?utf-8?q?=0D=0ABcc:_eve@example.com?=", strings.Repeat("🔥", 300)}, notifytest.Hostile...)
	var headers int
	for i, text := range texts {
		content := notifytest.HostileContent(text)
		if _, err := channel.Send(t.Context(), notify.Message{Recipient: recipient, Content: content}); err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		mails := fake.Mails()
		m, want := mails[len(mails)-1], Render(content, "pager.example")
		if m.Subject != want.Subject || m.Text != want.Text || m.HTML != want.HTML {
			t.Errorf("%q: mail %+v, want %+v", text, m, want)
		}
		if strings.ContainsAny(html.UnescapeString(tag.ReplaceAllString(m.HTML, "")), "\r\x00") {
			t.Errorf("%q: %q", text, m.HTML)
		}
		if i == 0 {
			headers = len(m.Header)
		} else if len(m.Header) != headers {
			t.Errorf("%q: headers %v", text, m.Header)
		}
	}
}
