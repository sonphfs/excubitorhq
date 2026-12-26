// SPDX-License-Identifier: Apache-2.0

package expr

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestPresets checks every preset with its recorded payloads. With
// EXCUBITOR_TEST_UPDATE=1 it writes the results, for a person to read.
//
// Requirement A2.
func TestPresets(t *testing.T) {
	level := regexp.MustCompile(`\A// Level: (core|community)\n`)
	for _, name := range Presets() {
		t.Run(name, func(t *testing.T) {
			if !regexp.MustCompile(`^[a-z][a-z0-9_]*$`).MatchString(name) {
				t.Error("the name must have lower-case letters, digits and underscores only")
			}
			expression, _ := Preset(name)
			if !level.MatchString(expression) {
				t.Error("the first line must be \"// Level: core\" or \"// Level: community\"")
			}
			mapping, err := Compile(expression)
			if err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob(filepath.Join("presets", name, "*.payload.json"))
			if err != nil || len(files) == 0 {
				t.Fatalf("a preset needs a recorded payload: %v", err)
			}
			for _, file := range files {
				payload, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				alert, err := mapping.Read(t.Context(), payload)
				if err != nil {
					t.Errorf("%s: %v", file, err)
					continue
				}
				got, err := json.MarshalIndent(alert, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, '\n')
				wantFile := strings.TrimSuffix(file, ".payload.json") + ".alert.json"
				if os.Getenv("EXCUBITOR_TEST_UPDATE") != "" {
					if err := os.WriteFile(wantFile, got, 0o600); err != nil { //nolint:gosec // a file of this package
						t.Fatal(err)
					}
				}
				if want, err := os.ReadFile(wantFile); err != nil || string(want) != string(got) {
					t.Errorf("%s gives\n%sbut %s has\n%s%v", file, got, wantFile, want, err)
				}
			}
		})
	}
}

// What a tool sends differs from one alert to the next. None of it may turn
// an alert into one that cannot be read.
func TestPresetsWithUnusualPayloads(t *testing.T) {
	const group = `"groupKey":"k","status":"firing","title":"[FIRING:2] a"`
	for _, tt := range []struct{ preset, payload, title, severity string }{
		{"generic", `{"title":404,"severity":null,"labels":{},"fingerprint":7}`, "404", Critical},
		{"generic", `{"title":"x","severity":"INFO"}`, "x", Info},
		{"alertmanager", `{` + group + `,"commonLabels":{},"commonAnnotations":{},"alerts":[{"labels":{"severity":"info"}},{"labels":{"severity":"warning"}}]}`, "An alert without a name (and 1 more)", Warning},
		{"alertmanager", `{` + group + `,"commonLabels":{"alertname":"Disk"},"commonAnnotations":{},"alerts":[{"labels":{"severity":"info"}}]}`, "Disk", Info},
		{"alertmanager", `{` + group + `,"commonLabels":{"alertname":"Disk"},"commonAnnotations":{},"alerts":[{"labels":{"severity":"info"}},{"labels":{"severity":"page"}}]}`, "Disk (and 1 more)", Critical},
		{"grafana", `{` + group + `,"commonLabels":{},"commonAnnotations":{},"alerts":[{"labels":{}}]}`, "[FIRING:2] a", Critical},
	} {
		expression, _ := Preset(tt.preset)
		a, err := read(t, expression, tt.payload)
		if err != nil || a.Title != tt.title || a.Severity != tt.severity || a.Status != Firing {
			t.Errorf("%s of %s: got %+v, %v", tt.preset, tt.payload, a, err)
		}
	}
}
