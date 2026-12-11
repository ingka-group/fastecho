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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestPostgresBuildDSN(t *testing.T) {
	c := &dbConfig{Hostname: "h", Username: "u", Password: "p", Name: "n", Port: 5432, SSLMode: "disable", TimeZone: time.UTC}
	got := c.buildDSN()
	assert.Equal(t, "host=h user=u password=p dbname=n port=5432 sslmode=disable TimeZone=UTC", got)
}

func TestOpenPostgres_EmptyDSNReturnsError(t *testing.T) {
	_, err := OpenPostgres("", WithLogger(zap.NewNop()))
	assert.Error(t, err)
}

func TestPostgresDSN(t *testing.T) {
	t.Setenv(dbHostname, "db.internal")
	t.Setenv(dbPort, "5433")
	t.Setenv(dbName, "orders")
	t.Setenv(dbUsername, "svc")
	t.Setenv(dbPassword, "secret")
	t.Setenv(dbSSLMode, "disable")

	got, err := PostgresDSN()
	require.NoError(t, err)
	assert.Equal(t, "host=db.internal user=svc password=secret dbname=orders port=5433 sslmode=disable TimeZone=UTC", got)

	got, err = PostgresDSN("default_query_exec_mode=cache_describe", "", "  search_path=orders  ")
	require.NoError(t, err)
	assert.Equal(t, "host=db.internal user=svc password=secret dbname=orders port=5433 sslmode=disable TimeZone=UTC default_query_exec_mode=cache_describe search_path=orders", got)
}

func TestOpenPostgres_DoesNotRequireConnectionEnvVarsAndConfiguresPool(t *testing.T) {
	t.Setenv(dbMaxOpenConn, "25")
	t.Setenv(dbMaxIdleConn, "5")
	t.Setenv(dbMaxConnLifeTime, "30m")

	gdb, err := OpenPostgres(
		"host=localhost user=u password=p dbname=n port=5432 sslmode=disable",
		WithGormConfig(&gorm.Config{DisableAutomaticPing: true}),
		WithLogger(zap.NewNop()),
		WithLogSlowQueries(time.Second),
	)
	require.NoError(t, err)
	got, ok := slowQueryThreshold(gdb)
	assert.True(t, ok)
	assert.Equal(t, time.Second, got)

	sqlDB, err := gdb.DB()
	require.NoError(t, err)
	assert.Equal(t, 25, sqlDB.Stats().MaxOpenConnections)
}
