// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const specFile = "../../api/openapi.yaml"

// allowed lists what the spec may contain, by kind of object. It is the
// subset of OpenAPI 3.1 that oapi-codegen v2.9.0 turns into working code:
// contract_test.go exchanges a value for each construct that has an effect on
// the code. Add one here together with such a test (ADR-0014).
var allowed = map[string][]string{
	"document":  {"openapi", "info", "servers", "tags", "security", "paths", "components"},
	"path":      {"parameters", "get", "post", "put", "patch", "delete"},
	"operation": {"tags", "operationId", "x-permission", "summary", "description", "security", "parameters", "requestBody", "responses"},
	"parameter": {"name", "in", "required", "description", "schema"},
	"body":      {"required", "description", "content"},
	"response":  {"description", "headers", "content"},
	"header":    {"description", "schema"},
	"media":     {"schema"},
	"components": {
		"securitySchemes", "parameters", "headers", "requestBodies", "responses", "schemas",
	},
	"schema": {
		"type", "format", "description", "examples", "properties", "required", "items", "enum",
		"additionalProperties",
		// The generator ignores these. The handlers check them.
		"minLength", "maxLength", "minimum", "maximum", "default",
	},
}

// types lists the values of "type", each with its values of "format".
var types = map[string][]string{
	"object": {""}, "array": {""}, "boolean": {""},
	"string":  {"", "uuid", "date-time"},
	"integer": {"int32", "int64"},
}

var (
	operationID = regexp.MustCompile(`^[a-z]+[A-Z][A-Za-z]*$`)
	snakeCase   = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
)

// spec collects the problems of a document.
type spec struct {
	root     map[string]any
	problems []string
	ids      map[string]bool

	permissions map[string]string // by operationId
}

func (s *spec) report(at, format string, args ...any) {
	s.problems = append(s.problems, at+": "+fmt.Sprintf(format, args...))
}

// object returns the members of value, after a check of their names. For a
// reference it checks the target name and returns nil: the target is checked
// where it is defined.
func (s *spec) object(kind, at string, value any) map[string]any {
	members, ok := value.(map[string]any)
	if !ok {
		s.report(at, "is not an object")
		return nil
	}
	if ref, found := members["$ref"]; found {
		if len(members) != 1 {
			s.report(at, "has members next to $ref")
		}
		s.resolve(at, ref)
		return nil
	}
	for _, name := range keys(members) {
		if !slices.Contains(allowed[kind], name) {
			s.report(at, "%q is outside of the allowed subset", name)
		}
	}
	return members
}

func (s *spec) resolve(at string, ref any) map[string]any {
	name, _ := ref.(string)
	path, found := strings.CutPrefix(name, "#/components/")
	target := any(s.root["components"])
	for part := range strings.SplitSeq(path, "/") {
		members, _ := target.(map[string]any)
		target = members[part]
	}
	members, ok := target.(map[string]any)
	if !found || !ok {
		s.report(at, "the reference %q leads nowhere", name)
	}
	return members
}

func keys(m map[string]any) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (s *spec) schema(at string, value any) {
	members := s.object("schema", at, value)
	if members == nil {
		return
	}
	kind, _ := members["type"].(string)
	format, _ := members["format"].(string)
	if !slices.Contains(types[kind], format) {
		s.report(at, "the type %v with the format %q is outside of the allowed subset", members["type"], format)
	}
	properties, _ := members["properties"].(map[string]any)
	for _, name := range keys(properties) {
		if !snakeCase.MatchString(name) {
			s.report(at, "the property %q is not in snake_case", name)
		}
		s.schema(at+"."+name, properties[name])
	}
	required, _ := members["required"].([]any)
	for _, name := range required {
		if _, found := properties[fmt.Sprint(name)]; !found {
			s.report(at, "the required property %q does not exist", name)
		}
	}
	if kind == "array" {
		s.schema(at+"[]", members["items"])
	}
	if free, found := members["additionalProperties"]; found && free != true {
		s.report(at, "additionalProperties may only be true")
	}
	if _, found := members["enum"]; found && kind != "string" {
		s.report(at, "only a string may have an enum")
	}
}

func (s *spec) content(at string, value any, mediaType string) {
	content, _ := value.(map[string]any)
	for _, name := range keys(content) {
		if name != mediaType {
			s.report(at, "has the media type %q, want %q", name, mediaType)
		}
		if media := s.object("media", at, content[name]); media != nil {
			s.schema(at, media["schema"])
		}
	}
}

func (s *spec) response(at, status string, value any) {
	response := s.object("response", at, value)
	if response == nil {
		members, _ := value.(map[string]any)
		if response = s.resolve(at, members["$ref"]); response == nil {
			return
		}
	}
	mediaType := "application/json"
	if status >= "400" {
		mediaType = "application/problem+json"
		if response["content"] == nil {
			s.report(at, "an error has no problem details (RFC 9457)")
		}
	}
	s.content(at, response["content"], mediaType)
	headers, _ := response["headers"].(map[string]any)
	for _, name := range keys(headers) {
		if header := s.object("header", at+" "+name, headers[name]); header != nil {
			s.schema(at+" "+name, header["schema"])
		}
	}
	if (status == "429" || status == "503") && headers["Retry-After"] == nil {
		s.report(at, "has no Retry-After header")
	}
}

