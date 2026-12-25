// SPDX-License-Identifier: Apache-2.0

// Package obs holds what the server reports about itself: logs and metrics.
// The conventions are in docs/observability.md.
package obs

import (
	"io"
	"log/slog"

	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/version"
)

// NewLogger returns the logger that every line of the server goes through.
// The text format is for reading along during development.
func NewLogger(w io.Writer, level slog.Level, text bool) *slog.Logger {
	options := &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				a.Value = slog.TimeValue(a.Value.Time().UTC())
			}
			// The last line of defence: no code should log a token (ADR-0020).
			switch a.Value.Kind() {
			case slog.KindString:
				a.Value = slog.StringValue(token.Mask(a.Value.String()))
			case slog.KindAny:
				if err, ok := a.Value.Any().(error); ok {
					a.Value = slog.StringValue(token.Mask(err.Error()))
				}
			}
			return a
		},
	}
	var handler slog.Handler = slog.NewJSONHandler(w, options)
	if text {
		handler = slog.NewTextHandler(w, options)
	}
	return slog.New(handler).With("version", version.Version)
}
