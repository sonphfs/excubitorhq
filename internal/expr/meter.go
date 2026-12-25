// SPDX-License-Identifier: Apache-2.0

package expr

import (
	"context"
	"math"

	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
)

const (
	// regexSteps is how many steps of a regular expression take as long as
	// one other operation.
	regexSteps = 16
	// textPerCost is how many bytes of text are charged as one operation. It
	// is CEL's own number.
	textPerCost = 10
)

// meter corrects what CEL charges for a call where that is far below the
// work, and ends an evaluation that is out of time. CEL itself looks at the
// time in loops only.
//
// CEL's own limit on memory is no help: it measures a list again after each
// item that a loop adds, which is slow for the payload of an honest source.
type meter struct{ ctx context.Context }

// CallCost implements cost.ActualCostEstimator. It runs after each call. For
// nil CEL takes its own estimate.
func (m meter) CallCost(function, _ string, args []ref.Val, result ref.Val) *uint64 {
	if m.ctx.Err() != nil {
		return charge(math.MaxInt64) // more than any limit
	}
	switch function {
	case "matches": // CEL goes by the length of the pattern, but 10 characters can make 100 instructions
		if len(args) != 2 {
			return nil
		}
		text, isText := args[0].(types.String)
		pattern, isPattern := args[1].(types.String)
		if !isText || !isPattern {
			return nil
		}
		size, err := types.RegexProgramSize(string(pattern))
		if err != nil {
			return nil // the call has failed too
		}
		return charge(len(text) * size / regexSteps)
	case "split":
		return charge(textLength(args)/textPerCost + listSize(result))
	case "_+_":
		if _, isList := result.(traits.Lister); isList {
			// The left list stays as it is. A loop adds its items this way,
			// so to charge for the whole list would punish a long payload.
			return charge(listSize(args[len(args)-1]))
		}
	}
	// A new text takes memory, and its function has read the old ones.
	if length := textLength([]ref.Val{result}); length > 0 {
		return charge((textLength(args) + length) / textPerCost)
	}
	return nil
}

func textLength(values []ref.Val) int {
	length := 0
	for _, value := range values {
		switch v := value.(type) {
		case types.String:
			length += len(v)
		case types.Bytes:
			length += len(v)
		}
	}
	return length
}

func listSize(value ref.Val) int {
	if list, ok := value.(traits.Lister); ok {
		if size, ok := list.Size().(types.Int); ok {
			return int(size)
		}
	}
	return 0
}

func charge(cost int) *uint64 {
	total := 1 + uint64(max(cost, 0))
	return &total
}
