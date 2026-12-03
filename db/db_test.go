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

package db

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
	"gorm.io/gorm/logger"
	"gorm.io/gorm/utils/tests"
)

func TestOpen_UsesFastechoLoggerByDefault(t *testing.T) {
	gdb, err := Open(tests.DummyDialector{}, time.Second, WithLogger(zap.NewNop()))
	require.NoError(t, err)
	assert.IsType(t, &gormLogger{}, gdb.Config.Logger)
}

func TestOpen_KeepsCallerLogger(t *testing.T) {
	own := logger.Discard
	gdb, err := Open(tests.DummyDialector{}, time.Second, WithGormConfig(&gorm.Config{Logger: own, DisableAutomaticPing: true}))
	require.NoError(t, err)
	assert.Equal(t, own, gdb.Config.Logger)
}

func TestOpen_DoesNotMutateCallerConfig(t *testing.T) {
	cfg := &gorm.Config{DisableAutomaticPing: true}
	_, err := Open(tests.DummyDialector{}, time.Second, WithGormConfig(cfg), WithLogger(zap.NewNop()))
	require.NoError(t, err)
	assert.Nil(t, cfg.Logger)
}

func TestOpen_WithNilGormConfigIsNoOp(t *testing.T) {
	gdb, err := Open(tests.DummyDialector{}, time.Second, WithGormConfig(nil), WithLogger(zap.NewNop()))
	require.NoError(t, err)
	assert.IsType(t, &gormLogger{}, gdb.Config.Logger)
}

func TestOpen_SlowQueryThresholdOption(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	gdb, err := Open(tests.DummyDialector{}, time.Hour, WithLogger(zap.New(core)), WithSlowQueryThreshold(time.Nanosecond))
	require.NoError(t, err)
	gdb.Config.Logger.Trace(context.Background(), time.Now().Add(-time.Millisecond), func() (string, int64) { return "SELECT 1", 0 }, nil)
	assert.Equal(t, 1, logs.FilterMessage("slow query").Len())

	got, ok := SlowQueryThreshold(gdb)
	assert.True(t, ok)
	assert.Equal(t, time.Nanosecond, got)
}

func TestSlowQueryThreshold_CallerLogger(t *testing.T) {
	gdb, err := Open(tests.DummyDialector{}, time.Second, WithGormConfig(&gorm.Config{Logger: logger.Discard, DisableAutomaticPing: true}))
	require.NoError(t, err)
	_, ok := SlowQueryThreshold(gdb)
	assert.False(t, ok)
}

func TestOpen_IgnoresNilOption(t *testing.T) {
	_, err := Open(tests.DummyDialector{}, time.Second, nil, WithLogger(zap.NewNop()))
	require.NoError(t, err)
}

func TestSlowQueryThreshold_NilDB(t *testing.T) {
	d, ok := SlowQueryThreshold(nil)
	assert.False(t, ok)
	assert.Zero(t, d)
}

func TestOpen_MaxLoggedSQLBytesOption(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	gdb, err := Open(tests.DummyDialector{}, time.Second, WithLogger(zap.New(core)), WithMaxLoggedSQLBytes(16))
	require.NoError(t, err)
	gdb.Config.Logger.Trace(context.Background(), time.Now(), func() (string, int64) { return "UPDATE orders SET status = 'shipped' WHERE id = 1", 1 }, nil)
	require.Equal(t, 1, logs.Len())
	got, _ := logs.All()[0].ContextMap()["sql"].(string)
	assert.Equal(t, "UPDATE orders SE", got)
}

func TestOpen_MaxLoggedSQLBytesZeroDisablesTruncation(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	gdb, err := Open(tests.DummyDialector{}, time.Second, WithLogger(zap.New(core)), WithMaxLoggedSQLBytes(0))
	require.NoError(t, err)
	long := "UPDATE orders SET note = '" + string(make([]byte, 3000)) + "'"
	gdb.Config.Logger.Trace(context.Background(), time.Now(), func() (string, int64) { return long, 1 }, nil)
	require.Equal(t, 1, logs.Len())
	got, _ := logs.All()[0].ContextMap()["sql"].(string)
	assert.Equal(t, len(long), len(got))
}
