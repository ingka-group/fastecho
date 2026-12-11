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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestBigQueryDSN(t *testing.T) {
	got, err := bigQueryDSN("my-project", "my_dataset")
	require.NoError(t, err)
	assert.Equal(t, "bigquery://my-project/my_dataset", got)

	_, err = bigQueryDSN("my-project", "")
	assert.Error(t, err)

	_, err = bigQueryDSN("", "my_dataset")
	assert.Error(t, err)
}

func TestNewBigQuery_RejectsEmptyDataset(t *testing.T) {
	_, err := NewBigQuery("my-project", "", WithLogger(zap.NewNop()))
	assert.Error(t, err)
}

func TestOpenBigQuery_CustomDSN(t *testing.T) {
	gdb, err := OpenBigQuery(
		"bigquery://my-project/EU/my_dataset?endpoint=http://localhost:9050&disable_auth=true",
		WithGormConfig(&gorm.Config{DisableAutomaticPing: true}),
		WithLogger(zap.NewNop()),
	)
	require.NoError(t, err)
	assert.Equal(t, "bigquery", gdb.Dialector.Name())
}

func TestOpenBigQuery_RejectsInvalidDSN(t *testing.T) {
	for _, raw := range []string{
		"",
		"postgres://my-project/my_dataset",
		"bigquery:///my_dataset",
		"bigquery://my-project",
		"bigquery://my-project/",
		"bigquery://my-project/EU/",
		"bigquery://my-project/a/b/c",
	} {
		_, err := OpenBigQuery(raw, WithLogger(zap.NewNop()))
		assert.Error(t, err, "expected error for dsn %q", raw)
	}
}
