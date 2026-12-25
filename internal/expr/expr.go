// SPDX-License-Identifier: Apache-2.0

// Package expr reads alerts out of payloads with expressions in CEL
// (ADR-0016). An expression sees the payload and nothing else.
package expr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/ext"
)

// environment is what an expression can use: the variable payload, the type
// Alert, and functions that only compute.
var environment = sync.OnceValues(func() (*cel.Env, error) {
	return cel.NewEnv(
		cel.Variable("payload", cel.DynType),
		cel.Container("expr"), // lets an expression say Alert, not expr.Alert
		ext.NativeTypes(reflect.TypeFor[Alert](), ext.ParseStructTags(true)),
		cel.OptionalTypes(),
		ext.Bindings(),
		ext.Strings(),
		ext.TwoVarComprehensions(),
	)
})

// CompileError is a mistake in an expression. Line and Column start at 1.
type CompileError struct {
	Line, Column int
	Reason       string
}

func (e *CompileError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Reason)
}

// Mapping is a compiled expression. Many goroutines can use it at once.
type Mapping struct{ program cel.Program }

// Compile checks an expression that makes an Alert. The error is a
// CompileError if the author of the expression can correct it.
func Compile(expression string) (*Mapping, error) {
	env, err := environment()
	if err != nil {
		return nil, fmt.Errorf("prepare CEL: %w", err)
	}
	ast, issues := env.Compile(expression)
	if found := issues.Errors(); len(found) > 0 {
		first := found[0]
		return nil, &CompileError{Line: max(first.Location.Line(), 1), Column: max(first.Location.Column(), 0) + 1, Reason: first.Message}
	}
	if err := issues.Err(); err != nil {
		return nil, &CompileError{Line: 1, Column: 1, Reason: err.Error()}
	}
	if out := ast.OutputType(); !out.IsExactType(cel.ObjectType("expr.Alert")) {
		return nil, &CompileError{Line: 1, Column: 1, Reason: "the result must be an Alert{...}, not " + cel.FormatCELType(out)}
	}
	program, err := env.Program(ast)
	if err != nil {
		return nil, &CompileError{Line: 1, Column: 1, Reason: err.Error()}
	}
	return &Mapping{program}, nil
}

// Read makes an alert from a payload. The error says what is wrong with the
// payload or the expression, in words for the owner of the integration. It
// can be stored: a payload has no way to put more than a short text into it.
func (m *Mapping) Read(ctx context.Context, payload []byte) (Alert, error) {
	alert, err := m.read(ctx, payload)
	if err != nil {
		return Alert{}, errors.New(cut(clean(err.Error()), maxReason))
	}
	return alert, nil
}

func (m *Mapping) read(ctx context.Context, payload []byte) (Alert, error) {
	value, err := decode(payload)
	if err != nil {
		return Alert{}, err
	}
	out, _, err := m.program.ContextEval(ctx, map[string]any{"payload": value})
	if err != nil {
		return Alert{}, err
	}
	native, err := out.ConvertToNative(reflect.TypeFor[Alert]())
	if err != nil {
		return Alert{}, err
	}
	alert, ok := native.(Alert)
	if !ok {
		return Alert{}, fmt.Errorf("the result is a %T, not an Alert", native)
	}
	return alert.normalize()
}

// decode reads JSON. A whole number becomes an integer, so that string() of
// a long identifier does not give 1.2e+18.
func decode(payload []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, errors.New("the payload is not valid JSON")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("the payload has more text after its JSON value")
	}
	return numbers(value)
}

func numbers(value any) (any, error) {
	var err error
	switch v := value.(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i, nil
		}
		f, err := v.Float64()
		if err != nil {
			return nil, errors.New("the payload has a number that is too large")
		}
		return f, nil
	case map[string]any:
		for key := range v {
			if v[key], err = numbers(v[key]); err != nil {
				return nil, err
			}
		}
	case []any:
		for i := range v {
			if v[i], err = numbers(v[i]); err != nil {
				return nil, err
			}
		}
	}
	return value, nil
}

// maxCached is far more than the integrations of one organization.
const maxCached = 1000

// Cache keeps compiled expressions. The zero value is ready.
type Cache struct {
	mu       sync.Mutex
	compiled map[string]result
}

type result struct {
	mapping *Mapping
	err     error
}

// Compile is the function Compile, done once per expression.
func (c *Cache) Compile(expression string) (*Mapping, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r, found := c.compiled[expression]; found {
		return r.mapping, r.err
	}
	mapping, err := Compile(expression)
	if c.compiled == nil || len(c.compiled) >= maxCached {
		c.compiled = map[string]result{}
	}
	c.compiled[strings.Clone(expression)] = result{mapping, err}
	return mapping, err
}
