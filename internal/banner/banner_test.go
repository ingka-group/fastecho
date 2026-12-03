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

func TestSection_NotTerminal_OneJSONLine(t *testing.T) {
	buf := setup(t, false)
	Section("Log configuration", "LOG_LEVEL (env)", "info", "msg", "x", "dangling")
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 1)
	var got map[string]string
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &got))
	assert.Equal(t, map[string]string{
		"level": "info", "ts": "2026-12-03T09:00:00Z", "msg": "startup",
		"section": "Log configuration", "log_level_env": "info", "field_msg": "x",
	}, got)
}

func TestSection_NotTerminal_EscapesValues(t *testing.T) {
	buf := setup(t, false)
	Section("DB", "dsn", "a=\"b\"\nc")
	var got map[string]string
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, "a=\"b\"\nc", got["dsn"])
}

func TestSection_Terminal_AlignedText(t *testing.T) {
	buf := setup(t, true)
	Section("Log configuration", "LOG_LEVEL (env)", "info")
	assert.Equal(t, "\nLog configuration\n  LOG_LEVEL (env)        : info\n", buf.String())
}

func TestPrintf_OnlyInTerminal(t *testing.T) {
	buf := setup(t, false)
	Printf("booting %s\n", "x")
	assert.Empty(t, buf.String())
}
