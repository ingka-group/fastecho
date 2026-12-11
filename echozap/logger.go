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
	case env.WarnLogLevel:
		return zapcore.WarnLevel
	case env.InfoLogLevel:
		return zapcore.InfoLevel
	default:
		return zapcore.DebugLevel
	}
}

// New returns a JSON logger writing to stdout, configured from LOG_LEVEL
// (defaulting to info). Pass zap options to override defaults.
func New(opts ...zap.Option) (*zap.Logger, error) {
	buildOpts := append([]zap.Option{zap.AddStacktrace(zapcore.DPanicLevel)}, opts...)
	return newConfig(env.GetLogLevel()).Build(buildOpts...)
}

func newConfig(level string) zap.Config {
	config := zap.NewProductionConfig()
	config.Level = zap.NewAtomicLevelAt(ZapLevel(level))

	// Use lowercase to prevent flakiness in log coloring in common tooling like Loki.
	config.EncoderConfig.EncodeLevel = zapcore.LowercaseLevelEncoder

	// Use human-readable timestamp
	config.EncoderConfig.EncodeTime = zapcore.RFC3339TimeEncoder

	// Make sure info level messages are written to stdout in all envs
	config.OutputPaths = []string{"stdout"}

	// Error-level stack traces only capture the logging call site after unwinding.
	config.DisableStacktrace = true

	// Avoid dropping repeated lines at debug level.
	if level == env.DebugLogLevel {
		config.Sampling = nil
	}

	return config
}
