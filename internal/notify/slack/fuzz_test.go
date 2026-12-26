// SPDX-License-Identifier: Apache-2.0

package slack

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// Anybody can send a request to the address for Slack. Only one with the
// right signature is read, and whatever it says, reading it ends.
func FuzzReadRequest(f *testing.F) {
	const key = "signing secret"
	signed := func(timestamp string, body []byte) string {
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte("v0:" + timestamp + ":"))
		mac.Write(body)
		return "v0=" + hex.EncodeToString(mac.Sum(nil))
	}
	header := func(timestamp, signature string) http.Header {
		h := http.Header{}
		h.Set("X-Slack-Request-Timestamp", timestamp)
		h.Set("X-Slack-Signature", signature)
		return h
	}
	for _, body := range []string{
		`command=%2Fexcubitor&text=link+x&user_id=U1&user_name=ann`,
		`payload=%7B%22type%22%3A%22block_actions%22%2C%22user%22%3A%7B%22id%22%3A%22U1%22%7D%2C%22actions%22%3A%5B%7B%22action_id%22%3A%22excubitor_ack%22%2C%22value%22%3A%22x%22%7D%5D%7D`,
		`payload=%7B`, `%zz`, ``,
	} {
		f.Add("1700000000", signed("1700000000", []byte(body)), []byte(body))
		f.Add("", "v0=", []byte(body))
	}
	f.Fuzz(func(t *testing.T, timestamp, signature string, body []byte) {
		now := clock.NewSystem().Now().Unix()
		if at, err := strconv.ParseInt(timestamp, 10, 64); err != nil || at < now-600 || at > now+600 {
			// Too old, even with the right signature.
			for _, s := range []string{signature, signed(timestamp, body)} {
				if _, err := ReadRequest(header(timestamp, s), body, key); !errors.Is(err, ErrSignature) {
					t.Errorf("the timestamp %q is accepted: %v", timestamp, err)
				}
			}
		}
		fresh := strconv.FormatInt(now, 10)
		right := signed(fresh, body)
		if _, err := ReadRequest(header(fresh, signature), body, key); signature != right && !errors.Is(err, ErrSignature) {
			t.Errorf("the signature %q is accepted: %v", signature, err)
		}
		if _, err := ReadRequest(header(fresh, right), append([]byte("x"), body...), key); !errors.Is(err, ErrSignature) {
			t.Errorf("another body is accepted: %v", err)
		}
		request, err := ReadRequest(header(fresh, right), body, key)
		if errors.Is(err, ErrSignature) {
			t.Errorf("the right signature is refused: %v", err)
		}
		if request.Press != nil && request.Command != nil || err != nil && (request.Press != nil || request.Command != nil) {
			t.Errorf("the request is %+v with the error %v", request, err)
		}
	})
}
