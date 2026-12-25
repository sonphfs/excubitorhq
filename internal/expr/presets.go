// SPDX-License-Identifier: Apache-2.0

package expr

import (
	"embed"
	"io/fs"
	"maps"
	"path"
	"slices"
	"sync"
)

//go:embed presets/*/mapping.cel
var presetFiles embed.FS

var presets = sync.OnceValue(func() map[string]string {
	expressions := map[string]string{}
	files, err := fs.Glob(presetFiles, "presets/*/mapping.cel")
	if err != nil {
		panic(err) // the pattern is a constant
	}
	for _, file := range files {
		text, err := presetFiles.ReadFile(file)
		if err != nil {
			panic(err) // the file is in the binary
		}
		expressions[path.Base(path.Dir(file))] = string(text)
	}
	return expressions
})

// Preset returns the expression for the payloads of a tool. A preset is a
// directory in presets/, see the README there.
func Preset(name string) (expression string, found bool) {
	expression, found = presets()[name]
	return expression, found
}

// Presets returns the names of the presets in alphabetical order.
func Presets() []string { return slices.Sorted(maps.Keys(presets())) }
