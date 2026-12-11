// Copyright © 2026 Ingka Holding B.V. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// You may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// 	  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package env

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetLogLevel(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", "info"},
		{"debug", "debug"}, {"info", "info"}, {"warn", "warn"}, {"error", "error"},
		{"INFO", "info"},
		{"dev", "info"}, {"test", "info"}, {"prod", "info"},
		{"verbose", "info"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Setenv(LogLevel, tt.in)
			assert.Equal(t, tt.want, GetLogLevel())
		})
	}
}

func TestNewLogLevelVar_SetEnv(t *testing.T) {
	valid := []struct{ in, want string }{
		{"", "info"},
		{"debug", "debug"},
		{"info", "info"},
		{"warn", "warn"},
		{"error", "error"},
	}
	for _, tt := range valid {
		t.Run("valid_"+tt.in, func(t *testing.T) {
			t.Setenv(LogLevel, tt.in)
			m := Map{LogLevel: NewLogLevelVar()}
			assert.NoError(t, m.SetEnv())
			assert.Equal(t, tt.want, m[LogLevel].Value)
		})
	}

	for _, invalid := range []string{"dev", "test", "prod", "INFO", "verbose"} {
		t.Run("invalid_"+invalid, func(t *testing.T) {
			t.Setenv(LogLevel, invalid)
			m := Map{LogLevel: NewLogLevelVar()}
			assert.Error(t, m.SetEnv())
		})
	}
}
