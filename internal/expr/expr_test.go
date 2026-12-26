// SPDX-License-Identifier: Apache-2.0

package expr

import (
	"errors"
	"maps"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

func read(t *testing.T, expression, payload string) (Alert, error) {
	t.Helper()
	m, err := Compile(expression)
	if err != nil {
		t.Fatalf("%s: %v", expression, err)
	}
	return m.Read(t.Context(), []byte(payload))
}

func TestRead(t *testing.T) {
	long := strings.Repeat("x", 300)
	for _, tt := range []struct {
		name, expression, payload string
		want                      Alert
	}{
		{
			"every field", `Alert{title: payload.name, severity: "Warning", status: payload.state, labels: {"host": payload.host}, fingerprint: payload.id}`,
			`{"name":" Disk is full ","state":"RESOLVED","host":"db-1","id":"abc"}`,
			Alert{"Disk is full", Warning, Resolved, map[string]string{"host": "db-1"}, "abc"},
		},
		{
			"defaults are loud", `Alert{title: "x", severity: "P5", status: "ok", fingerprint: "f"}`, `{}`,
			Alert{"x", Critical, Firing, nil, "f"},
		},
		{
			"optional fields", `Alert{title: payload.?a.?b.orValue("nothing"), fingerprint: "f"}`, `{"a":{}}`,
			Alert{"nothing", Critical, Firing, nil, "f"},
		},
		{
			"numbers", `Alert{title: string(payload[0]) + " " + string(payload[1]), fingerprint: string(payload[1] > payload[0])}`, `[1234567890123456789, 1.5]`,
			Alert{"1234567890123456789 1.5", Critical, Firing, nil, "false"},
		},
		{
			"labels of any type", `cel.bind(l, payload.labels, Alert{title: "x", labels: l.transformMap(k, v, k != "skip", string(v)), fingerprint: "f"})`,
			`{"labels":{"port":8080,"up":true,"skip":"me"}}`,
			Alert{"x", Critical, Firing, map[string]string{"port": "8080", "up": "true"}, "f"},
		},
		{
			"a zero byte", `Alert{title: payload, labels: {payload: payload}, fingerprint: payload}`, `"a\u0000b\u0000"`,
			Alert{"ab", Critical, Firing, map[string]string{"ab": "ab"}, "ab"},
		},
		{
			"a long fingerprint", `Alert{title: "x", fingerprint: payload}`, `"` + long + `"`,
			Alert{"x", Critical, Firing, nil, hash(long)},
		},
		{"a condition", `payload.ok ? Alert{title: "good", fingerprint: "f"} : Alert{title: "bad", fingerprint: "f"}`, `{"ok":false}`, Alert{"bad", Critical, Firing, nil, "f"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := read(t, tt.expression, tt.payload)
			if err != nil {
				t.Fatal(err)
			}
			if got.Labels == nil {
				t.Error("no labels must be an empty object in JSON")
			}
			if !maps.Equal(got.Labels, tt.want.Labels) {
				t.Errorf("labels %v, want %v", got.Labels, tt.want.Labels)
			}
			got.Labels, tt.want.Labels = nil, nil
			if got.Title != tt.want.Title || got.Severity != tt.want.Severity || got.Status != tt.want.Status || got.Fingerprint != tt.want.Fingerprint {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDefaultFingerprint(t *testing.T) {
	of := func(expression string) string {
		t.Helper()
		a, err := read(t, expression, `{}`)
		if err != nil {
			t.Fatal(err)
		}
		return a.Fingerprint
	}
	a := of(`Alert{title: "80% full", labels: {"host": "a", "disk": "b"}}`)
	if b := of(`Alert{title: "90% full", severity: "info", labels: {"disk": "b", "host": "a"}}`); a != b {
		t.Error("the same labels must give the same fingerprint")
	}
	seen := map[string]bool{a: true}
	for _, expression := range []string{
		`Alert{title: "x", labels: {"host": "a"}}`,
		`Alert{title: "x", labels: {"hosta": ""}}`,
		`Alert{title: "x", labels: {"host": "adisk", "": "b"}}`,
		`Alert{title: "x"}`,
		`Alert{title: "y"}`,
	} {
		f := of(expression)
		if len(f) != 64 || seen[f] {
			t.Errorf("%s: the fingerprint %q is not new", expression, f)
		}
		seen[f] = true
	}
}

func TestCompileSaysWhereTheMistakeIs(t *testing.T) {
	for _, tt := range []struct {
		expression   string
		line, column int
		reason       string
	}{
		{``, 1, 1, "Syntax error"},
		{`Alert{title: payload.title`, 1, 27, "Syntax error"},
		{"Alert{\n  title: payload.title,\n  severity: other,\n}", 3, 13, "undeclared reference to 'other'"},
		{`Alert{titel: "x"}`, 1, 12, "undefined field 'titel'"},
		{`Alert{title: 5}`, 1, 12, "expected type"},
		{`Alert{title: readFile("/etc/passwd")}`, 1, 22, "undeclared reference to 'readFile'"},
		{`payload.title`, 1, 1, "must be an Alert{...}, not dyn"},
		{`"text"`, 1, 1, "must be an Alert{...}, not string"},
	} {
		_, err := Compile(tt.expression)
		mistake, ok := errors.AsType[*CompileError](err)
		if !ok || mistake.Line != tt.line || mistake.Column != tt.column || !strings.Contains(mistake.Reason, tt.reason) {
			t.Errorf("%q: got %v, want line %d, column %d: %s", tt.expression, err, tt.line, tt.column, tt.reason)
		}
	}
}

func TestReadSaysWhatIsWrong(t *testing.T) {
	for _, tt := range []struct{ expression, payload, want string }{
		{`Alert{title: payload.title}`, `{}`, "no such key: title"},
		{`Alert{title: payload.title}`, `{"title":5}`, "from 'int' to string"},
		{`Alert{title: payload.title}`, `{"title":" "}`, "no title"},
		{`Alert{severity: "info"}`, `{}`, "no title"},
		{`Alert{title: payload.title}`, `not json`, "not valid JSON"},
		{`Alert{title: payload.title}`, ``, "not valid JSON"},
		{`Alert{title: payload.title}`, `{"title":"x"} {}`, "more text"},
		{`Alert{title: payload[payload.k]}`, `{"k":"a\u0000b"}`, "no such key: ab"},
		{`Alert{title: payload[payload.k]}`, `{"k":"` + strings.Repeat("é", 400) + `"}`, "éé [cut]"},
		{`Alert{title: "x"}`, `[1e999]`, "too large"},
		{`Alert{title: "x", labels: payload}`, `{"a":{"b":1}}`, "string"},
	} {
		_, err := read(t, tt.expression, tt.payload)
		if err == nil || !strings.Contains(err.Error(), tt.want) || utf8.RuneCountInString(err.Error()) > maxReason {
			t.Errorf("%s of %s: got the error %v, want %q", tt.expression, tt.payload, err, tt.want)
		}
	}
}

func TestCache(t *testing.T) {
	var c Cache
	var running sync.WaitGroup
	for range 8 {
		running.Go(func() {
			m, err := c.Compile(`Alert{title: payload}`)
			if err != nil {
				t.Error(err)
				return
			}
			if a, err := m.Read(t.Context(), []byte(`"x"`)); err != nil || a.Title != "x" {
				t.Errorf("got %+v, %v", a, err)
			}
		})
	}
	running.Wait()
	first, _ := c.Compile(`Alert{title: payload}`)
	if again, _ := c.Compile(`Alert{title: payload}`); again != first {
		t.Error("compiled twice")
	}
	if _, err := c.Compile(`mistake`); err == nil {
		t.Error("no error")
	}
	if _, err := c.Compile(`mistake`); err == nil {
		t.Error("the second time has no error")
	}
	for len(c.compiled) < maxCached {
		c.compiled[strings.Repeat("x", len(c.compiled))] = result[Mapping]{}
	}
	if _, err := c.Compile(`Alert{title: "new"}`); err != nil || len(c.compiled) != 1 {
		t.Errorf("%d expressions, %v", len(c.compiled), err)
	}
}
