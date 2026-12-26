// SPDX-License-Identifier: Apache-2.0

package obs

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/token"
)

func TestLogLine(t *testing.T) {
	var out bytes.Buffer
	logger := NewLogger(&out, slog.LevelInfo, false)
	logger.Debug("hidden")
	logger.Info("shown", "attempt", 2)
	var line struct {
		Time                time.Time
		Level, Msg, Version string
		Attempt             int
	}
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatalf("not one JSON line: %s", out.String())
	}
	if line.Msg != "shown" || line.Level != "INFO" || line.Version == "" || line.Attempt != 2 || line.Time.Location() != time.UTC {
		t.Errorf("line = %s", out.String())
	}

	out.Reset()
	NewLogger(&out, slog.LevelDebug, true).Debug("shown")
	if !strings.Contains(out.String(), "level=DEBUG msg=shown") {
		t.Errorf("text line = %s", out.String())
	}
}

func TestLogsHideTokens(t *testing.T) {
	raw := token.New(token.Integration)
	for _, text := range []bool{false, true} {
		var out bytes.Buffer
		logger := NewLogger(&out, slog.LevelInfo, text).With("with", raw)
		logger.Info("message "+raw, "url", "/v1/ingest/generic/"+raw, "error", errors.New("bad "+raw), slog.Group("group", "inner", raw))
		if strings.Contains(out.String(), raw) || strings.Count(out.String(), token.Prefix(raw)+"...") != 5 {
			t.Errorf("text %t: %s", text, out.String())
		}
	}
}
