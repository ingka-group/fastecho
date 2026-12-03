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

// Package db opens gorm databases that log JSON through zap.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/utils"

	"github.com/ingka-group/fastecho/fctx"
)

type gormLogger struct {
	z                  *zap.Logger
	slowQueryThreshold time.Duration
	maxLoggedSQLBytes  int
	level              logger.LogLevel
}

// NewLogger returns a gorm logger that writes through z. The gorm level
// follows z: debug logs every query, warn logs slow queries and errors,
// anything higher logs errors only. A slowQueryThreshold of 0 disables
// slow-query logging.
func NewLogger(z *zap.Logger, slowQueryThreshold time.Duration) logger.Interface {
	return newLogger(z, slowQueryThreshold, DefaultMaxLoggedSQLBytes)
}

func newLogger(z *zap.Logger, slowQueryThreshold time.Duration, maxLoggedSQLBytes int) logger.Interface {
	if z == nil {
		z = zap.NewNop()
	}

	level := logger.Error
	switch {
	case z.Core().Enabled(zapcore.DebugLevel):
		level = logger.Info
	case z.Core().Enabled(zapcore.WarnLevel):
		level = logger.Warn
	}

	return &gormLogger{
		z:                  z.WithOptions(zap.WithCaller(false), zap.AddStacktrace(zapcore.FatalLevel+1)),
		slowQueryThreshold: slowQueryThreshold,
		maxLoggedSQLBytes:  maxLoggedSQLBytes,
		level:              level,
	}
}

func (l *gormLogger) LogMode(level logger.LogLevel) logger.Interface {
	c := *l
	c.level = level
	return &c
}

func (l *gormLogger) Info(ctx context.Context, msg string, args ...any) {
	if l.level >= logger.Info {
		l.z.Info(fmt.Sprintf(msg, args...), fctx.Fields(ctx)...)
	}
}

func (l *gormLogger) Warn(ctx context.Context, msg string, args ...any) {
	if l.level >= logger.Warn {
		l.z.Warn(fmt.Sprintf(msg, args...), fctx.Fields(ctx)...)
	}
}

func (l *gormLogger) Error(ctx context.Context, msg string, args ...any) {
	if l.level >= logger.Error {
		l.z.Error(fmt.Sprintf(msg, args...), fctx.Fields(ctx)...)
	}
}

func (l *gormLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if l.level <= logger.Silent {
		return
	}

	elapsed := time.Since(begin)
	failed := err != nil && !errors.Is(err, gorm.ErrRecordNotFound)
	slow := l.slowQueryThreshold > 0 && elapsed > l.slowQueryThreshold

	fields := func(caller string) []zap.Field {
		sql, rows := fc()
		return append(fctx.Fields(ctx),
			zap.String("caller", caller),
			zap.Float64("elapsed_ms", float64(elapsed.Nanoseconds())/1e6),
			zap.Int64("rows", rows),
			zap.String("sql", truncateSQL(sql, l.maxLoggedSQLBytes)),
		)
	}

	switch {
	case failed && l.level >= logger.Error:
		l.z.Error("query failed", append(fields(utils.FileWithLineNum()), zap.Error(err))...)
	case slow && l.level >= logger.Warn:
		l.z.Warn("slow query", fields(utils.FileWithLineNum())...)
	case l.level >= logger.Info:
		if l.z.Core().Enabled(zapcore.DebugLevel) {
			l.z.Debug("query", fields(utils.FileWithLineNum())...)
		} else {
			l.z.Info("query", fields(utils.FileWithLineNum())...)
		}
	}
}
