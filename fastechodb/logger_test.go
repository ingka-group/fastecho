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

package fastechodb

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/utils/tests"
)

func observed(lvl zapcore.Level) (*zap.Logger, *observer.ObservedLogs) {
	core, logs := observer.New(lvl)
	return zap.New(core), logs
}

func traceQuery(ctx context.Context, l logger.Interface, elapsed time.Duration, err error) {
	l.Trace(ctx, time.Now().Add(-elapsed), func() (string, int64) { return "SELECT 1", 3 }, err)
}

func TestLogger_InfoLevelLogsOnlySlowQueries(t *testing.T) {
	z, logs := observed(zapcore.InfoLevel)
	l := newLogger(z, 200*time.Millisecond)
	traceQuery(context.Background(), l, 10*time.Millisecond, nil)
	traceQuery(context.Background(), l, 300*time.Millisecond, nil)
	require.Equal(t, 1, logs.Len())
	e := logs.All()[0]
	assert.Equal(t, zapcore.WarnLevel, e.Level)
	assert.Equal(t, "slow query", e.Message)
	assert.Equal(t, "SELECT 1", e.ContextMap()["sql"])
	assert.EqualValues(t, 3, e.ContextMap()["rows"])
	assert.Contains(t, e.ContextMap(), "caller")
	assert.Contains(t, e.ContextMap(), "elapsed_ms")
}

func TestLogger_DebugLevelLogsEveryQuery(t *testing.T) {
	z, logs := observed(zapcore.DebugLevel)
	traceQuery(context.Background(), newLogger(z, time.Second), time.Millisecond, nil)
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, zapcore.DebugLevel, logs.All()[0].Level)
	assert.Equal(t, "query", logs.All()[0].Message)
}

func TestLogger_ZeroThresholdDisablesSlowLogging(t *testing.T) {
	z, logs := observed(zapcore.InfoLevel)
	traceQuery(context.Background(), newLogger(z, 0), time.Hour, nil)
	assert.Zero(t, logs.Len())
}

func TestLogger_ErrorsButNotRecordNotFound(t *testing.T) {
	z, logs := observed(zapcore.ErrorLevel)
	l := newLogger(z, 0)
	traceQuery(context.Background(), l, time.Hour, gorm.ErrRecordNotFound)
	traceQuery(context.Background(), l, time.Millisecond, errors.New("boom"))
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, zapcore.ErrorLevel, logs.All()[0].Level)
	assert.Equal(t, "query failed", logs.All()[0].Message)
}

func TestLogger_RecordNotFoundStillLogsSlowQueries(t *testing.T) {
	z, logs := observed(zapcore.InfoLevel)
	traceQuery(context.Background(), newLogger(z, 200*time.Millisecond), 300*time.Millisecond, gorm.ErrRecordNotFound)
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, zapcore.WarnLevel, logs.All()[0].Level)
	assert.Equal(t, "slow query", logs.All()[0].Message)
}

func TestLogger_RecordNotFoundStillLogsAtDebug(t *testing.T) {
	z, logs := observed(zapcore.DebugLevel)
	traceQuery(context.Background(), newLogger(z, time.Second), time.Millisecond, gorm.ErrRecordNotFound)
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, zapcore.DebugLevel, logs.All()[0].Level)
	assert.Equal(t, "query", logs.All()[0].Message)
}

func TestLogger_LogModeInfoLogsWhenZapAtInfoLevel(t *testing.T) {
	z, logs := observed(zapcore.InfoLevel)
	traceQuery(context.Background(), newLogger(z, time.Second).LogMode(logger.Info), time.Millisecond, nil)
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, zapcore.InfoLevel, logs.All()[0].Level)
	assert.Equal(t, "query", logs.All()[0].Message)
}

