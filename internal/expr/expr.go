// SPDX-License-Identifier: Apache-2.0

// Package expr evaluates the expressions of users, which are in CEL
// (ADR-0016). A mapping reads an alert out of a payload, and a condition
// chooses alerts. An expression sees its variables and nothing else.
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
	"cel.dev/cel-go/common/env"
	"cel.dev/cel-go/common/overloads"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/ext"
	"cel.dev/cel-go/interpreter"

	"github.com/sonphfs/excubitorhq/internal/routing"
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
	return cel.NewCustomEnv(append(limits(MaxExpression),
		cel.Variable("payload", cel.DynType),
		cel.Container("expr"), // lets an expression say Alert, not expr.Alert
		ext.NativeTypes(reflect.TypeFor[Alert](), ext.ParseStructTags(true)),
	)...)
})

// limits returns the functions and the limits that all expressions have.
func limits(length int) []cel.EnvOption {
	return []cel.EnvOption{
		cel.StdLib(cel.StdLibSubset(env.NewLibrarySubset().AddExcludedFunctions(env.NewFunction(overloads.Matches)))),
		cel.OptionalTypes(),
		ext.Bindings(),
		ext.Strings(),
		ext.TwoVarComprehensions(),
		// Each of these can make a text of many gigabytes in one step out of
		// a small payload. CEL looks at the size of a result too late.
		disable("replace", "string_replace_string_string", cel.StringType, cel.StringType, cel.StringType, cel.StringType),
		disable("join", "list_join", cel.StringType, cel.ListType(cel.StringType)),
		disable("format", "string_format", cel.StringType, cel.StringType, cel.ListType(cel.DynType)),
		cel.Function(overloads.Matches,
			cel.Overload(overloads.Matches, []*cel.Type{cel.StringType, cel.StringType}, cel.BoolType),
			cel.MemberOverload(overloads.MatchesString, []*cel.Type{cel.StringType, cel.StringType}, cel.BoolType),
			cel.SingletonBinaryBinding(matches)),
		cel.ParserExpressionSizeLimit(length),
		cel.ParserRecursionLimit(maxNesting),
		cel.ExpressionNodeLimit(maxNodes),
		cel.RegexProgramSizeLimit(maxRegex),
		cel.ASTValidators(cel.ValidateRegexLiterals()),
	}
}

// disable takes a method away from the expressions. CEL wants to see one of
// its overloads for that.
func disable(name, overload string, result *cel.Type, arguments ...*cel.Type) cel.EnvOption {
	return cel.Function(name, cel.DisableDeclaration(true), cel.MemberOverload(overload, arguments, result))
}

// matches replaces the function of CEL, whose limit on the regular expression
// does not hold for the condition of a ? b : c. There, a text of the payload
// that was matched with itself took most of a minute.
func matches(text, pattern ref.Val) ref.Val {
	t, isText := text.(types.String)
	p, isPattern := pattern.(types.String)
	if !isText || !isPattern {
		return types.MaybeNoSuchOverloadErr(pattern)
	}
	compiled, err := types.CompileRegexWithLimit(string(p), maxRegex)
	if err != nil {
		return types.WrapErr(err)
	}
	return types.Bool(compiled.MatchString(string(t)))
}

// CompileError is a mistake in an expression. Line and Column start at 1.
type CompileError struct {
	Line, Column int
	Reason       string
}

func (e *CompileError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Reason)
}

// expression is what mappings and conditions have in common.
type expression struct {
	env *cel.Env
	ast *cel.Ast

	// Of one evaluation.
	maxCost uint64
	maxTime time.Duration
}

// Mapping is a compiled expression. Many goroutines can use it at once.
type Mapping struct{ expression }

// Compile checks an expression that makes an Alert. The error is a
// CompileError if the author of the expression can correct it.
func Compile(text string) (*Mapping, error) {
	env, err := environment()
	if err != nil {
		return nil, fmt.Errorf("prepare CEL: %w", err)
	}
	compiled, err := compile(env, text, cel.ObjectType("expr.Alert"), "an Alert{...}")
	if err != nil {
		return nil, err
	}
	return &Mapping{compiled}, nil
}

// compiling lets one goroutine at a time check an expression. An environment
// of CEL is changed when it describes a mistake, without a lock.
var compiling sync.Mutex

