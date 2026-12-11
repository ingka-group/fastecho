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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/utils/tests"
)

func TestOpen_UsesFastechoLoggerByDefault(t *testing.T) {
	gdb, err := open(tests.DummyDialector{}, time.Second, WithLogger(zap.NewNop()))
	require.NoError(t, err)
	assert.IsType(t, &gormLogger{}, gdb.Config.Logger)
}

func TestOpen_KeepsCallerLogger(t *testing.T) {
	own := logger.Discard
	gdb, err := open(tests.DummyDialector{}, time.Second, WithGormConfig(&gorm.Config{Logger: own, DisableAutomaticPing: true}))
	require.NoError(t, err)
	assert.Equal(t, own, gdb.Config.Logger)
}

type mutatingDialector struct {
	tests.DummyDialector
}

func (m mutatingDialector) Initialize(gdb *gorm.DB) error {
	if err := m.DummyDialector.Initialize(gdb); err != nil {
		return err
	}
	gdb.ClauseBuilders["VALUES"] = func(clause.Clause, clause.Builder) {}
	return nil
}

type noopPlugin struct{}

func (noopPlugin) Name() string              { return "noop" }
func (noopPlugin) Initialize(*gorm.DB) error { return nil }

func TestOpen_DoesNotMutateCallerConfigMaps(t *testing.T) {
	callerBuilder := func(clause.Clause, clause.Builder) {}
	cfg := &gorm.Config{
		DisableAutomaticPing: true,
		ClauseBuilders: map[string]clause.ClauseBuilder{
			"CUSTOM": callerBuilder,
		},
		Plugins: map[string]gorm.Plugin{},
	}

	gdb, err := open(mutatingDialector{}, time.Second, WithGormConfig(cfg), WithLogger(zap.NewNop()))
	require.NoError(t, err)
	require.NoError(t, gdb.Use(noopPlugin{}))

	assert.NotContains(t, cfg.ClauseBuilders, "VALUES")
	assert.Contains(t, cfg.ClauseBuilders, "CUSTOM")
	assert.Contains(t, gdb.Config.ClauseBuilders, "VALUES")
	assert.NotContains(t, cfg.Plugins, "noop")
	assert.Contains(t, gdb.Config.Plugins, "noop")
}

func TestOpen_DoesNotMutateCallerConfig(t *testing.T) {
	cfg := &gorm.Config{DisableAutomaticPing: true}
	_, err := open(tests.DummyDialector{}, time.Second, WithGormConfig(cfg), WithLogger(zap.NewNop()))
	require.NoError(t, err)
	assert.Nil(t, cfg.Logger)
}

func TestOpen_WithNilGormConfigIsNoOp(t *testing.T) {
	gdb, err := open(tests.DummyDialector{}, time.Second, WithGormConfig(nil), WithLogger(zap.NewNop()))
	require.NoError(t, err)
	assert.IsType(t, &gormLogger{}, gdb.Config.Logger)
}

func TestOpen_LogSlowQueriesOption(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	gdb, err := open(tests.DummyDialector{}, time.Hour, WithLogger(zap.New(core)), WithLogSlowQueries(time.Nanosecond))
	require.NoError(t, err)
	gdb.Config.Logger.Trace(context.Background(), time.Now().Add(-time.Millisecond), func() (string, int64) { return "SELECT 1", 0 }, nil)
	assert.Equal(t, 1, logs.FilterMessage("slow query").Len())

	got, ok := slowQueryThreshold(gdb)
	assert.True(t, ok)
	assert.Equal(t, time.Nanosecond, got)
}

func TestSlowQueryThreshold_CallerLogger(t *testing.T) {
	gdb, err := open(tests.DummyDialector{}, time.Second, WithGormConfig(&gorm.Config{Logger: logger.Discard, DisableAutomaticPing: true}))
	require.NoError(t, err)
	_, ok := slowQueryThreshold(gdb)
	assert.False(t, ok)
}

func TestOpen_IgnoresNilOption(t *testing.T) {
	_, err := open(tests.DummyDialector{}, time.Second, nil, WithLogger(zap.NewNop()))
	require.NoError(t, err)
}

func TestSlowQueryThreshold_NilDB(t *testing.T) {
	d, ok := slowQueryThreshold(nil)
	assert.False(t, ok)
	assert.Zero(t, d)
}

func TestOpen_TracesByDefault(t *testing.T) {
	rec := recordSpans(t)
	gdb, err := open(tests.DummyDialector{}, time.Second, WithGormConfig(&gorm.Config{DryRun: true, DisableAutomaticPing: true}), WithLogger(zap.NewNop()))
	require.NoError(t, err)
	ctx, parent := requestContext(t)
	gdb.WithContext(ctx).Exec("SELECT 1")
	assert.Len(t, dbSpans(rec, parent), 1)
}

func TestOpen_WithTracingFalse(t *testing.T) {
	rec := recordSpans(t)
	gdb, err := open(tests.DummyDialector{}, time.Second, WithGormConfig(&gorm.Config{DryRun: true, DisableAutomaticPing: true}), WithLogger(zap.NewNop()), WithTracing(false))
	require.NoError(t, err)
	ctx, parent := requestContext(t)
	gdb.WithContext(ctx).Exec("SELECT 1")
	assert.Empty(t, dbSpans(rec, parent))
}
