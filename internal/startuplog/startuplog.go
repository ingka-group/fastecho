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

// Package startuplog writes structured JSON startup lines to stdout at info
// level, independent of LOG_LEVEL. It lives under internal/ so services cannot
// mistake it for a general-purpose application logger.
package startuplog

import (
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// New returns a JSON logger at InfoLevel that writes to stdout without caller
// or stacktrace fields.
func New() (*zap.Logger, error) {
	cfg := zap.NewProductionConfig()
	cfg.Level = zap.NewAtomicLevelAt(zapcore.InfoLevel)
	cfg.DisableCaller = true
	cfg.DisableStacktrace = true
	cfg.EncoderConfig.EncodeLevel = zapcore.LowercaseLevelEncoder
	cfg.EncoderConfig.EncodeTime = zapcore.RFC3339TimeEncoder
	cfg.OutputPaths = []string{"stdout"}
	return cfg.Build()
}

// Section logs one startup configuration line for section with fields.
func Section(section string, fields ...zap.Field) {
	logger, err := New()
	if err != nil {
		return
	}
	defer func() { _ = logger.Sync() }()
	all := make([]zap.Field, 0, 1+len(fields))
	all = append(all, zap.String("section", section))
	all = append(all, fields...)
	logger.Info("startup", all...)
}
