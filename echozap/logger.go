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

package echozap

import (
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/ingka-group/fastecho/env"
)

// ZapLevel maps the log level to a zapcore.Level
func ZapLevel(level string) zapcore.Level {
	switch level {
	case env.ErrorLogLevel:
		return zapcore.ErrorLevel
	//lint:ignore SA1019 keep deprecated alias for direct ZapLevel callers
	case env.WarnLogLevel, env.ProdLogLevel:
		return zapcore.WarnLevel
	//lint:ignore SA1019 keep deprecated alias for direct ZapLevel callers
	case env.InfoLogLevel, env.TestLogLevel:
		return zapcore.InfoLevel
	default:
		return zapcore.DebugLevel
	}
}

// Options configures the logger built by NewWithOptions.
type Options struct {
	// Tracing drops stack traces from error logs, because the trace already
	// points at the failing span.
	Tracing bool
}

// New provides a JSON structured logger that writes to stdout.
// The level is read from LOG_LEVEL, defaulting to info when unset or unknown.
func New() (*zap.Logger, error) {
	return NewWithOptions(Options{})
}

// NewWithOptions is New with Options.
func NewWithOptions(o Options) (*zap.Logger, error) {
	return newConfig(env.GetLogLevel(), o).Build()
}

// newConfig builds the same JSON config for every level, starting from zap's
// production config so all environments log alike.
func newConfig(level string, o Options) zap.Config {
	config := zap.NewProductionConfig()
	config.Level = zap.NewAtomicLevelAt(ZapLevel(level))

	// Use lowercase to prevent flakiness in log coloring in common tooling like Loki.
	config.EncoderConfig.EncodeLevel = zapcore.LowercaseLevelEncoder

	// Use human-readable timestamp
	config.EncoderConfig.EncodeTime = zapcore.RFC3339TimeEncoder

	// Make sure info level messages are written to stdout in all envs
	config.OutputPaths = []string{"stdout"}

	// With tracing on, the error is recorded on the request span, which shows
	// where the request failed; the stack trace would only add noise.
	config.DisableStacktrace = o.Tracing

	// Keep every line while debugging; sampling drops repeated messages.
	if level == env.DebugLogLevel {
		config.Sampling = nil
	}

	return config
}
