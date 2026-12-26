// SPDX-License-Identifier: Apache-2.0

package email

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
)

// mailpitVariable names the host of a Mailpit server with its usual ports.
const mailpitVariable = "EXCUBITOR_TEST_MAILPIT_HOST"

// A mail reaches a mailbox that this project has not written (EXC-217).
func TestAMailReachesAMailbox(t *testing.T) {
	host := os.Getenv(mailpitVariable)
	if host == "" {
		t.Skip(mailpitVariable + " is not set")
	}
	content := notify.Content{Head: "FIRING critical", Title: "ディスク <b>🔥</b>", Labels: []notify.Field{{Name: "host", Value: "a&b"}}}
	channel := New(Settings{Address: host + ":1025", Security: None, From: "pager@example.org", Installation: "pager.example"}, clock.NewSystem())
	id, err := channel.Send(t.Context(), notify.Message{Recipient: recipient, Content: content, Thread: "g1"})
	if err != nil {
		t.Fatal(err)
	}

	get := func(path string, answer any) {
		t.Helper()
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+host+":8025/api/v1/"+path, nil) //nolint:gosec // the host comes from whoever runs the test
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request) //nolint:gosec // see above
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if err := json.NewDecoder(response.Body).Decode(answer); err != nil {
			t.Fatal(err)
		}
	}
	var box struct {
		Messages []struct{ ID, MessageID string }
	}
	get("messages", &box)
	for _, m := range box.Messages {
		if "<"+m.MessageID+">" != id {
			continue
		}
		var got struct {
			Subject, Text, HTML string
			From                struct{ Name, Address string }
			To                  []struct{ Address string }
		}
		var headers map[string][]string
		get("message/"+m.ID, &got)
		get("message/"+m.ID+"/headers", &headers)
		want := Render(content, "pager.example")
		unix := strings.NewReplacer("\r\n", "\n").Replace
		if got.Subject != want.Subject || unix(got.Text) != want.Text || unix(got.HTML) != want.HTML {
			t.Errorf("the mailbox shows %+v, want %+v", got, want)
		}
		if got.From.Name != "Excubitor" || got.From.Address != "pager@example.org" || len(got.To) != 1 || got.To[0].Address != recipient {
			t.Errorf("addresses %+v", got)
		}
		if thread := headers["References"]; len(thread) != 1 || thread[0] != "<alert-group.g1@example.org>" {
			t.Errorf("headers %v", headers)
		}
		return
	}
	t.Errorf("the mail %s is not in the mailbox: %+v", id, box)
}
