// SPDX-License-Identifier: Apache-2.0

package expr

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

// Anybody with a token can send any payload. Whatever it is, a preset makes
// a sound alert of it or says why not, with a bounded amount of memory. The
// saved inputs are in testdata/fuzz, and every test run tries them.

func FuzzGeneric(f *testing.F)      { fuzzPreset(f, "generic") }
func FuzzAlertmanager(f *testing.F) { fuzzPreset(f, "alertmanager") }
func FuzzGrafana(f *testing.F)      { fuzzPreset(f, "grafana") }

func fuzzPreset(f *testing.F, name string) {
	expression, _ := Preset(name)
	mapping, err := Compile(expression)
	if err != nil {
		f.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join("presets", name, "*.payload.json"))
	if err != nil || len(files) == 0 {
		f.Fatalf("no payload to begin with: %v", err)
	}
	for _, file := range files {
		payload, err := os.ReadFile(file)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(payload)
	}
	f.Fuzz(func(t *testing.T, payload []byte) {
		before := allocated()
		alert, err := mapping.Read(t.Context(), payload)
		if used, limit := allocated()-before, uint64(8<<20+1000*len(payload)); used > limit {
			t.Fatalf("%d bytes of payload took %d bytes of memory, more than %d", len(payload), used, limit)
		}
		checkAlert(t, alert, err)
		if again, second := mapping.Read(t.Context(), payload); !reflect.DeepEqual(alert, again) || (err == nil) != (second == nil) {
			t.Errorf("the same payload gives %+v, %v and then %+v, %v", alert, err, again, second)
		}
	})
}

// allocated returns how much memory was ever taken. It says more about one
// payload than what is in use, which depends on the garbage collector.
func allocated() uint64 {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats.TotalAlloc
}

var sound = regexp.MustCompile(`^(critical|warning|info) (firing|resolved)$`)

// checkAlert checks what the database and the channels rely on.
func checkAlert(t *testing.T, a Alert, err error) {
	t.Helper()
	text := func(what, value string, limit int) {
		t.Helper()
		if !utf8.ValidString(value) || strings.ContainsRune(value, 0) || utf8.RuneCountInString(value) > limit {
			t.Errorf("%s of %d bytes is not a sound text: %.200q", what, len(value), value)
		}
	}
	if err != nil {
		text("the reason", err.Error(), maxReason)
		if err.Error() == "" || !reflect.DeepEqual(a, Alert{}) {
			t.Errorf("the error %q comes with %+v", err, a)
		}
		return
	}
	text("the title", a.Title, maxTitle)
	text("the fingerprint", a.Fingerprint, maxFingerprint)
	if a.Title == "" || a.Fingerprint == "" || len(a.Fingerprint) > maxFingerprint || !sound.MatchString(a.Severity+" "+a.Status) || len(a.Labels) > maxLabels {
		t.Errorf("the alert is %+v", a)
	}
	for name, value := range a.Labels {
		text("the name of a label", name, maxLabelName)
		text("the value of a label", value, maxLabelValue)
	}
}
