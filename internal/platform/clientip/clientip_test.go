// SPDX-License-Identifier: Apache-2.0

package clientip

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOf(t *testing.T) {
	const proxies = "10.0.0.0/8, 192.0.2.7,fd00::/16"
	for _, tt := range []struct {
		name, proxies, from string
		forwarded           []string
		want                string
	}{
		{"no proxy", proxies, "203.0.113.5:4000", nil, "203.0.113.5"},
		{"AC-N15-05: a sender that is no proxy", proxies, "203.0.113.5:4000", []string{"198.51.100.1"}, "203.0.113.5"},
		{"nobody is trusted", "", "10.0.0.1:4000", []string{"198.51.100.1"}, "10.0.0.1"},
		{"a proxy", proxies, "10.0.0.1:4000", []string{"198.51.100.1"}, "198.51.100.1"},
		{"two proxies", proxies, "10.0.0.1:4000", []string{"198.51.100.1, 192.0.2.7"}, "198.51.100.1"},
		{"what the sender made up", proxies, "10.0.0.1:4000", []string{"1.1.1.1, 198.51.100.1"}, "198.51.100.1"},
		{"in two headers", proxies, "10.0.0.1:4000", []string{"1.1.1.1", "198.51.100.1"}, "198.51.100.1"},
		{"a proxy without the header", proxies, "10.0.0.1:4000", nil, "10.0.0.1"},
		{"only proxies", proxies, "10.0.0.1:4000", []string{"10.0.0.2, 10.0.0.3"}, "10.0.0.2"},
		{"no address", proxies, "10.0.0.1:4000", []string{"198.51.100.1, unknown, 10.0.0.3"}, "10.0.0.3"},
		{"with a port", proxies, "10.0.0.1:4000", []string{"198.51.100.1:55"}, "198.51.100.1"},
		{"IPv6", proxies, "[fd00::1]:4000", []string{"2001:db8::5"}, "2001:db8::5"},
		{"IPv6 with a port", proxies, "[fd00::1]:4000", []string{"[2001:db8::5]:55"}, "2001:db8::5"},
		{"IPv4 inside of IPv6", proxies, "[::ffff:10.0.0.1]:4000", []string{"::ffff:198.51.100.1"}, "198.51.100.1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := Parse(tt.proxies)
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(http.MethodPost, "/", nil)
			r.RemoteAddr = tt.from
			for _, value := range tt.forwarded {
				r.Header.Add(header, value)
			}
			if got := p.Of(r).String(); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestUnknown(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.RemoteAddr = "10.0.0.1:4000"
	if _, unknown := Proxies(nil).Unknown(r); unknown {
		t.Error("a sender without the header is a proxy")
	}
	r.Header.Set(header, "198.51.100.1")
	if proxy, unknown := Proxies(nil).Unknown(r); !unknown || proxy.String() != "10.0.0.1" {
		t.Errorf("%s, %t; want 10.0.0.1 as an unknown proxy", proxy, unknown)
	}
	known, _ := Parse("10.0.0.1")
	if _, unknown := known.Unknown(r); unknown {
		t.Error("a known proxy is unknown")
	}
}

func TestParseRefuses(t *testing.T) {
	for _, text := range []string{"proxy.example.com", "10.0.0.0/33", "0.0.0.0/0", "::/0", "10.0.0.1:80"} {
		if p, err := Parse(text); err == nil {
			t.Errorf("%s became %v", text, p)
		}
	}
}

func TestKey(t *testing.T) {
	for text, want := range map[string]string{"198.51.100.1": "198.51.100.1", "2001:db8:1:2:3::4": "2001:db8:1:2::/64"} {
		address, _ := parse(text)
		if got := Key(address); got != want {
			t.Errorf("%s: %s, want %s", text, got, want)
		}
	}
}
