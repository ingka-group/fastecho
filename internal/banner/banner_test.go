// Copyright © 2026 Ingka Holding B.V. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// You may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package banner

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setup(t *testing.T, isTerminal bool) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	oldOut, oldTerm, oldNow := out, terminal, now
	out, terminal, now = &buf, isTerminal, func() time.Time { return time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { out, terminal, now = oldOut, oldTerm, oldNow })
	return &buf
}

func TestPrintSection_NotTerminal_OneJSONLine(t *testing.T) {
	buf := setup(t, false)
	PrintSection("Log configuration", "LOG_LEVEL (env)", "info", "msg", "x", "dangling")
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 1)
	var got map[string]string
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &got))
	assert.Equal(t, map[string]string{
		"level": "info", "ts": "2026-12-03T09:00:00Z", "msg": "startup",
		"section": "Log configuration", "log_level_env": "info", "field_msg": "x",
	}, got)
}

func TestPrintSection_NotTerminal_EscapesValues(t *testing.T) {
	buf := setup(t, false)
	PrintSection("DB", "dsn", "a=\"b\"\nc&d=<e>")
	assert.NotContains(t, buf.String(), `\u0026`)
	assert.NotContains(t, buf.String(), `\u003c`)
	var got map[string]string
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, "a=\"b\"\nc&d=<e>", got["dsn"])
}

func TestPrintSection_Terminal_AlignedText(t *testing.T) {
	buf := setup(t, true)
	PrintSection("Log configuration", "LOG_LEVEL (env)", "info")
	assert.Equal(t, "\nLog configuration\n  LOG_LEVEL (env)        : info\n", buf.String())
}

func TestPrintBoot_Terminal(t *testing.T) {
	buf := setup(t, true)
	PrintBoot("v0.18.0")
	assert.Equal(t, "\n⚡ fastecho v0.18.0: booting\n", buf.String())
}

func TestPrintBoot_NotTerminal_OneJSONLine(t *testing.T) {
	buf := setup(t, false)
	PrintBoot("v0.18.0")
	var got map[string]string
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, map[string]string{
		"level": "info", "ts": "2026-12-03T09:00:00Z", "msg": "startup",
		"fastecho_version": "v0.18.0",
	}, got)
}

func TestPrintToTerminal_OnlyInTerminal(t *testing.T) {
	buf := setup(t, false)
	PrintToTerminal("booting %s\n", "x")
	assert.Empty(t, buf.String())
}

func TestPrintList_Terminal_PrintsItems(t *testing.T) {
	buf := setup(t, true)
	PrintList("Routes configuration", "routes", []string{"GET    /a", "POST   /b"})
	assert.Equal(t, "\nRoutes configuration\n  GET    /a\n  POST   /b\n\n", buf.String())
}

func TestPrintList_NotTerminal_PrintsJSONArray(t *testing.T) {
	buf := setup(t, false)
	PrintList("Routes configuration", "routes", []string{"GET    /a", "POST   /b"})
	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, "info", got["level"])
	assert.Equal(t, "2026-12-03T09:00:00Z", got["ts"])
	assert.Equal(t, "startup", got["msg"])
	assert.Equal(t, "Routes configuration", got["section"])
	assert.Equal(t, []any{"GET    /a", "POST   /b"}, got["routes"])
}

func TestPrintList_NotTerminal_NilSliceIsEmptyArray(t *testing.T) {
	buf := setup(t, false)
	PrintList("Routes configuration", "routes", nil)
	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, []any{}, got["routes"])
}
