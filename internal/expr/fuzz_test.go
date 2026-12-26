// SPDX-License-Identifier: Apache-2.0

package expr

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// AC-A1-13: anybody with a token can send any payload. Whatever it is, a
// preset makes a sound alert of it or says why not, with a bounded amount of
// memory. The saved inputs are in testdata/fuzz, and every test run tries them.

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

// FuzzExpression tries texts that a person could save as a mapping.
func FuzzExpression(f *testing.F) {
	for _, name := range Presets() {
		expression, _ := Preset(name)
		f.Add(expression, []byte(alertmanager(1<<10)))
	}
	for _, expression := range ordinary {
		f.Add(expression, []byte(alertmanager(1<<10)))
	}
	for _, c := range hostile {
		if len(c.expression) < 1000 {
			f.Add(c.expression, []byte(`["aaaaaaaa", "aaaaaaaa"]`))
		}
	}
	f.Fuzz(checkExpression)
}

// FuzzWork builds expressions that are correct and have much to do, which
// a random text seldom is, and gives them large lists of texts.
func FuzzWork(f *testing.F) {
	for i := range byte(12) {
		f.Add([]byte{i, i, i, i}, i)
		f.Add([]byte{4, i, 4, i + 1, 4, i + 2, i + 3}, i)
	}
	payloads := [][]byte{
		[]byte(texts(2000, 1)), []byte(texts(200, 5000)), []byte(texts(15, maxText)), []byte(`["((a{100}){100}){100}", "a"]`),
	}
	f.Fuzz(func(t *testing.T, recipe []byte, payload uint8) {
		b := builder{recipe: recipe}
		expression := "Alert{title: string(" + b.part('L', 0) + ".size())}"
		if len(expression) > MaxExpression {
			return
		}
		checkExpression(t, expression, payloads[int(payload)%len(payloads)])
	})
}

// builder makes an expression out of a recipe. Every byte chooses a part.
type builder struct {
	recipe       []byte
	texts, lists []string // the variables that exist
	named        int
}

// part returns a list of texts for L, a text for T and a condition for B. In
// the parts these letters stand for another part, N names a new text and M a
// new list. The first part of each kind has no other part in it.
func (b *builder) part(kind rune, depth int) string {
	parts := map[rune][]string{
		'L': {`payload`, `[T, T, T, T]`, `(L + L)`, `L.filter(N, B)`, `L.map(N, T)`, `T.split("")`, `[L].map(M, L)[0]`, `(B ? L : L)`},
		'T': {
			`payload[0]`, `(T + T)`, `T.lowerAscii()`, `T.reverse()`, `T.substring(1)`, `T.trim()`, `L[0]`, `string(L.size())`,
			`string(T.indexOf(T))`, `string(B)`, `"aaaaaaaa"`, `[T].map(N, T)[0]`,
		},
		'B': {`true`, `T.matches("(.*a.*a){10}b")`, `T.matches(T)`, `L.all(N, B)`, `L.exists(N, B)`, `(L == L)`, `(T in L)`, `(T == T)`, `(B && B)`, `!B`},
	}[kind]
	next := 0
	if len(b.recipe) > 0 && depth < 10 {
		next, b.recipe = int(b.recipe[0]), b.recipe[1:]
	}
	known := map[rune][]string{'L': b.lists, 'T': b.texts}[kind]
	if next %= len(parts) + len(known); next >= len(parts) {
		return known[next-len(parts)]
	}
	defer func(texts, lists int) { b.texts, b.lists = b.texts[:texts], b.lists[:lists] }(len(b.texts), len(b.lists))
	var text strings.Builder
	for _, letter := range parts[next] {
		switch letter {
		case 'L', 'T', 'B':
			text.WriteString(b.part(letter, depth+1))
		case 'N', 'M':
			b.named++
			name := fmt.Sprint("v", b.named)
			if letter == 'N' {
				b.texts = append(b.texts, name)
			} else {
				b.lists = append(b.lists, name)
			}
			text.WriteString(name)
		default:
			text.WriteRune(letter)
		}
	}
	return text.String()
}

// FuzzCondition tries texts that a person could save as a rule for routing.
func FuzzCondition(f *testing.F) {
	for _, condition := range []string{
		`severity == "warning" && labels.env != "prod"`, `labels.?region.orValue("eu") == "eu"`, `title.matches("(?i)disk") && working_hours`,
		`labels.exists(name, labels[name] == "db")`, `labels.all(a, labels.all(b, labels.all(c, labels[a] + labels[b] + labels[c] != "")))`,
		`labels.all(a, labels.all(b, !labels[a].matches("(.*a.*a){10}b")))`, `title.matches(title) ? true : false`,
	} {
		f.Add(condition, "Disk is full")
	}
	labels := map[string]string{"env": "prod"}
	for i := range maxLabels - 1 {
		labels[fmt.Sprint("label", i)] = strings.Repeat("a", maxLabelValue)
	}
	f.Fuzz(func(t *testing.T, text, title string) {
		facts := Facts{Title: cut(clean(title), maxTitle), Severity: Warning, Labels: labels}
		inTime(t, text, maxConditionTime, func() {
			condition, err := CompileCondition(text)
			if err != nil {
				checkMistake(t, err)
				return
			}
			if met, err := condition.Met(t.Context(), facts); err != nil && (met || err.Error() == "") {
				t.Errorf("met: %t, although it failed: %q", met, err)
			}
		})
	})
}

func checkExpression(t *testing.T, text string, payload []byte) {
	t.Helper()
	inTime(t, text, maxTime, func() {
		mapping, err := Compile(text)
		if err != nil {
			checkMistake(t, err)
			return
		}
		alert, err := mapping.Read(t.Context(), payload)
		checkAlert(t, alert, err)
	})
}

func checkMistake(t *testing.T, err error) {
	t.Helper()
	if mistake, ok := errors.AsType[*CompileError](err); !ok || mistake.Line < 1 || mistake.Column < 1 || mistake.Reason == "" {
		t.Errorf("the mistake has no place or no reason: %v", err)
	}
}

// tolerance is for the last step of an expression, which nothing can
// interrupt, and for a machine that has other work to do.
const tolerance = 500 * time.Millisecond

// inTime fails if an expression runs longer than it may. One slow run can be
// the fault of the machine, three are not.
func inTime(t *testing.T, text string, limit time.Duration, run func()) {
	t.Helper()
	system := clock.NewSystem()
	var took [3]time.Duration
	for i := range took {
		began := system.Now()
		run()
		if took[i] = system.Now().Sub(began); took[i] <= limit+tolerance {
			return
		}
	}
	t.Errorf("it took %v, and may take %v: %.2000s", took, limit, text)
}
