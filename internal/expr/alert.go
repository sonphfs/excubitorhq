// SPDX-License-Identifier: Apache-2.0

package expr

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// The severities and states of an alert (docs/design/schema-v0.sql).
const (
	Critical = "critical"
	Warning  = "warning"
	Info     = "info"

	Firing   = "firing"
	Resolved = "resolved"
)

const (
	// maxFingerprint keeps a fingerprint far below what an index of
	// PostgreSQL accepts.
	maxFingerprint = 256
	// maxReason is the length of an error, in characters.
	maxReason = 300
)

// Alert is what every payload becomes, whatever tool sent it (ADR-0032).
type Alert struct {
	Title       string            `cel:"title" json:"title"`
	Severity    string            `cel:"severity" json:"severity"`
	Status      string            `cel:"status" json:"status"`
	Labels      map[string]string `cel:"labels" json:"labels"`
	Fingerprint string            `cel:"fingerprint" json:"fingerprint"`
}

// normalize fills what the expression left out. An unknown severity counts
// as critical and an unknown status as firing: a mistake in a mapping may
// make an alert louder, never quieter.
func (a Alert) normalize() (Alert, error) {
	a.Title = clean(a.Title)
	if a.Title == "" {
		return Alert{}, errors.New("the alert has no title")
	}
	if a.Severity = strings.ToLower(clean(a.Severity)); a.Severity != Warning && a.Severity != Info {
		a.Severity = Critical
	}
	if a.Status = strings.ToLower(clean(a.Status)); a.Status != Resolved {
		a.Status = Firing
	}
	labels := make(map[string]string, len(a.Labels))
	for name, value := range a.Labels {
		if name = clean(name); name != "" {
			labels[name] = clean(value)
		}
	}
	a.Labels = labels
	switch a.Fingerprint = clean(a.Fingerprint); {
	case a.Fingerprint == "":
		a.Fingerprint = a.defaultFingerprint()
	case len(a.Fingerprint) > maxFingerprint:
		// To cut it could make two alerts one.
		a.Fingerprint = hash(a.Fingerprint)
	}
	return a, nil
}

// defaultFingerprint identifies the alert by its labels (ADR-0007). Without
// labels the title has to do, or all such alerts would be one.
func (a Alert) defaultFingerprint() string {
	if len(a.Labels) == 0 {
		return hash(a.Title)
	}
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(a.Labels)) {
		parts = append(parts, name, a.Labels[name])
	}
	return hash(parts...)
}

// hash writes the length before each text, so that no other split of the
// same characters has the same hash.
func hash(texts ...string) string {
	h := sha256.New()
	for _, text := range texts {
		_ = binary.Write(h, binary.BigEndian, uint64(len(text))) // a hash returns no error
		h.Write([]byte(text))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// cut shortens text to limit characters and says so.
func cut(text string, limit int) string {
	const mark = " [cut]"
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit-len(mark)]) + mark
}

// clean makes text acceptable to PostgreSQL, which refuses a zero byte.
func clean(text string) string {
	return strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "\uFFFD"))
}
