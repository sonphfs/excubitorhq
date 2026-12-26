// SPDX-License-Identifier: Apache-2.0

// Package fakesmtp imitates a mail server. It keeps every mail, fails on
// demand, and never sends anything on (backlog task EXC-217).
package fakesmtp

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/textproto"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Options say what the server asks for.
type Options struct {
	Username, Password string      // if set, a client has to sign in
	TLS                *tls.Config // offers STARTTLS
	OnlyTLS            bool        // TLS from the first byte
}

// Mail is one that the server has accepted.
type Mail struct {
	From, To string // of the envelope
	Header   mail.Header
	Subject  string // decoded
	Text     string // the plain text part, with "\n" at the end of a line
	HTML     string
	Raw      string
	Secure   bool // it came over TLS
}

// Fault is the answer to the next time that a client sends a command.
type Fault struct {
	Command string // CONNECT, EHLO, AUTH, MAIL, RCPT, DATA, or BODY for the end of the mail
	Answer  string // for example "550 5.1.1 No such user"; empty to never answer
}

// Server is a mail server on a port of this machine.
type Server struct {
	Address string
	options Options

	mu     sync.Mutex
	mails  []Mail
	faults []Fault
	open   map[net.Conn]bool // nil at the end
}

// New starts a server that runs until the end of the test.
func New(t testing.TB, o Options) *Server {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Address: listener.Addr().String(), options: o, open: map[net.Conn]bool{}}
	var running sync.WaitGroup
	running.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			// Taken here, so that it meets the connections in their order.
			greeting := s.fault("CONNECT")
			s.mu.Lock()
			if s.open == nil {
				_ = conn.Close()
			} else {
				s.open[conn] = true
				running.Go(func() { s.serve(conn, greeting) })
			}
			s.mu.Unlock()
		}
	})
	t.Cleanup(func() {
		_ = listener.Close()
		s.mu.Lock()
		for conn := range s.open {
			_ = conn.Close()
		}
		s.open = nil
		s.mu.Unlock()
		running.Wait()
	})
	return s
}

// Mails returns those accepted so far, oldest first.
func (s *Server) Mails() []Mail {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.mails)
}

// Inject queues a fault.
func (s *Server) Inject(f Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = append(s.faults, f)
}

func (s *Server) fault(command string) *Fault {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, f := range s.faults {
		if f.Command == command {
			s.faults = slices.Delete(s.faults, i, i+1)
			return &f
		}
	}
	return nil
}

func (s *Server) serve(plain net.Conn, greeting *Fault) {
	defer func() {
		_ = plain.Close()
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.open, plain)
	}()
	conn, secure := plain, false
	if s.options.OnlyTLS {
		conn, secure = tls.Server(plain, s.options.TLS), true
	}
	in := textproto.NewReader(bufio.NewReader(conn))
	// answer returns false if the command failed.
	reply := func(f *Fault, normal string) bool {
		if f != nil {
			if f.Answer == "" {
				_, _ = io.Copy(io.Discard, conn) // until the client gives up
				return false
			}
			fmt.Fprintf(conn, "%s\r\n", f.Answer)
			return false
		}
		fmt.Fprintf(conn, "%s\r\n", normal)
		return true
	}
	answer := func(command, normal string) bool { return reply(s.fault(command), normal) }
	if !reply(greeting, "220 fake.example ESMTP") {
		return
	}
	var m Mail
	signedIn := s.options.Username == ""
	for {
		line, err := in.ReadLine()
		if err != nil {
			return
		}
		command, rest, _ := strings.Cut(line, " ")
		switch command = strings.ToUpper(command); command {
		case "EHLO":
			lines := []string{"fake.example", "8BITMIME"}
			if s.options.TLS != nil && !secure {
				lines = append(lines, "STARTTLS")
			}
			if s.options.Username != "" {
				lines = append(lines, "AUTH PLAIN")
			}
			answer(command, "250-"+strings.Join(lines, "\r\n250-")+"\r\n250 HELP")
		case "STARTTLS":
			fmt.Fprint(conn, "220 go ahead\r\n")
			conn, secure = tls.Server(plain, s.options.TLS), true
			in = textproto.NewReader(bufio.NewReader(conn))
		case "AUTH":
			want := "PLAIN " + base64.StdEncoding.EncodeToString([]byte("\x00"+s.options.Username+"\x00"+s.options.Password))
			if rest != want {
				// A careless server could repeat what it got.
				fmt.Fprintf(conn, "535 5.7.8 Wrong password %s\r\n", s.options.Password)
				continue
			}
			signedIn = answer(command, "235 welcome")
		case "MAIL", "RCPT":
			if !signedIn {
				fmt.Fprint(conn, "530 5.7.0 Authentication required\r\n")
				continue
			}
			address := rest[strings.Index(rest, "<")+1 : strings.LastIndex(rest, ">")]
			if !answer(command, "250 ok") {
				continue
			}
			if command == "MAIL" {
				m = Mail{From: address, Secure: secure}
			} else {
				m.To = address
			}
		case "DATA":
			if !answer(command, "354 go on") {
				continue
			}
			raw, err := in.ReadDotBytes()
			if err != nil {
				return
			}
			if err := m.read(string(raw)); err != nil {
				fmt.Fprintf(conn, "554 5.6.0 %s\r\n", err)
				continue
			}
			// It counts before the answer: the client may ask at once.
			s.mu.Lock()
			broken := slices.ContainsFunc(s.faults, func(f Fault) bool { return f.Command == "BODY" })
			if !broken {
				s.mails = append(s.mails, m)
			}
			s.mu.Unlock()
			answer("BODY", "250 queued")
		case "QUIT":
			fmt.Fprint(conn, "221 bye\r\n")
			return
		default:
			fmt.Fprint(conn, "502 not implemented\r\n")
		}
	}
}

// read takes a mail apart like a mail program.
func (m *Mail) read(raw string) error {
	parsed, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		return err
	}
	m.Raw, m.Header = raw, parsed.Header
	if m.Subject, err = new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject")); err != nil {
		return err
	}
	kind, parameters, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/alternative" {
		return fmt.Errorf("the type is %q: %w", kind, err)
	}
	parts := multipart.NewReader(parsed.Body, parameters["boundary"])
	for {
		part, err := parts.NextPart() // decodes quoted-printable
		if err == io.EOF {            //nolint:errorlint // documented to be exactly this
			return nil
		}
		if err != nil {
			return err
		}
		content, err := io.ReadAll(part)
		if err != nil {
			return err
		}
		text := strings.ReplaceAll(string(content), "\r\n", "\n")
		if strings.HasPrefix(part.Header.Get("Content-Type"), "text/html") {
			m.HTML = text
		} else {
			m.Text = text
		}
	}
}