func (s *spec) parameters(at string, value any) (names []string) {
	list, _ := value.([]any)
	for _, entry := range list {
		parameter := s.object("parameter", at, entry)
		if parameter == nil {
			parameter = s.resolve(at, entry.(map[string]any)["$ref"])
		}
		name, _ := parameter["name"].(string)
		if in := parameter["in"]; in != "path" && in != "query" && in != "header" {
			s.report(at, "the parameter %q is in %v", name, in)
		}
		s.schema(at+" "+name, parameter["schema"])
		names = append(names, name)
	}
	return names
}

func (s *spec) operation(at, method string, value any) {
	operation := s.object("operation", at, value)
	id, _ := operation["operationId"].(string)
	if !operationID.MatchString(id) || s.ids[id] {
		s.report(at, "the operationId %q is not a verb and a noun in camelCase, or not unique", id)
	}
	s.ids[id] = true
	security, own := operation["security"].([]any)
	if !own {
		security, _ = s.root["security"].([]any)
	}
	names := s.parameters(at, operation["parameters"])
	permission, _ := operation["x-permission"].(string)
	if tags, _ := operation["tags"].([]any); !slices.Contains(tags, any("ingest")) {
		s.permissions[id] = permission
		if permission == "" {
			s.report(at, "has no x-permission")
		}
	}
	// OpenAPI has no security scheme for a token in the path. A sign-in is
	// how to get one.
	if len(security) == 0 && !slices.Contains(names, "token") && id != "createSession" {
		s.report(at, "has no security scheme")
	}
	if strings.HasPrefix(id, "list") && (!slices.Contains(names, "cursor") || !slices.Contains(names, "limit")) {
		s.report(at, "a list needs the parameters cursor and limit")
	}
	if slices.Contains(names, "Idempotency-Key") && method != "post" && method != "patch" {
		s.report(at, "%s takes no Idempotency-Key", method)
	}
	if body, found := operation["requestBody"]; found {
		if body := s.object("body", at+" body", body); body != nil {
			s.content(at+" body", body["content"], "application/json")
		}
	}
	responses, _ := operation["responses"].(map[string]any)
	for _, status := range keys(responses) {
		s.response(at+" "+status, status, responses[status])
	}
	for _, status := range []string{"401", "429", "503"} {
		if responses[status] == nil {
			s.report(at, "does not list the answer %s", status)
		}
	}
}

func lint(t *testing.T, text []byte) *spec {
	t.Helper()
	s := &spec{ids: map[string]bool{}, permissions: map[string]string{}}
	if err := yaml.Unmarshal(text, &s.root); err != nil {
		t.Fatal(err)
	}
	s.object("document", "document", s.root)
	paths, _ := s.root["paths"].(map[string]any)
	for _, path := range keys(paths) {
		item := s.object("path", path, paths[path])
		for _, name := range keys(item) {
			if name == "parameters" {
				s.parameters(path, item[name])
			} else {
				s.operation(path+" "+name, name, item[name])
			}
		}
	}
	components := s.object("components", "components", s.root["components"])
	schemas, _ := components["schemas"].(map[string]any)
	for _, name := range keys(schemas) {
		s.schema(name, schemas[name])
	}
	bodies, _ := components["requestBodies"].(map[string]any)
	for _, name := range keys(bodies) {
		if body := s.object("body", name, bodies[name]); body != nil {
			s.content(name, body["content"], "application/json")
		}
	}
	return s
}

func TestTheSpecStaysInsideTheSubset(t *testing.T) {
	text, err := os.ReadFile(specFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range lint(t, text).problems {
		t.Error(problem)
	}
}

// Each change must be found, so that the check cannot stop working without
// notice.
func TestTheSpecCheckFindsMistakes(t *testing.T) {
	text, err := os.ReadFile(specFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct{ name, from, to, want string }{
		{"construct", "    TeamUpdate:\n      type: object\n", "    TeamUpdate:\n      type: object\n      oneOf: []\n", `TeamUpdate: "oneOf"`},
		{"null type", "    TeamUpdate:\n      type: object\n", "    TeamUpdate:\n      type: [object, 'null']\n", "TeamUpdate: the type [object null]"},
		{"format", "format: date-time", "format: date", `the format "date"`},
		{"required", "required: [items]", "required: [item]", `"item" does not exist`},
		{"name", "        next_cursor:", "        nextCursor:", `"nextCursor" is not in snake_case`},
		{"reference", "$ref: '#/components/schemas/TeamList'", "$ref: '#/components/schemas/Teams'", "leads nowhere"},
		{"operation", "operationId: getTeam", "operationId: listTeams", "not unique"},
		{"list", "        - $ref: '#/components/parameters/Limit'\n", "", "a list needs the parameters"},
		{"security", "security:\n  - sessionCookie: []\n  - apiToken: []\n", "", "/teams get: has no security scheme"},
		{"permission", "      x-permission: admin\n", "", "has no x-permission"},
		{"media type", "        application/problem+json:", "        application/json:", `want "application/problem+json"`},
		{"retry", "        Retry-After:\n", "        Retry-Later:\n", "has no Retry-After"},
		{"status", "        '401':\n", "        '402':\n", "does not list the answer 401"},
		{"callback", "      operationId: createTeam\n", "      operationId: createTeam\n      callbacks: {}\n", `"callbacks"`},
	} {
		t.Run(change.name, func(t *testing.T) {
			if !strings.Contains(string(text), change.from) {
				t.Fatalf("the spec no longer contains %q", change.from)
			}
			found := lint(t, []byte(strings.Replace(string(text), change.from, change.to, 1))).problems
			if !strings.Contains(strings.Join(found, "\n"), change.want) {
				t.Errorf("found %q, want %q", found, change.want)
			}
		})
	}
}
