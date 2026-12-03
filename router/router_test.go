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
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestPrintRoutes_LogsSortedRoutes(t *testing.T) {
	obs, logs := observer.New(zap.InfoLevel)
	e := echo.New()
	e.POST("/b", nil)
	e.GET("/a", nil)

	r := &Router{logger: zap.New(obs)}
	r.PrintRoutes(e)

	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	assert.Equal(t, "startup", entry.Message)
	ctx := entry.ContextMap()
	assert.Equal(t, "Routes configuration", ctx["section"])
	assert.Equal(t, []any{"GET /a", "POST /b"}, ctx["routes"])
}
