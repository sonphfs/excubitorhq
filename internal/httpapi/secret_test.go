// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/platform/secret"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// answersWithSecret lists the fields of an answer whose name sounds like a
// secret. The request itself makes the value, which is shown once. There are
// two exceptions: whoever reads the CSRF token has the session already, and
// the codes of getOnCall and applyConfiguration name a warning. A new entry
// needs a reason as good (ADR-0020).
var answersWithSecret = []string{
	"applyConfiguration code",
	"applyConfiguration token",
	"createApiToken token",
	"createIntegrationToken token",
	"createServiceToken token",
	"createSession csrf_token",
	"createSlackLinkCode code",
	"createTelegramLinkCode code",
	"getOnCall code",
	"getSession csrf_token",
}

var soundsSecret = regexp.MustCompile(`(^|_)(token|secret|password|passphrase|credentials?|key|hash|code)$`)

// AC-N16-02: whether a secret is set may be read, the secret may not.
func TestTheSpecShowsNoStoredSecret(t *testing.T) {
	s := readSpec(t)
	var found []string
	var walk func(operation string, schema any)
	walk = func(operation string, value any) {
		schema, _ := value.(map[string]any)
		if ref, ok := schema["$ref"]; ok {
			schema = s.resolve(operation, ref)
		}
		properties, _ := schema["properties"].(map[string]any)
		for _, name := range keys(properties) {
			if soundsSecret.MatchString(name) {
				found = append(found, operation+" "+name)
			}
			walk(operation, properties[name])
		}
		if items, ok := schema["items"]; ok {
			walk(operation, items)
		}
	}
	paths, _ := s.root["paths"].(map[string]any)
	for _, path := range keys(paths) {
		operations, _ := paths[path].(map[string]any)
		for _, method := range keys(operations) {
			operation, _ := operations[method].(map[string]any)
			id, _ := operation["operationId"].(string)
			responses, _ := operation["responses"].(map[string]any)
			for _, status := range keys(responses) {
				if status >= "400" { // problem details, whose code is no secret
					continue
				}
				response, _ := responses[status].(map[string]any)
				if ref, ok := response["$ref"]; ok {
					response = s.resolve(id, ref)
				}
				content, _ := response["content"].(map[string]any)
				media, _ := content["application/json"].(map[string]any)
				walk(id, media["schema"])
			}
		}
	}
	slices.Sort(found)
	if found = slices.Compact(found); !slices.Equal(found, answersWithSecret) {
		t.Errorf("fields that sound secret: %q\nwant %q", found, answersWithSecret)
	}
}

// Reads everything that has a fixed address.
func TestNoAnswerHoldsAStoredSecret(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	ctx, org := t.Context(), store.Default.OrganizationID
	keys, err := secret.ParseKeys(secret.NewKey(), "")
	if err != nil {
		t.Fatal(err)
	}
	const value = "987654:a-made-up-bot-token"
	place := secret.Place{OrganizationID: org, Name: "bot"}
	if err := f.store.SetSecret(ctx, keys, org, place.Name, []byte(value), at); err != nil {
		t.Fatal(err)
	}
	if got, err := f.store.Secret(ctx, keys, org, place.Name); err != nil || string(got) != value {
		t.Fatalf("the secret is %q, %v", got, err)
	}
	raw, _, err := f.store.CreateAPIToken(ctx, org, f.admin.ID, "x", at)
	if err != nil {
		t.Fatal(err)
	}
	hidden := []string{value, base64.StdEncoding.EncodeToString([]byte(value)), hex.EncodeToString([]byte(value)), keys.ID(), raw}

	s := readSpec(t)
	paths, _ := s.root["paths"].(map[string]any)
	read := 0
	for path := range paths {
		operations, _ := paths[path].(map[string]any)
		if operations["get"] == nil || strings.Contains(path, "{") {
			continue
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, f.url+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
		answer, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(answer.Body)
		answer.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if answer.StatusCode == http.StatusOK {
			read++
		}
		for _, text := range hidden {
			if strings.Contains(string(body), text) {
				t.Errorf("GET %s shows a secret: %s", path, body)
			}
		}
	}
	if read < 5 {
		t.Errorf("only %d answers were read", read)
	}
}
