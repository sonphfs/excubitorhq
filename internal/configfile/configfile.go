// SPDX-License-Identifier: Apache-2.0

// Package configfile reads the YAML configuration file of the apply command
// (docs/specs/yaml-config.md). It checks the shape of the file. The values
// are checked by the server, and the package finds the line of the file that
// an answer of the server means.
package configfile

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
)

// MaxSize is the most bytes that a file can have.
const MaxSize = 1 << 20

// Mistake is something wrong at one place of the file. Line and Column start
// at 1. Path is empty if the mistake belongs to the file as a whole.
type Mistake struct {
	Line, Column int
	Path         string
	Message      string
}

func (m Mistake) String() string {
	if m.Path == "" {
		return m.Message
	}
	return m.Path + ": " + m.Message
}

// Sort puts mistakes in the order of the file.
func Sort(mistakes []Mistake) {
	slices.SortStableFunc(mistakes, func(a, b Mistake) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})
}

// File is a configuration file with the right shape.
type File struct {
	Configuration apiclient.Configuration
	root          *yaml.Node
	lines         []string
}

// Read reads a file. Unless there are mistakes, the file is not nil.
func Read(content []byte) (*File, []Mistake) {
	root, mistake := parse(content)
	if mistake != nil {
		return nil, []Mistake{*mistake}
	}
	f := &File{root: root, lines: strings.Split(string(content), "\n")}
	// Another version can have any keys, so the version comes first.
	if version := value(root, "version"); version != nil && version.Kind == yaml.ScalarNode && version.Value != "1" {
		return nil, []Mistake{at(version, "version", "must be 1")}
	}
	var d decoder
	d.decode(root, reflect.ValueOf(&f.Configuration).Elem(), "")
	if len(d.mistakes) > 0 {
		Sort(d.mistakes)
		return nil, d.mistakes
	}
	return f, nil
}

func at(n *yaml.Node, path, message string) Mistake {
	return Mistake{Line: n.Line, Column: n.Column, Path: path, Message: message}
}

// parse returns the content of the only document.
func parse(content []byte) (*yaml.Node, *Mistake) {
	if len(content) > MaxSize {
		return nil, &Mistake{Line: 1, Column: 1, Message: "the file is larger than 1 MiB"}
	}
	if m := unreadable(content); m != nil {
		return nil, m
	}
	reader := &slowReader{content: content}
	decoder := yaml.NewDecoder(reader)
	var document, second yaml.Node
	switch err := decoder.Decode(&document); {
	case errors.Is(err, io.EOF):
		return nil, &Mistake{Line: 1, Column: 1, Message: "the file is empty"}
	case err != nil:
		return nil, reader.syntax(err)
	}
	switch err := decoder.Decode(&second); {
	case err == nil:
		return nil, &Mistake{Line: second.Line, Column: second.Column, Message: "a second document starts here; the file can have only one"}
	case !errors.Is(err, io.EOF):
		return nil, reader.syntax(err)
	}
	return document.Content[0], nil
}