func TestLogger_FollowsAtomicLevelChanges(t *testing.T) {
	atom := zap.NewAtomicLevelAt(zapcore.InfoLevel)
	core, logs := observer.New(atom)
	l := newLogger(zap.New(core), 200*time.Millisecond)

	// Info: ordinary query is suppressed.
	traceQuery(context.Background(), l, time.Millisecond, nil)
	assert.Zero(t, logs.Len())

	// Info -> Debug: ordinary query logs at debug.
	atom.SetLevel(zapcore.DebugLevel)
	traceQuery(context.Background(), l, time.Millisecond, nil)
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, zapcore.DebugLevel, logs.All()[0].Level)
	assert.Equal(t, "query", logs.All()[0].Message)

	// Debug -> Info: ordinary query is suppressed again (not logged at info), slow query still logs at warn.
	atom.SetLevel(zapcore.InfoLevel)
	traceQuery(context.Background(), l, time.Millisecond, nil)
	assert.Equal(t, 1, logs.Len())
	traceQuery(context.Background(), l, 300*time.Millisecond, nil)
	require.Equal(t, 2, logs.Len())
	assert.Equal(t, zapcore.WarnLevel, logs.All()[1].Level)
	assert.Equal(t, "slow query", logs.All()[1].Message)
}

func TestLogger_LogModeOverrideSurvivesAtomicLevelChanges(t *testing.T) {
	atom := zap.NewAtomicLevelAt(zapcore.DebugLevel)
	core, logs := observer.New(atom)
	l := newLogger(zap.New(core), time.Second).LogMode(logger.Info)

	atom.SetLevel(zapcore.InfoLevel)
	traceQuery(context.Background(), l, time.Millisecond, nil)
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, zapcore.InfoLevel, logs.All()[0].Level)
	assert.Equal(t, "query", logs.All()[0].Message)
}

func TestLogger_CallerPointsToQueryCallSite(t *testing.T) {
	z, logs := observed(zapcore.DebugLevel)
	gdb, err := gorm.Open(tests.DummyDialector{}, &gorm.Config{
		DryRun:               true,
		DisableAutomaticPing: true,
		Logger:               newLogger(z, time.Second),
	})
	require.NoError(t, err)
	gdb.Exec("SELECT 1")
	require.Equal(t, 1, logs.Len())
	caller, _ := logs.All()[0].ContextMap()["caller"].(string)
	assert.Contains(t, caller, "logger_test.go:")
	assert.NotContains(t, caller, "fastechodb/logger.go:")
}

func TestLogger_NilZapDoesNotPanic(t *testing.T) {
	assert.NotPanics(t, func() {
		traceQuery(context.Background(), newLogger(nil, time.Millisecond), time.Hour, errors.New("boom"))
	})
}

func TestLogger_SilentLogsNothing(t *testing.T) {
	z, logs := observed(zapcore.DebugLevel)
	traceQuery(context.Background(), newLogger(z, time.Millisecond).LogMode(logger.Silent), time.Hour, errors.New("boom"))
	assert.Zero(t, logs.Len())
}

func TestLogger_NoTraceFieldsWithoutSpan(t *testing.T) {
	z, logs := observed(zapcore.DebugLevel)
	traceQuery(context.Background(), newLogger(z, time.Second), time.Millisecond, nil)
	assert.NotContains(t, logs.All()[0].ContextMap(), "trace_id")
}

func TestLogger_AddsTraceIDFromContext(t *testing.T) {
	z, logs := observed(zapcore.DebugLevel)
	ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID{1}, SpanID: trace.SpanID{1}, TraceFlags: trace.FlagsSampled,
	}))
	traceQuery(ctx, newLogger(z, time.Second), time.Millisecond, nil)
	assert.Equal(t, "01000000000000000000000000000000", logs.All()[0].ContextMap()["trace_id"])
}

func TestLogger_TruncatesLongSQL(t *testing.T) {
	z, logs := observed(zapcore.DebugLevel)
	huge := "INSERT INTO t VALUES " + strings.Repeat("('é'),", 10<<20/7)
	newLogger(z, time.Second).Trace(context.Background(), time.Now(), func() (string, int64) { return huge, 1 }, nil)
	got, _ := logs.All()[0].ContextMap()["sql"].(string)
	assert.LessOrEqual(t, len(got), 2048)
	assert.True(t, utf8.ValidString(got))
}

func TestTruncateSQL_KeepsValidUTF8(t *testing.T) {
	q := strings.Repeat("é", 2000) // 4000 bytes
	got := truncateSQL(q)
	assert.LessOrEqual(t, len(got), 2048)
	assert.True(t, utf8.ValidString(got))
}
