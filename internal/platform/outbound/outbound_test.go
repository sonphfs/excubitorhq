// SPDX-License-Identifier: Apache-2.0

package outbound

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	open, err := ParsePrivate("10.1.0.0/16, 192.168.7.9,fd12:3456::/32, 100.64.0.0/10,")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		addresses     string
		closed, opens bool // allowed with no setting, and with the networks above
	}{
		{"1.1.1.1 149.154.167.220 172.15.0.1 172.32.0.1 11.0.0.1 2606:4700:4700::1111 ::ffff:1.1.1.1 64:ff9b::1.1.1.1", true, true},
		{"10.1.2.3 192.168.7.9 fd12:3456::1 100.64.0.1 ::ffff:10.1.2.3 64:ff9b::10.1.2.3", false, true},
		{"10.2.0.1 192.168.7.8 172.16.0.1 172.31.255.255 fd12:3457::1 fc00::1 ::ffff:10.2.0.1 192.0.2.1 198.18.0.1 2001:db8::1", false, false},
		{"127.0.0.1 127.8.8.8 ::1 ::ffff:127.0.0.1 64:ff9b::127.0.0.1 ::127.0.0.1", false, false},
		{"0.0.0.0 0.1.2.3 :: 169.254.1.1 fe80::1 fe80::1%eth0 224.0.0.1 ff02::1 255.255.255.255", false, false},
		// Metadata. 100.100.100.200 is inside a network that is open above.
		{"169.254.169.254 ::ffff:169.254.169.254 64:ff9b::a9fe:a9fe fd00:ec2::254 100.100.100.200 168.63.129.16 192.0.0.192 fd20:ce::254", false, false},
		{"2002:7f00:1:: 2001:0:1::1 fec0::1 4000::1", false, false},
	} {
		for text := range strings.FieldsSeq(tt.addresses) {
			address := netip.MustParseAddr(text)
			for p, want := range map[*Policy]bool{{}: tt.closed, {Private: open}: tt.opens} {
				if err := p.Check(address); (err == nil) != want || err != nil && !errors.Is(err, ErrBlocked) {
					t.Errorf("%s with %v: %v", text, p.Private, err)
				}
			}
		}
	}
}

func TestParsePrivate(t *testing.T) {
	if list, err := ParsePrivate(" "); err != nil || list != nil {
		t.Errorf("nothing: %v, %v", list, err)
	}
	for _, text := range []string{"0.0.0.0/0", "::/0", "10.0.0.0/7", "127.0.0.1", "127.0.0.0/8", "::1", "169.254.169.254", "8.8.8.8", "10.0.0.0/33", "ntfy.local", "fe80::1%eth0"} {
		if list, err := ParsePrivate(text); err == nil {
			t.Errorf("%s was accepted as %v", text, list)
		}
	}
}

func get(t *testing.T, client *http.Client, url string) (status int, err error) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, err
	}
	_ = response.Body.Close()
	return response.StatusCode, nil
}

// AC-N14-01, with real connections.
func TestAnOrdinaryClientReachesNoServerHere(t *testing.T) {
	var reached atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	defer server.Close()
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	client := New(Policy{}, 5*time.Second)
	for _, host := range []string{"127.0.0.1", "localhost", "2130706433", "0.0.0.0", "[::ffff:127.0.0.1]", "169.254.169.254", "10.0.0.1", "192.168.0.1"} {
		if _, err := get(t, client, "http://"+host+":"+port); err == nil || host != "2130706433" && !errors.Is(err, ErrBlocked) {
			t.Errorf("%s: %v", host, err)
		}
	}
	if reached.Load() != 0 {
		t.Error("the server got a request")
	}
	if _, err := get(t, New(Policy{Loopback: true}, 5*time.Second), server.URL); err != nil {
		t.Errorf("the client of a test: %v", err)
	}
}

// AC-N14-02: DNS rebinding. Loopback stands for a public address here.
func TestANameThatChangesIsCheckedAtEachConnection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	var answer atomic.Pointer[netip.Addr]
	name := func(address string) { a := netip.MustParseAddr(address); answer.Store(&a) }
	client := newClient(Policy{Loopback: true}, 5*time.Second, nameServer(t, &answer))

	url := "http://rebinding.example.:" + port
	name("127.0.0.1")
	if _, err := get(t, client, url); err != nil {
		t.Fatalf("while the name is harmless: %v", err)
	}
	client.CloseIdleConnections()
	for _, address := range []string{"10.0.0.1", "169.254.169.254"} {
		name(address)
		if _, err := get(t, client, url); !errors.Is(err, ErrBlocked) || !strings.Contains(err.Error(), address) {
			t.Errorf("after the name moved to %s: %v", address, err)
		}
	}
}

// AC-N14-03
func TestNoRedirectIsFollowed(t *testing.T) {
	var target atomic.Value
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Redirect(w, r, target.Load().(string), http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	client := New(Policy{Loopback: true}, 5*time.Second)
	for i, url := range []string{"http://10.0.0.1/", "http://169.254.169.254/latest/meta-data/", server.URL + "/again"} {
		target.Store(url)
		status, err := get(t, client, server.URL)
		if err != nil || status != http.StatusTemporaryRedirect || int(requests.Load()) != i+1 {
			t.Errorf("to %s: status %d, %v, %d requests", url, status, err, requests.Load())
		}
	}
}

func TestTheProxyOfTheEnvironmentIsIgnored(t *testing.T) {
	if transport := New(Policy{}, time.Second).Transport.(*http.Transport); transport.Proxy != nil {
		t.Error("the client uses a proxy, whose connections nobody checks")
	}
}

// nameServer answers each question for an IPv4 address with the present
// answer, and every other question with nothing.
func nameServer(t *testing.T, answer *atomic.Pointer[netip.Addr]) *net.Resolver {
	t.Helper()
	conn, err := (&net.ListenConfig{}).ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buffer := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFrom(buffer)
			if err != nil {
				return
			}
			question := buffer[12:n]
			end := strings.IndexByte(string(question), 0) + 5 // the name, its type and its class
			reply := append([]byte{buffer[0], buffer[1], 0x81, 0x80, 0, 1, 0, 0, 0, 0, 0, 0}, question[:end]...)
			if question[end-3] == 1 { // type A
				reply[7] = 1
				address := answer.Load().As4()
				reply = append(reply, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 0, 0, 4)
				reply = append(reply, address[:]...)
			}
			_, _ = conn.WriteTo(reply, from)
		}
	}()
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", conn.LocalAddr().String())
	}}
}
