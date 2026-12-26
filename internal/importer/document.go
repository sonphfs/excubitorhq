// SPDX-License-Identifier: Apache-2.0

package importer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
)

// Mistake is a place in a file that is not as its format demands.
type Mistake struct {
	Pointer string // JSON pointer, empty for the whole file
	Text    string
}

func (m Mistake) String() string {
	if m.Pointer == "" {
		return m.Text
	}
	return m.Pointer + ": " + m.Text
}

// Decode reads one JSON document into a struct. The struct is the format: a
// key must be there unless it has a pointer, omitempty or a place in the list
// of optional ones, and null is only good for a pointer. Unknown has the keys that the format does not know, each
// once, with * for the number in a list.
func Decode(content []byte, into any, optional ...string) (unknown []string, mistakes []Mistake) {
	var document any
	d := json.NewDecoder(bytes.NewReader(content))
	d.UseNumber()
	err := d.Decode(&document)
	if err == nil {
		if _, more := d.Token(); !errors.Is(more, io.EOF) {
			err = errors.New("there is something after the JSON document")
		}
	}
	if err != nil {
		text := err.Error()
		offset := d.InputOffset()
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			offset = syntax.Offset
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			text, offset = "it ends in the middle", int64(len(content))
		}
		before := content[:min(offset, int64(len(content)))]
		line := bytes.Count(before, []byte("\n")) + 1
		return nil, []Mistake{{Text: fmt.Sprintf("line %d, column %d: not a JSON document: %s", line, len(before)-bytes.LastIndexByte(before, '\n')-1, text)}}
	}
	f := format{unknown: map[string]bool{}, optional: optional}
	f.check(reflect.TypeOf(into).Elem(), document, "", "")
	if len(f.mistakes) == 0 {
		if err := json.Unmarshal(content, into); err != nil {
			f.mistakes = append(f.mistakes, Mistake{Text: err.Error()})
		}
	}
	return slices.Sorted(maps.Keys(f.unknown)), f.mistakes
}

type format struct {
	unknown  map[string]bool
	optional []string
	mistakes []Mistake
}

// check compares a value with a type. Place is the pointer with * for the
// number in a list.
func (f *format) check(t reflect.Type, value any, pointer, place string) {
	mistake := func(text string) { f.mistakes = append(f.mistakes, Mistake{pointer, text}) }
	if t.Kind() == reflect.Pointer {
		if value == nil {
			return
		}
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct:
		object, ok := value.(map[string]any)
		if !ok {
			mistake("must be an object")
			return
		}
		known := map[string]bool{}
		for i := range t.NumField() {
			key, options, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
			known[key] = true
			if v, found := object[key]; found {
				f.check(t.Field(i).Type, v, pointer+"/"+key, place+"/"+key)
			} else if options != "omitempty" && t.Field(i).Type.Kind() != reflect.Pointer && !slices.Contains(f.optional, place+"/"+key) {
				mistake("has no " + key)
			}
		}
		for key := range object {
			if !known[key] {
				f.unknown[place+"/"+key] = true
			}
		}
	case reflect.Interface: // the reader of the file looks at it
	case reflect.Slice:
		list, ok := value.([]any)
		if !ok {
			mistake("must be a list")
			return
		}
		for i, v := range list {
			f.check(t.Elem(), v, fmt.Sprintf("%s/%d", pointer, i), place+"/*")
		}
	case reflect.String:
		if _, ok := value.(string); !ok {
			mistake("must be a text")
		}
	case reflect.Bool:
		if _, ok := value.(bool); !ok {
			mistake("must be true or false")
		}
	case reflect.Int:
		number, _ := value.(json.Number)
		if n, err := number.Int64(); err != nil || n < math.MinInt32 || n > math.MaxInt32 {
			mistake("must be a whole number")
		}
	default:
		mistake("has a type that the importer does not know: " + t.String())
	}
}