// compile checks an expression with a result of the type want, which words
// calls by its name.
func compile(env *cel.Env, text string, want *cel.Type, words string) (expression, error) {
	compiling.Lock()
	ast, issues := env.Compile(text)
	compiling.Unlock()
	if found := issues.Errors(); len(found) > 0 {
		first := found[0]
		return expression{}, &CompileError{Line: max(first.Location.Line(), 1), Column: max(first.Location.Column(), 0) + 1, Reason: first.Message}
	}
	if err := issues.Err(); err != nil {
		return expression{}, &CompileError{Line: 1, Column: 1, Reason: err.Error()}
	}
	if out := ast.OutputType(); !out.IsExactType(want) {
		return expression{}, &CompileError{Line: 1, Column: 1, Reason: "the result must be " + words + ", not " + cel.FormatCELType(out)}
	}
	e := expression{env, ast, maxCost, maxTime}
	if _, err := e.program(context.Background()); err != nil {
		return expression{}, &CompileError{Line: 1, Column: 1, Reason: err.Error()}
	}
	return e, nil
}

// program prepares one evaluation. It takes some microseconds and is not
// kept, because its meter belongs to ctx.
func (e *expression) program(ctx context.Context) (cel.Program, error) {
	return e.env.Program(e.ast, cel.CostTracking(meter{ctx}), cel.CostLimit(e.maxCost), cel.InterruptCheckFrequency(1))
}

// eval runs the expression within its limits.
func (e *expression) eval(ctx context.Context, variables map[string]any) (ref.Val, error) {
	ctx, cancel := context.WithTimeout(ctx, e.maxTime)
	defer cancel()
	program, err := e.program(ctx)
	if err != nil {
		return nil, err
	}
	out, _, err := program.ContextEval(ctx, variables)
	if err == nil {
		return out, nil // also if it comes late: an answer is better than none
	}
	if _, stopped := errors.AsType[interpreter.EvalCancelledError](err); stopped || ctx.Err() != nil {
		return nil, errTooMuchWork
	}
	return nil, err
}

var errTooMuchWork = errors.New("the expression takes too much work")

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
	out, err := m.eval(ctx, map[string]any{"payload": value})
	if errors.Is(err, errTooMuchWork) {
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

// maxCached is more than an organization is likely to have.
const maxCached = 1000

// Cache keeps compiled mappings. The zero value is ready.
type Cache struct{ cache[Mapping] }

// Compile is the function Compile, done once per expression.
func (c *Cache) Compile(text string) (*Mapping, error) { return c.get(text, Compile) }

// Read reads a payload as an integration does: with its expression, or with
// the preset of its source type if it has none. The error can be shown to a
// person.
func (c *Cache) Read(ctx context.Context, sourceType, expression string, payload []byte) (Alert, error) {
	if expression == "" {
		var found bool
		if expression, found = Preset(sourceType); !found {
			return Alert{}, errors.New("this version of the server has no preset for the source type " + sourceType)
		}
	}
	mapping, err := c.Compile(expression)
	if err != nil {
		return Alert{}, err
	}
	return mapping.Read(ctx, payload)
}

// Conditions keeps compiled conditions. The zero value is ready.
type Conditions struct{ cache[Condition] }

// Compile is the function CompileCondition, done once per expression.
func (c *Conditions) Compile(text string) (*Condition, error) { return c.get(text, CompileCondition) }

// maxRouting is the time for all rules of an alert together.
const maxRouting = time.Second

// Choose returns the first rule that an alert meets. The team may be at work
// or not.
func (c *Conditions) Choose(ctx context.Context, a Alert, rules []routing.Rule, atWork bool) routing.Choice {
	ctx, cancel := context.WithTimeout(ctx, maxRouting)
	defer cancel()
	return routing.Choose(rules, func(text string) (bool, error) {
		condition, err := c.Compile(text)
		if err != nil {
			return false, err
		}
		return condition.Met(ctx, Facts{Title: a.Title, Severity: a.Severity, Labels: a.Labels, WorkingHours: atWork})
	})
}

type cache[T any] struct {
	mu       sync.Mutex
	compiled map[string]result[T]
}

type result[T any] struct {
	expression *T
	err        error
}

func (c *cache[T]) get(text string, compile func(string) (*T, error)) (*T, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r, found := c.compiled[text]; found {
		return r.expression, r.err
	}
	compiled, err := compile(text)
	if c.compiled == nil || len(c.compiled) >= maxCached {
		c.compiled = map[string]result[T]{}
	}
	c.compiled[strings.Clone(text)] = result[T]{compiled, err}
	return compiled, err
}
