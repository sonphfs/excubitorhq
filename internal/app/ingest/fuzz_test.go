// SPDX-License-Identifier: Apache-2.0

package ingest

import (
	"encoding/json"
	"strings"
	"testing"
)

// The check of the depth reads JSON in its own simple way. It must agree with
// a real parser: a payload that it lets through must not be deeper, and one
// that is flat must not be refused.
func FuzzTooDeep(f *testing.F) {
	for _, payload := range []string{
		`{"title":"x"}`, "\n [1]", `"[[["`, `{"a\"[":"\\"}`,
		strings.Repeat("[", maxDepth) + strings.Repeat("]", maxDepth),
		strings.Repeat(`{"a":`, maxDepth+1) + "1" + strings.Repeat("}", maxDepth+1),
	} {
		f.Add([]byte(payload))
	}
	f.Fuzz(func(t *testing.T, payload []byte) {
		refused := tooDeep(payload)
		if !json.Valid(payload) {
			return // the engine says why
		}
		if deep := depth(t, payload) > maxDepth; refused != deep {
			t.Errorf("deeper than %d: %t, refused: %t", maxDepth, deep, refused)
		}
	})
}

func depth(t *testing.T, payload []byte) (deepest int) {
	t.Helper()
	decoder, now := json.NewDecoder(strings.NewReader(string(payload))), 0
	for {
		token, err := decoder.Token()
		if err != nil {
			return deepest // the end
		}
		switch token {
		case json.Delim('{'), json.Delim('['):
			now++
			deepest = max(deepest, now)
		case json.Delim('}'), json.Delim(']'):
			now--
		}
	}
}
