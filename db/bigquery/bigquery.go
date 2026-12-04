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
	"net/url"
	"strings"
	"time"

	"go.uber.org/zap"
	"gorm.io/driver/bigquery"
	"gorm.io/gorm"

	"github.com/ingka-group/fastecho/db"
	"github.com/ingka-group/fastecho/internal/startuplog"
)

// DefaultSlowQueryThreshold is the slow-query threshold when no db.WithLogSlowQueries is given.
const DefaultSlowQueryThreshold = 2 * time.Second

// New opens a gorm database on BigQuery project projectID and dataset.
func New(projectID, dataset string, opts ...db.Option) (*gorm.DB, error) {
	d, err := dsn(projectID, dataset)
	if err != nil {
		return nil, err
	}

	return Open(d, opts...)
}

// Open opens a gorm database on BigQuery using a full DSN (for example, to set
// a location or emulator endpoint).
func Open(rawDSN string, opts ...db.Option) (*gorm.DB, error) {
	projectID, dataset, err := parseDSN(rawDSN)
	if err != nil {
		return nil, err
	}

	gdb, err := db.Open(bigquery.Open(rawDSN), DefaultSlowQueryThreshold, opts...)
	if err != nil {
		return nil, err
	}

	fields := []zap.Field{
		zap.String("project", projectID),
		zap.String("dataset", dataset),
	}
	if t, ok := db.SlowQueryThreshold(gdb); ok {
		fields = append(fields, zap.String("slow_query_threshold", t.String()))
	} else {
		fields = append(fields, zap.String("gorm_logger", "custom"))
	}
	startuplog.Section("BigQuery configuration", fields...)

	return gdb, nil
}

func dsn(projectID, dataset string) (string, error) {
	if projectID == "" {
		return "", errors.New("bigquery: project id is empty")
	}
	if dataset == "" {
		return "", errors.New("bigquery: dataset is empty")
	}
	return fmt.Sprintf("bigquery://%s/%s", projectID, dataset), nil
}

func parseDSN(raw string) (projectID, dataset string, err error) {
	if raw == "" {
		return "", "", errors.New("bigquery: dsn is empty")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("bigquery: invalid dsn: %w", err)
	}
	if u.Scheme != "bigquery" {
		return "", "", fmt.Errorf("bigquery: invalid dsn scheme %q, expected \"bigquery\"", u.Scheme)
	}
	if u.Hostname() == "" {
		return "", "", errors.New("bigquery: project id is empty")
	}
	if u.Path == "" {
		return "", "", errors.New("bigquery: dsn path is empty")
	}
	fields := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(fields) > 2 {
		return "", "", errors.New("bigquery: invalid dsn path")
	}
	dataset = fields[len(fields)-1]
	if dataset == "" {
		return "", "", errors.New("bigquery: dataset is empty")
	}
	return u.Hostname(), dataset, nil
}
