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
		cfg := newConfig(lvl)
		assert.Equal(t, "json", cfg.Encoding)
		assert.Equal(t, ZapLevel(lvl), cfg.Level.Level())
		assert.False(t, cfg.Development)
		assert.Equal(t, []string{"stdout"}, cfg.OutputPaths)
	}
}

func TestNew_StacktraceBehavior(t *testing.T) {
	t.Setenv(env.LogLevel, "info")

	obsCore, logs := observer.New(zapcore.InfoLevel)
	logger, err := New(zap.WrapCore(func(zapcore.Core) zapcore.Core { return obsCore }))
	assert.NoError(t, err)

	logger.Error("err without stack")
	logger.DPanic("dpanic with stack")

	entries := logs.AllUntimed()
	assert.Len(t, entries, 2)
	assert.True(t, entries[0].Caller.Defined)
	assert.Empty(t, entries[0].Stack)
	assert.NotEmpty(t, entries[1].Stack)
}

func TestNew_CallerOptionOverridesStacktrace(t *testing.T) {
	t.Setenv(env.LogLevel, "info")

	obsCore, logs := observer.New(zapcore.InfoLevel)
	logger, err := New(
		zap.WrapCore(func(zapcore.Core) zapcore.Core { return obsCore }),
		zap.AddStacktrace(zapcore.ErrorLevel),
	)
	assert.NoError(t, err)

	logger.Error("err with stack")

	entries := logs.AllUntimed()
	assert.Len(t, entries, 1)
	assert.NotEmpty(t, entries[0].Stack)
}

func TestZapLevel(t *testing.T) {
	assert.Equal(t, zapcore.DebugLevel, ZapLevel(env.DebugLogLevel))
	assert.Equal(t, zapcore.InfoLevel, ZapLevel(env.InfoLogLevel))
	assert.Equal(t, zapcore.WarnLevel, ZapLevel(env.WarnLogLevel))
	assert.Equal(t, zapcore.ErrorLevel, ZapLevel(env.ErrorLogLevel))
}

func TestNewConfig_NoSamplingAtDebug(t *testing.T) {
	assert.Nil(t, newConfig("debug").Sampling)
	assert.NotNil(t, newConfig("info").Sampling)
}
