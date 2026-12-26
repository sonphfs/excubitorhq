// SPDX-License-Identifier: Apache-2.0

// Package outbound makes the HTTP client for every request that the server
// sends to another machine. Such an address can come from a user, so the
// client does not reach the machine itself, the metadata service of a cloud
// or, unless the operator opens it, a private network (requirement N14).
package outbound

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"syscall"
	"time"
)

// ErrBlocked is in the error of a request to an address that is not allowed.
var ErrBlocked = errors.New("the address is blocked")

// private holds networks that an operator can open.
var private = prefixes(
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7",
	"100.64.0.0/10",                // shared by the customers of a provider, and used by VPNs
	"192.0.0.0/24", "192.0.2.0/24", // for protocols and for documents
	"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "2001:db8::/32", // for measurements and for documents
)

// never holds what nobody can open, also not as a part of a private network.
var never = prefixes(
	"0.0.0.0/8", "127.0.0.0/8", "169.254.0.0/16", "224.0.0.0/4", "240.0.0.0/4",
	// Metadata services of clouds that are not at a link-local address.
	"100.100.100.200/32", "168.63.129.16/32", "192.0.0.192/32", "fd00:ec2::/32", "fd20:ce::254/128",
	// IPv4 addresses inside IPv6 ones, of mechanisms that are out of use.
	"2001::/32", "2002::/16",
)

var (
	loopback = prefixes("127.0.0.0/8", "::1/128")
	public6  = netip.MustParsePrefix("2000::/3")
	nat64    = netip.MustParsePrefix("64:ff9b::/96")
)

func prefixes(texts ...string) []netip.Prefix {
	list := make([]netip.Prefix, len(texts))
	for i, text := range texts {
		list[i] = netip.MustParsePrefix(text)
	}
	return list
}

func contains(list []netip.Prefix, address netip.Addr) bool {
	return slices.ContainsFunc(list, func(p netip.Prefix) bool { return p.Contains(address) })
}

// Policy says which addresses may be reached besides the public ones.
type Policy struct {
	Private []netip.Prefix // parts of private networks; see ParsePrivate
	// Loopback is for tests, whose fakes run on the same machine. No setting
	// of the server turns it on.
	Loopback bool
}

// ParsePrivate reads networks and single addresses, separated by commas.
// Each must be in a private network, because anything else is either open
// already or never open.
func ParsePrivate(text string) ([]netip.Prefix, error) {
	var list []netip.Prefix
	for part := range strings.SplitSeq(text, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(part)
		if address, wrong := netip.ParseAddr(part); wrong == nil && address.Zone() == "" {
			prefix, err = netip.PrefixFrom(address, address.BitLen()), nil
		}
		if err != nil {
			return nil, fmt.Errorf("%q is not a network such as 10.1.0.0/16 and not an address", part)
		}
		prefix = prefix.Masked()
		if !slices.ContainsFunc(private, func(p netip.Prefix) bool { return p.Bits() <= prefix.Bits() && p.Contains(prefix.Addr()) }) {
			return nil, fmt.Errorf("%s is not inside a private network", prefix)
		}
		list = append(list, prefix)
	}
	return list, nil
}

// Check returns an ErrBlocked if the address may not be reached.
func (p Policy) Check(address netip.Addr) error {
	address = address.Unmap().WithZone("")
	if nat64.Contains(address) { // the network translates it into the IPv4 address at its end
		bytes := address.As16()
		address = netip.AddrFrom4([4]byte(bytes[12:]))
	}
	switch {
	case p.Loopback && contains(loopback, address):
		return nil
	case contains(never, address):
	case contains(private, address):
		if contains(p.Private, address) {
			return nil
		}
		return fmt.Errorf("%w: %s is in a private network that is not open", ErrBlocked, address)
	case address.Is4() || public6.Contains(address):
		return nil
	}
	return fmt.Errorf("%w: %s is never allowed", ErrBlocked, address)
}

// control is called with the address of each connection, after the name is
// resolved and before anything is sent. So it does not matter what a name
// resolved to at another time.
func (p Policy) control(_ context.Context, network, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil || !strings.HasPrefix(network, "tcp") {
		return fmt.Errorf("%w: %s %s", ErrBlocked, network, address)
	}
	return p.Check(target.Addr())
}

// New returns a client whose requests end after the timeout. It returns a
// redirect as the answer and does not follow it. It ignores the proxy settings
// of the environment, because a proxy would connect to an address that the
// client cannot check.
func New(p Policy, timeout time.Duration) *http.Client {
	return newClient(p, timeout, nil)
}

func newClient(p Policy, timeout time.Duration, resolver *net.Resolver) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext:         p.dialer(resolver).DialContext,
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        100,
			IdleConnTimeout:     90 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Dial opens a connection for a protocol other than HTTP, such as a
// WebSocket, with the same rules.
func (p Policy) Dial(ctx context.Context, network, address string) (net.Conn, error) {
	return p.dialer(nil).DialContext(ctx, network, address)
}

func (p Policy) dialer(resolver *net.Resolver) *net.Dialer {
	return &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, ControlContext: p.control, Resolver: resolver}
}
