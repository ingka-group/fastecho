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

// Package bigquery opens a gorm database on Google BigQuery.
package bigquery

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/driver/bigquery"
	"gorm.io/gorm"

	"github.com/ingka-group/fastecho/db"
	"github.com/ingka-group/fastecho/internal/banner"
)

// DefaultSlowThreshold is the slow-query threshold when no db.WithSlowThreshold is given.
const DefaultSlowThreshold = 2 * time.Second

// New opens a gorm database on BigQuery project projectID. dataset may be
// empty; queries then name tables as dataset.table.
func New(projectID, dataset string, cfg *gorm.Config, opts ...db.Option) (*gorm.DB, error) {
	d, err := dsn(projectID, dataset)
	if err != nil {
		return nil, err
	}

	// gorm.io/driver/bigquery's Ping calls Dataset(dataset).Metadata, which
	// fails when dataset is empty.
	if dataset == "" {
		c := gorm.Config{}
		if cfg != nil {
			c = *cfg
		}
		c.DisableAutomaticPing = true
		cfg = &c
	}

	gdb, err := db.Open(bigquery.Open(d), cfg, DefaultSlowThreshold, opts...)
	if err != nil {
		return nil, err
	}

	slow := "custom logger"
	if t, ok := db.SlowThreshold(gdb); ok {
		slow = t.String()
	}
	banner.Section("BigQuery configuration",
		"project", projectID,
		"dataset", dataset,
		"slow threshold", slow,
	)

	return gdb, nil
}

func dsn(projectID, dataset string) (string, error) {
	if projectID == "" {
		return "", errors.New("bigquery: project id is empty")
	}
	return fmt.Sprintf("bigquery://%s/%s", projectID, dataset), nil
}
