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

package postgres

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/ingka-group/fastecho/db"
)

func TestBuildDSN(t *testing.T) {
	c := &dbConfig{Hostname: "h", Username: "u", Password: "p", Name: "n", Port: 5432, SSLMode: "disable", TimeZone: time.UTC}
	got := c.buildDSN()
	assert.Equal(t, "host=h user=u password=p dbname=n port=5432 sslmode=disable TimeZone=UTC", got)
	c.QueryExecMode = "cache_describe"
	got = c.buildDSN()
	assert.True(t, strings.HasSuffix(got, " default_query_exec_mode=cache_describe"))
}

func TestOpen_EmptyDSNReturnsError(t *testing.T) {
	_, err := Open("", db.WithLogger(zap.NewNop()))
	assert.Error(t, err)
}

func TestDefaultDSN(t *testing.T) {
	t.Setenv(dbHostname, "db.internal")
	t.Setenv(dbPort, "5433")
	t.Setenv(dbName, "orders")
	t.Setenv(dbUsername, "svc")
	t.Setenv(dbPassword, "secret")
	t.Setenv(dbSSLMode, "disable")
	t.Setenv(dbQueryExecMode, "cache_describe")

	got, err := DefaultDSN()
	require.NoError(t, err)
	assert.Equal(t, "host=db.internal user=svc password=secret dbname=orders port=5433 sslmode=disable TimeZone=UTC default_query_exec_mode=cache_describe", got)
}

func TestOpen_DoesNotRequireDBEnvVars(t *testing.T) {
	gdb, err := Open(
		"host=localhost user=u password=p dbname=n port=5432 sslmode=disable",
		db.WithGormConfig(&gorm.Config{DisableAutomaticPing: true}),
		db.WithLogger(zap.NewNop()),
		db.WithSlowThreshold(time.Second),
	)
	require.NoError(t, err)
	got, ok := db.SlowThreshold(gdb)
	assert.True(t, ok)
	assert.Equal(t, time.Second, got)
}
