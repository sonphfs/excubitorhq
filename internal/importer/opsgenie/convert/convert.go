// SPDX-License-Identifier: Apache-2.0

// Package convert turns a raw capture of an Opsgenie account into the
// neutral JSON document. It reads local files only and opens no connection,
// so it still works after the source system is gone.
//
// Nothing is dropped silently: what cannot be converted is listed in the
// Skipped field of the document with a reason.
package convert

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
)

// Options controls one conversion.
type Options struct {
	// Dir is the directory of the raw capture.
	Dir string
	// ExportedAt is the time written to the document.
	ExportedAt time.Time
	// HistoryFrom and HistoryTo choose the on-call history to convert. It is
	// left out when HistoryFrom is zero. HistoryTo is never later than the
	// capture, because the timeline after it is only a plan; zero means the
	// time of the capture.
	HistoryFrom, HistoryTo time.Time
	// ToolVersion is written to the document.
	ToolVersion string
}

// Convert reads a capture and returns the neutral document. It fails only
// when the capture as a whole cannot be trusted: the manifest is missing or
// unknown, or a file is missing or was changed after the capture.
func Convert(o Options) (*Document, error) {
	root, err := os.OpenRoot(o.Dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	content, err := root.ReadFile(opsgenie.ManifestName)
	if err != nil {
		return nil, fmt.Errorf("not a raw capture: %w", err)
	}
	var manifest opsgenie.Manifest
	if err := json.Unmarshal(content, &manifest); err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", opsgenie.ManifestName, err)
	}
	if !strings.HasPrefix(manifest.FormatVersion, "1.") {
		return nil, fmt.Errorf("the capture has format version %q; this version reads 1.x", manifest.FormatVersion)
	}
	chosen := span{o.HistoryFrom.UTC(), o.HistoryTo.UTC()}
	if o.HistoryTo.IsZero() || o.HistoryTo.After(manifest.StartedAt) {
		chosen.End = manifest.StartedAt.UTC()
	}
	if !o.HistoryFrom.IsZero() && chosen.empty() {
		return nil, errors.New("the chosen history must start before it ends and before the time of the capture, " + formatTime(manifest.StartedAt))
	}
	sum := sha256.Sum256(content)

	c := &converter{
		responses: make(map[opsgenie.Kind][]response),
		doc: &Document{
			SchemaVersion: SchemaVersion,
			ExportedAt:    formatTime(o.ExportedAt),
			Source: Source{
				System:                "opsgenie",
				APIBaseURL:            manifest.APIBaseURL,
				CapturedAt:            formatTime(manifest.StartedAt),
				CaptureManifestSHA256: hex.EncodeToString(sum[:]),
				Tool:                  Tool{Name: "excubitor", Version: o.ToolVersion},
			},
			Users:              []User{},
			Teams:              []Team{},
			Schedules:          []Schedule{},
			EscalationPolicies: []EscalationPolicy{},
			Integrations:       []Integration{},
			Skipped:            []Skipped{},
		},
	}
	if err := c.load(root, manifest.Files); err != nil {
		return nil, err
	}
	for _, f := range manifest.Failures {
		c.skip(Skipped{
			Type: "other", ID: f.Request, ParentID: f.ObjectID,
			Reason: "The raw capture does not hold this response: " + f.Error + ".",
		})
	}

	c.users()
	c.teams()
	c.schedules()
	c.escalations()
	c.integrations()
	if !o.HistoryFrom.IsZero() {
		c.history(chosen)
	}
	return c.doc, nil
}

type converter struct {
	responses map[opsgenie.Kind][]response
	doc       *Document
}

// response is the "data" field of one stored API response.
type response struct {
	objectID string
	path     string
	data     json.RawMessage
}

// object is one source object: the fields of its entry in the list, with
// the fields of its own response on top.
type object struct {
	id     string
	path   string
	fields map[string]json.RawMessage
}

