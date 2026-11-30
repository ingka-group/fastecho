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

package fastecho

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testDBConfig(queryExecMode string) *dbConfig {
	return &dbConfig{
		Hostname:      "localhost",
		Port:          5432,
		Name:          "orders",
		Username:      "orders_rw",
		Password:      "s3cret",
		SSLMode:       "disable",
		TimeZone:      time.UTC,
		QueryExecMode: queryExecMode,
	}
}

// gorm's postgres driver hands the DSN to pgx.ParseConfig, so parsing it here shows the mode the pool will use.
func TestBuildDSN_QueryExecMode(t *testing.T) {
	tests := []struct {
		name          string
		queryExecMode string
		want          pgx.QueryExecMode
	}{
		{name: "unset keeps the pgx default", queryExecMode: "", want: pgx.QueryExecModeCacheStatement},
		{name: "cache_describe", queryExecMode: "cache_describe", want: pgx.QueryExecModeCacheDescribe},
		{name: "describe_exec", queryExecMode: "describe_exec", want: pgx.QueryExecModeDescribeExec},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dsn, err := testDBConfig(tt.queryExecMode).buildDSN()
			require.NoError(t, err)

			config, err := pgx.ParseConfig(dsn)
			require.NoError(t, err)
			assert.Equal(t, tt.want, config.DefaultQueryExecMode)
		})
	}
}

func TestBuildDSN_UnsetQueryExecModeIsNotInDSN(t *testing.T) {
	dsn, err := testDBConfig("").buildDSN()
	require.NoError(t, err)
	assert.NotContains(t, dsn, "default_query_exec_mode")
}

func TestBuildDSN_InvalidQueryExecModeFailsWithoutLeakingPassword(t *testing.T) {
	dsn, err := testDBConfig("cache-describe").buildDSN()
	require.NoError(t, err)

	_, err = pgx.ParseConfig(dsn)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid default_query_exec_mode")
	assert.NotContains(t, err.Error(), "s3cret")
}
