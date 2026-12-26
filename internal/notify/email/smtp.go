// SPDX-License-Identifier: Apache-2.0

package email

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
)

const (
	// sendTimeout bounds one mail. Servers often look into a mail before they
	// accept it, so it has more time than a page: to give up means to send it
	// twice. The timeout must stay well under the lease of a notification, or a
	// second process sends the mail too.
	sendTimeout = 10 * time.Second
	// maxReason is the length of an answer of the server that is kept.
	maxReason = 300
	// maxWait is the longest wait that a server can ask for.
	maxWait = time.Hour
)

// Security is how the connection to the server is protected.
type Security string

// The ways to protect it.
const (
	StartTLS Security = "starttls" // begins in the clear and must change to TLS
	TLS      Security = "tls"      // TLS from the first byte
	None     Security = "none"     // for a mailbox on the same machine
)

// Settings say where mails go and who sends them.
type Settings struct {
	Address      string // host and port of the server
	Security     Security
	Username     string // empty to send without signing in
	Password     string
	From         string // the address of the sender
	Installation string // the name in the last line of a mail
}

// Channel sends through one SMTP server, with a connection for each mail.
type Channel struct {
	settings Settings
	host     string
	domain   string // of the sender; for the greeting and for identifiers
	clock    clock.Clock
	tls      *tls.Config
}

// New returns a channel for these settings, which the caller has checked.
func New(s Settings, c clock.Clock) *Channel {
	host, _, _ := net.SplitHostPort(s.Address)
	return &Channel{
		settings: s, host: host, domain: s.From[strings.LastIndex(s.From, "@")+1:], clock: c,
		tls: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
	}
}

// Send implements notify.Channel. The identifier is the Message-ID.
func (c *Channel) Send(ctx context.Context, m notify.Message) (string, error) {
	if m.Replaces != "" {
		return "", &notify.SendError{Reason: "email: a mail cannot be changed", Permanent: true}
	}
	if a, err := mail.ParseAddress(m.Recipient); err != nil || a.Address != m.Recipient {
		return "", &notify.SendError{Reason: "email: the address of the recipient is malformed", Permanent: true}
	}
	id := "<" + strings.ToLower(rand.Text()) + "@" + c.domain + ">"
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	if err := c.deliver(ctx, m.Recipient, c.compose(id, m)); err != nil {
		if ctx.Err() != nil { // the connection was closed under its user
			late := failed("the server did not answer in time", nil)
			late.Timeout = errors.Is(ctx.Err(), context.DeadlineExceeded)
			err = late
		}
		return "", err
	}
	return id, nil
}

// deliver hands a mail over. Every error is a SendError.
func (c *Channel) deliver(ctx context.Context, to string, content []byte) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", c.settings.Address)
	if err != nil {
		return failed("connect", err)
	}
	// Package smtp knows no context. Closing the connection ends its calls.
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	defer conn.Close() //nolint:errcheck // the answer to the mail has been read
	if c.settings.Security == TLS {
		conn = tls.Client(conn, c.tls)
	}
	client, err := smtp.NewClient(conn, c.host)
	if err != nil {
		return failed("greeting", err)
	}
	if err := client.Hello(c.domain); err != nil {
		return failed("greeting", err)
	}
	if c.settings.Security == StartTLS {
		if offered, _ := client.Extension("STARTTLS"); !offered {
			return failed("the server does not offer STARTTLS", nil)
		}
		if err := client.StartTLS(c.tls); err != nil {
			return failed("STARTTLS", err)
		}
	}
	if c.settings.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", c.settings.Username, c.settings.Password, c.host)); err != nil {
			return signInFailed(err)
		}
	}
	if err := client.Mail(c.settings.From); err != nil {
		return failed("sender", err)
	}
	if err := client.Rcpt(to); err != nil {
		return refused("recipient", err)
	}
	body, err := client.Data()
	if err != nil {
		return refused("mail", err)
	}
	if _, err := body.Write(content); err != nil {
		return failed("mail", err)
	}
	if err := body.Close(); err != nil {
		return refused("mail", err)
	}
	_ = client.Quit() // the server has the mail, whatever it answers now
	return nil
}

