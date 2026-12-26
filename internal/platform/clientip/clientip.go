// SPDX-License-Identifier: Apache-2.0

// Package clientip finds out which machine has sent a request, also when it
// came through a proxy.
package clientip

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

const header = "X-Forwarded-For"

// Proxies are the machines whose X-Forwarded-For is true. Anybody else can
// write into it what they like.
type Proxies []netip.Prefix

// Parse reads networks and single addresses, separated by commas.
func Parse(text string) (Proxies, error) {
	var list Proxies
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
		if prefix.Bits() == 0 {
			return nil, errors.New("every address would be a proxy")
		}
		list = append(list, prefix.Masked())
	}
	return list, nil
}

func (p Proxies) has(address netip.Addr) bool {
	return slices.ContainsFunc(p, func(known netip.Prefix) bool { return known.Contains(address) })
}

// Of returns the address that a request comes from: that of the connection,
// or if it is a known proxy, the last one in X-Forwarded-For that is none.
// Each proxy adds the address that it was called from at the end, so what
// stands before the first unknown one can be a lie.
func (p Proxies) Of(r *http.Request) netip.Addr {
	address := connection(r)
	if !p.has(address) {
		return address
	}
	hops := strings.Split(strings.Join(r.Header.Values(header), ","), ",")
	for _, hop := range slices.Backward(hops) {
		next, ok := parse(strings.TrimSpace(hop))
		if !ok {
			return address
		}
		if address = next; !p.has(address) {
			return address
		}
	}
	return address
}

// Unknown reports whether a request seems to come through a proxy that is
// not among p, and which one.
func (p Proxies) Unknown(r *http.Request) (proxy netip.Addr, unknown bool) {
	proxy = connection(r)
	return proxy, r.Header.Get(header) != "" && !p.has(proxy)
}

// Key names the sender behind an address. A single machine often has a whole
// /64 of IPv6 addresses.
func Key(address netip.Addr) string {
	if address.Is6() {
		if network, err := address.WithZone("").Prefix(64); err == nil {
			return network.String()
		}
	}
	return address.String()
}

func connection(r *http.Request) netip.Addr {
	address, _ := parse(r.RemoteAddr)
	return address
}

// parse also takes an address with a port, which some proxies add.
func parse(text string) (netip.Addr, bool) {
	if address, err := netip.ParseAddr(strings.Trim(text, "[]")); err == nil {
		return address.Unmap(), true
	}
	address, err := netip.ParseAddrPort(text)
	return address.Addr().Unmap(), err == nil
}
