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

package router

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ingka-group/fastecho/internal/banner"
)

func TestPrintRoutes_NotTerminal_PrintsJSONArray(t *testing.T) {
	var buf bytes.Buffer
	banner.SetForTest(t, &buf, false)
	e := echo.New()
	e.POST("/b", nil)
	e.GET("/a", nil)
	(&Router{}).PrintRoutes(e)
	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, "Routes configuration", got["section"])
	assert.Equal(t, []any{"GET    /a", "POST   /b"}, got["routes"])
}

func TestPrintRoutes_Terminal_PrintsSortedList(t *testing.T) {
	var buf bytes.Buffer
	banner.SetForTest(t, &buf, true)
	e := echo.New()
	e.POST("/b", nil)
	e.GET("/a", nil)
	(&Router{}).PrintRoutes(e)
	assert.Equal(t, "\nRoutes configuration\n  GET    /a\n  POST   /b\n\n", buf.String())
}