// unreadable finds the first character that YAML does not allow. The parser
// does not say where it is.
func unreadable(content []byte) *Mistake {
	line, column := 1, 1
	for i := 0; i < len(content); {
		r, size := utf8.DecodeRune(content[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			return &Mistake{Line: line, Column: column, Message: "the file is not UTF-8"}
		case r < ' ' && r != '\n' && r != '\r' && r != '\t', r >= 0x7f && r < 0xa0 && r != 0x85:
			return &Mistake{Line: line, Column: column, Message: fmt.Sprintf("the control character %U is not allowed", r)}
		case r == '\n':
			line, column = line+1, 0
		}
		column++
		i += size
	}
	return nil
}

// slowReader gives the parser one byte at a time, so that its position tells
// how far the parser has come.
type slowReader struct {
	content []byte
	next    int
}

func (r *slowReader) Read(into []byte) (int, error) {
	if r.next == len(r.content) {
		return 0, io.EOF
	}
	if len(into) == 0 {
		return 0, nil
	}
	into[0] = r.content[r.next]
	r.next++
	return 1, nil
}

// lookahead is how many characters the parser reads before it looks at the
// first of them.
const lookahead = 4

// line returns the line of what the parser has read last. The parser also
// reads the comments that follow, which cannot be the mistake.
func (r *slowReader) line() int {
	start := r.next
	for range lookahead {
		_, size := utf8.DecodeLastRune(r.content[:start])
		start -= size
	}
	read := r.content[start:r.next]
	start += len(read) - len(bytes.TrimLeft(read, " \r\n"))
	line := 1 + bytes.Count(r.content[:start], []byte("\n"))
	for lines := bytes.Split(r.content, []byte("\n")); line > 1; line-- {
		if text := bytes.TrimSpace(lines[line-1]); len(text) > 0 && text[0] != '#' {
			break
		}
	}
	return line
}

var (
	syntaxError = regexp.MustCompile(`(?s)^yaml: (?:line (\d+): )?(.*)$`)
	// For these the parser names the line before the one where the block or
	// the list starts, which can be far from the mistake.
	misplaced = regexp.MustCompile(`^did not find expected (<|node content|'-' indicator|key$|',')`)
)

// syntax turns an error of the parser into a mistake. The parser gives no
// column, and no line for a mistake in the first one.
func (r *slowReader) syntax(err error) *Mistake {
	m := &Mistake{Line: 1, Column: 1, Message: err.Error()}
	if parts := syntaxError.FindStringSubmatch(err.Error()); parts != nil {
		m.Message = "not valid YAML: " + parts[2]
		if line, err := strconv.Atoi(parts[1]); err == nil {
			m.Line = line
		}
		if misplaced.MatchString(parts[2]) {
			m.Line = r.line()
		}
	}
	return m
}

// value returns the value of a key, or nil.
func value(n *yaml.Node, key string) *yaml.Node {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// decoder fills the types of the API client, which have the keys of the file
// as their JSON names. A field without a pointer is required.
type decoder struct{ mistakes []Mistake }

func (d *decoder) add(n *yaml.Node, path, message string) {
	d.mistakes = append(d.mistakes, at(n, path, message))
}

// plain reports a node that uses a feature of YAML that a file cannot have.
func (d *decoder) plain(n *yaml.Node, path string) bool {
	switch {
	case n.Kind == yaml.AliasNode:
		d.add(n, path, "an alias is not allowed; write the value here")
	case n.Anchor != "":
		d.add(n, path, "an anchor is not allowed")
	case n.Style&yaml.TaggedStyle != 0:
		d.add(n, path, "a tag is not allowed")
	default:
		return true
	}
	return false
}

func (d *decoder) decode(n *yaml.Node, into reflect.Value, path string) {
	if !d.plain(n, path) {
		return
	}
	text := n.Kind == yaml.ScalarNode && n.ShortTag() != "!!null"
	switch into.Kind() {
	case reflect.Pointer:
		into.Set(reflect.New(into.Type().Elem()))
		d.decode(n, into.Elem(), path)
	case reflect.Struct:
		if n.Kind != yaml.MappingNode {
			d.add(n, path, "must be a mapping with keys")
			return
		}
		d.object(n, into, path)
	case reflect.Slice:
		if n.Kind != yaml.SequenceNode {
			d.add(n, path, "must be a list")
			return
		}
		into.Set(reflect.MakeSlice(into.Type(), len(n.Content), len(n.Content)))
		for i, item := range n.Content {
			d.decode(item, into.Index(i), fmt.Sprintf("%s[%d]", path, i))
		}
	case reflect.String:
		if !text {
			d.add(n, path, "must be a text")
			return
		}
		into.SetString(n.Value)
	case reflect.Int32:
		number, err := strconv.ParseInt(n.Value, 10, 32)
		if !text || err != nil {
			d.add(n, path, "must be a whole number")
			return
		}
		into.SetInt(number)
	default:
		panic("configfile: no rule for " + into.Type().String())
	}
}

func (d *decoder) object(n *yaml.Node, into reflect.Value, path string) {
	fields, seen := map[string]int{}, map[string]bool{}
	for i := range into.NumField() {
		name, _, _ := strings.Cut(into.Type().Field(i).Tag.Get("json"), ",")
		fields[name] = i
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i]
		inside := join(path, key.Value)
		if !d.plain(key, inside) {
			continue
		}
		field, known := fields[key.Value]
		switch {
		case key.Kind != yaml.ScalarNode || !known:
			d.add(key, inside, "unknown key")
		case seen[key.Value]:
			d.add(key, inside, "the key is there twice")
		default:
			seen[key.Value] = true
			d.decode(n.Content[i+1], into.Field(field), inside)
		}
	}
	for i := range into.NumField() {
		name, _, _ := strings.Cut(into.Type().Field(i).Tag.Get("json"), ",")
		if into.Field(i).Kind() != reflect.Pointer && !seen[name] {
			d.add(n, join(path, name), "is missing")
		}
	}
}

var simpleKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

func join(path, key string) string {
	if !simpleKey.MatchString(key) {
		key = fmt.Sprintf("%.100q", key)
	}
	if path == "" {
		return key
	}
	return path + "." + key
}

var inExpression = regexp.MustCompile(`(?s)^line (\d+), column (\d+): (.*)$`)

// Locate finds the place that a JSON pointer into the configuration means.
// Of a value that is not in the file, it is that of the object without it.
func (f *File) Locate(pointer, message string) Mistake {
	n, path, found := f.root, "", true
	for _, part := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		if part == "" {
			break
		}
		var next *yaml.Node
		if i, err := strconv.Atoi(part); err == nil {
			path += "[" + part + "]"
			if found && n.Kind == yaml.SequenceNode && i >= 0 && i < len(n.Content) {
				next = n.Content[i]
			}
		} else {
			path = join(path, part)
			if found {
				next = value(n, part)
			}
		}
		if found = next != nil; found {
			n = next
		}
	}
	m := at(n, path, message)
	if found && n.Kind == yaml.ScalarNode {
		f.inside(n, &m)
	}
	return m
}

// inside moves a mistake to its place in an expression, if the message has
// one. Only in a block with "|" are the lines those of the file.
func (f *File) inside(n *yaml.Node, m *Mistake) {
	parts := inExpression.FindStringSubmatch(m.Message)
	if parts == nil || n.Style != yaml.LiteralStyle {
		return
	}
	line, _ := strconv.Atoi(parts[1])
	column, _ := strconv.Atoi(parts[2])
	text := strings.Split(n.Value, "\n")
	if line < 1 || line > len(text) || n.Line+line > len(f.lines) {
		return
	}
	indent := len(strings.TrimSuffix(f.lines[n.Line+line-1], "\r")) - len(text[line-1])
	m.Line, m.Column, m.Message = n.Line+line, column+max(indent, 0), parts[3]
}
