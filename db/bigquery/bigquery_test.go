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

package bigquery

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/ingka-group/fastecho/db"
)

func TestDSN(t *testing.T) {
	got, err := dsn("my-project", "my_dataset")
	require.NoError(t, err)
	assert.Equal(t, "bigquery://my-project/my_dataset", got)

	got, err = dsn("my-project", "")
	require.NoError(t, err)
	assert.Equal(t, "bigquery://my-project/", got)

	_, err = dsn("", "my_dataset")
	assert.Error(t, err)
}

func TestNew_EmptyDatasetDisablesAutomaticPing(t *testing.T) {
	cfg := &gorm.Config{}
	gdb, err := New("my-project", "", cfg, db.WithLogger(zap.NewNop()))
	require.NoError(t, err)
	assert.True(t, gdb.Config.DisableAutomaticPing)
	assert.False(t, cfg.DisableAutomaticPing)
}