func (c *converter) load(root *os.Root, files []opsgenie.File) error {
	for _, f := range files {
		content, err := root.ReadFile(f.Path)
		if err != nil {
			return fmt.Errorf("the capture is damaged: %w", err)
		}
		if sum := sha256.Sum256(content); hex.EncodeToString(sum[:]) != f.SHA256 {
			return fmt.Errorf("the capture is damaged: %s changed after the capture", f.Path)
		}
		var body struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(content, &body); err != nil {
			c.skip(Skipped{Type: "other", ID: f.Path, ParentID: f.ObjectID, SourceFile: f.Path, Reason: "The response is not a JSON object."})
			continue
		}
		c.responses[f.Kind] = append(c.responses[f.Kind], response{objectID: f.ObjectID, path: f.Path, data: body.Data})
	}
	return nil
}

// objects joins the lists of one kind with the responses about single
// objects. The order is that of the source.
func (c *converter) objects(skipType string, list, single opsgenie.Kind) []object {
	var objects []object
	index := make(map[string]int)

	for _, r := range c.responses[list] {
		entries, err := decode[[]json.RawMessage](r.data)
		if err != nil {
			c.skip(Skipped{Type: "other", ID: r.path, SourceFile: r.path, Reason: "The list " + err.Error() + "."})
			continue
		}
		for i, entry := range entries {
			fields, err := decode[map[string]json.RawMessage](entry)
			id, idErr := decode[string](fields["id"])
			if err != nil || idErr != nil || id == "" {
				c.skip(Skipped{Type: skipType, ID: position(i), SourceFile: r.path, Reason: "The list entry has no usable id."})
				continue
			}
			if _, ok := index[id]; ok {
				continue // the same object on two pages of a list
			}
			index[id] = len(objects)
			objects = append(objects, object{id: id, path: r.path, fields: fields})
		}
	}

	for _, r := range c.responses[single] {
		fields, err := decode[map[string]json.RawMessage](r.data)
		if err != nil || len(fields) == 0 {
			c.skip(Skipped{Type: "other", ID: r.path, ParentID: r.objectID, SourceFile: r.path, Reason: "The response about this object holds no usable data."})
			continue
		}
		i, ok := index[r.objectID]
		if ok && !shareField(objects[i].fields, fields) {
			c.skip(Skipped{Type: "other", ID: r.path, ParentID: r.objectID, SourceFile: r.path, Reason: "The response about this object has no field in common with its list entry."})
			continue
		}
		if !ok {
			i = len(objects)
			index[r.objectID] = i
			objects = append(objects, object{id: r.objectID, fields: make(map[string]json.RawMessage)})
		}
		objects[i].path = r.path
		for name, value := range fields {
			objects[i].fields[name] = value
		}
	}
	return objects
}

func shareField(a, b map[string]json.RawMessage) bool {
	for name := range a {
		if _, ok := b[name]; ok {
			return true
		}
	}
	return false
}

func (c *converter) skip(s Skipped) {
	c.doc.Skipped = append(c.doc.Skipped, s)
}

// into decodes the fields of an object into a struct.
func (o object) into(v any) error {
	joined, err := json.Marshal(o.fields)
	if err != nil {
		return errors.New("is not valid JSON")
	}
	return unmarshal(joined, v)
}

// decode reads one JSON value. A missing value and null give the zero value.
func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 {
		return v, nil
	}
	err := unmarshal(raw, &v)
	return v, err
}

// unmarshal returns an error that reads as the end of a sentence and names
// the field, but not its value, which can be personal data.
func unmarshal(raw []byte, v any) error {
	err := json.Unmarshal(raw, v)
	var typeErr *json.UnmarshalTypeError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &typeErr) && typeErr.Field != "":
		return fmt.Errorf("has an unexpected type of value in the field %q", typeErr.Field)
	default:
		return errors.New("does not have the documented shape")
	}
}

func position(i int) string { return fmt.Sprintf("entry %d", i) }

func orPosition(id string, i int) string {
	if id == "" {
		return position(i)
	}
	return id
}

func optionalID(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// parseTime converts a source timestamp to UTC.
func parseTime(s string) (string, bool) {
	t, ok := parseInstant(s)
	if !ok {
		return "", false
	}
	return formatTime(t), true
}

func parseInstant(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z0700"} {
		t, err := time.Parse(layout, s)
		if err == nil && t.UTC().Year() >= 0 && t.UTC().Year() <= 9999 {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}
