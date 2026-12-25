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
	"time"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/ext"
	"cel.dev/cel-go/interpreter"
)

// The limits of an expression (ADR-0016). TestMeasure prints what they cost.
const (
	// MaxExpression is the length of an expression in characters.
	MaxExpression = 10000
	maxNesting    = 50   // levels of brackets and operators
	maxNodes      = 2000 // parts of an expression, after macros are expanded
	maxRegex      = 100  // instructions of a compiled regular expression

	maxCost = 2_000_000 // CEL counts about one per operation, see meter
	maxTime = time.Second
	// maxText is the length of one text of a payload in bytes. A function
	// over a text cannot be interrupted, so it has to be short.
	maxText = 64 << 10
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
		// Each of these can make a text of many gigabytes in one step out of
		// a small payload. CEL looks at the size of a result too late.
		disable("replace", "string_replace_string_string", cel.StringType, cel.StringType, cel.StringType, cel.StringType),
		disable("join", "list_join", cel.StringType, cel.ListType(cel.StringType)),
		disable("format", "string_format", cel.StringType, cel.StringType, cel.ListType(cel.DynType)),
		cel.ParserExpressionSizeLimit(MaxExpression),
		cel.ParserRecursionLimit(maxNesting),
		cel.ExpressionNodeLimit(maxNodes),
		cel.RegexProgramSizeLimit(maxRegex),
		cel.ASTValidators(cel.ValidateRegexLiterals()),
	)
})

// disable takes a method away from the expressions. CEL wants to see one of
// its overloads for that.
func disable(name, overload string, result *cel.Type, arguments ...*cel.Type) cel.EnvOption {
	return cel.Function(name, cel.DisableDeclaration(true), cel.MemberOverload(overload, arguments, result))
}

// CompileError is a mistake in an expression. Line and Column start at 1.
type CompileError struct {
	Line, Column int
	Reason       string
}

func (e *CompileError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Reason)
}

// Mapping is a compiled expression. Many goroutines can use it at once.
type Mapping struct {
	env *cel.Env
	ast *cel.Ast

	maxTime time.Duration // of one evaluation
}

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
	m := &Mapping{env, ast, maxTime}
	if _, err := m.program(context.Background()); err != nil {
		return nil, &CompileError{Line: 1, Column: 1, Reason: err.Error()}
	}
	return m, nil
}

// program prepares one evaluation. It takes some microseconds and is not
// kept, because its meter belongs to ctx.
func (m *Mapping) program(ctx context.Context) (cel.Program, error) {
	return m.env.Program(m.ast, cel.CostTracking(meter{ctx}), cel.CostLimit(maxCost), cel.InterruptCheckFrequency(1))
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
	ctx, cancel := context.WithTimeout(ctx, m.maxTime)
	defer cancel()
	program, err := m.program(ctx)
	if err != nil {
		return Alert{}, err
	}
	out, _, err := program.ContextEval(ctx, map[string]any{"payload": value})
	if _, stopped := errors.AsType[interpreter.EvalCancelledError](err); stopped || ctx.Err() != nil {
		return Alert{}, errors.New("the mapping expression takes too much work for this payload")
	}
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
	return simplify(value)
}

// simplify converts numbers and cuts texts.
func simplify(value any) (any, error) {
	var err error
	switch v := value.(type) {
	case string:
		if len(v) > maxText {
			return strings.ToValidUTF8(v[:maxText], ""), nil
		}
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
			if v[key], err = simplify(v[key]); err != nil {
				return nil, err
			}
		}
	case []any:
		for i := range v {
			if v[i], err = simplify(v[i]); err != nil {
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
