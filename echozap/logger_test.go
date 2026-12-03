// Copyright © 2024 Ingka Holding B.V. All Rights Reserved.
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

package echozap

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/ingka-group/fastecho/env"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name     string
		logLevel string
	}{
		{
			name:     "ok: log message NO env happy path",
			logLevel: "",
		},
		{
			name:     "ok: log message WARN level happy path",
			logLevel: "warn",
		},
		{
			name:     "ok: log message INFO level happy path",
			logLevel: "info",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(env.LogLevel, test.logLevel)
			logger, err := New()

			assert.NoError(t, err)

			obs, logs := observer.New(zap.DebugLevel)
			logger = zap.New(zapcore.NewTee(logger.Core(), obs))

			message := "foo"
			logger.Info(message)
			assert.Equal(t, 1, logs.Len())

			logMessage := logs.AllUntimed()[0].Entry.Message
			assert.Equal(t, message, logMessage)
		})
	}
}

func TestNewConfig_SameEncodingForEveryLevel(t *testing.T) {
	for _, lvl := range []string{"debug", "info", "warn", "error"} {
		cfg := newConfig(lvl, Options{})
		assert.Equal(t, "json", cfg.Encoding)
		assert.Equal(t, ZapLevel(lvl), cfg.Level.Level())
		assert.False(t, cfg.Development)
		assert.Equal(t, []string{"stdout"}, cfg.OutputPaths)
	}
}

func TestNewConfig_TracingDropsStacktrace(t *testing.T) {
	assert.True(t, newConfig("info", Options{Tracing: true}).DisableStacktrace)
	assert.False(t, newConfig("info", Options{Tracing: false}).DisableStacktrace)
}

func TestZapLevel(t *testing.T) {
	assert.Equal(t, zapcore.DebugLevel, ZapLevel(env.DebugLogLevel))
	assert.Equal(t, zapcore.InfoLevel, ZapLevel(env.InfoLogLevel))
	assert.Equal(t, zapcore.WarnLevel, ZapLevel(env.WarnLogLevel))
	assert.Equal(t, zapcore.ErrorLevel, ZapLevel(env.ErrorLogLevel))

	// Deprecated aliases for direct ZapLevel callers.
	//lint:ignore SA1019 testing deprecated alias compatibility
	assert.Equal(t, zapcore.DebugLevel, ZapLevel(env.DevLogLevel))
	//lint:ignore SA1019 testing deprecated alias compatibility
	assert.Equal(t, zapcore.InfoLevel, ZapLevel(env.TestLogLevel))
	//lint:ignore SA1019 testing deprecated alias compatibility
	assert.Equal(t, zapcore.WarnLevel, ZapLevel(env.ProdLogLevel))
}

func TestNewConfig_NoSamplingAtDebug(t *testing.T) {
	assert.Nil(t, newConfig("debug", Options{}).Sampling)
	assert.NotNil(t, newConfig("info", Options{}).Sampling)
}