// failed is an error that may pass, or that the operator can correct while
// the mail waits: also a sender that the server does not accept.
func failed(step string, err error) *notify.SendError {
	e := &notify.SendError{Reason: "email: " + step}
	if answer, ok := errors.AsType[*textproto.Error](err); ok {
		e.Reason += fmt.Sprintf(": status %d: %s", answer.Code, answer.Msg)
		if answer.Code/100 == 4 {
			e.RetryAfter = askedWait(answer.Msg)
		}
	} else if err != nil {
		e.Reason += ": " + err.Error()
	}
	e.Reason = notify.Cut(e.Reason, maxReason)
	return e
}

// refused is an answer about this recipient or this mail. 5xx is for good,
// except those that ask to sign in.
func refused(step string, err error) *notify.SendError {
	e := failed(step, err)
	if answer, ok := errors.AsType[*textproto.Error](err); ok {
		e.Permanent = answer.Code/100 == 5 && answer.Code != 530 && answer.Code != 535 && answer.Code != 538
	}
	return e
}

// signInFailed leaves the text of the server out, which could repeat what it
// got.
func signInFailed(err error) *notify.SendError {
	if answer, ok := errors.AsType[*textproto.Error](err); ok {
		return failed(fmt.Sprintf("the server refused the sign-in with status %d", answer.Code), nil)
	}
	return failed("sign in", err)
}

// SMTP has no field for the time to wait. Servers that limit or greylist
// write it into their answer, such as "try again in 300 seconds".
var waitText = regexp.MustCompile(`(?i)\bin (\d{1,5}) ?(s|sec|seconds?|min|minutes?)\b`)

func askedWait(answer string) time.Duration {
	found := waitText.FindStringSubmatch(answer)
	if found == nil {
		return 0
	}
	count, _ := strconv.Atoi(found[1]) // at most five digits
	unit := time.Second
	if strings.HasPrefix(strings.ToLower(found[2]), "m") {
		unit = time.Minute
	}
	return min(time.Duration(count)*unit, maxWait)
}

// compose writes the mail with its headers.
func (c *Channel) compose(id string, m notify.Message) []byte {
	content := Render(m.Content, c.settings.Installation)
	var b bytes.Buffer
	parts := multipart.NewWriter(&b)
	header := func(name, value string) { fmt.Fprintf(&b, "%s: %s\r\n", name, value) }
	header("From", (&mail.Address{Name: "Excubitor", Address: c.settings.From}).String())
	header("To", (&mail.Address{Address: m.Recipient}).String())
	header("Subject", encodeSubject(content.Subject))
	header("Date", c.clock.Now().UTC().Format(time.RFC1123Z))
	header("Message-ID", id)
	if m.Thread != "" {
		// No mail has this identifier. Mail programs put those together that
		// refer to the same one.
		thread := "<alert-group." + m.Thread + "@" + c.domain + ">"
		header("In-Reply-To", thread)
		header("References", thread)
	}
	header("Auto-Submitted", "auto-generated") // no answer from somebody on holiday
	header("MIME-Version", "1.0")
	header("Content-Type", `multipart/alternative; boundary="`+parts.Boundary()+`"`)
	b.WriteString("\r\n")
	for _, part := range []struct{ kind, text string }{{"plain", content.Text}, {"html", content.HTML}} {
		// Writing to a buffer cannot fail.
		w, _ := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {"text/" + part.kind + "; charset=utf-8"},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		encoded := quotedprintable.NewWriter(w)
		_, _ = encoded.Write([]byte(part.text))
		_ = encoded.Close()
	}
	_ = parts.Close()
	return b.Bytes()
}

// encodeSubject writes a subject that is not ASCII as encoded words (RFC
// 2047), each on a line of its own. A subject that looks like one is encoded
// too, or a payload could hide in it what Render has taken out.
func encodeSubject(subject string) string {
	ascii := strings.IndexFunc(subject, func(r rune) bool { return r >= utf8.RuneSelf }) < 0
	if ascii && !strings.Contains(subject, "=?") {
		return subject
	}
	const most = 45 // bytes in one word, which may have 75 characters
	var words []string
	for subject != "" {
		end := min(len(subject), most)
		for end < len(subject) && !utf8.RuneStart(subject[end]) {
			end--
		}
		words = append(words, "=?utf-8?b?"+base64.StdEncoding.EncodeToString([]byte(subject[:end]))+"?=")
		subject = subject[end:]
	}
	return strings.Join(words, "\r\n ")
}
