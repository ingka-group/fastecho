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
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"go.uber.org/zap"
	"gorm.io/driver/bigquery"
	"gorm.io/gorm"

	"github.com/ingka-group/fastecho/internal/startuplog"
)

// DefaultBigQuerySlowQueryThreshold is the slow-query threshold for BigQuery when no WithLogSlowQueries is given.
const DefaultBigQuerySlowQueryThreshold = 2 * time.Second

// NewBigQuery opens a gorm database on BigQuery project projectID and dataset.
func NewBigQuery(projectID, dataset string, opts ...Option) (*gorm.DB, error) {
	d, err := bigQueryDSN(projectID, dataset)
	if err != nil {
		return nil, err
	}

	return OpenBigQuery(d, opts...)
}

// OpenBigQuery opens a gorm database on BigQuery using a full DSN (for example,
// to set a location or emulator endpoint).
func OpenBigQuery(rawDSN string, opts ...Option) (*gorm.DB, error) {
	projectID, dataset, err := parseBigQueryDSN(rawDSN)
	if err != nil {
		return nil, err
	}

	gdb, err := open(bigquery.Open(rawDSN), DefaultBigQuerySlowQueryThreshold, opts...)
	if err != nil {
		return nil, err
	}

	fields := []zap.Field{
		zap.String("project", projectID),
		zap.String("dataset", dataset),
	}
	if t, ok := slowQueryThreshold(gdb); ok {
		fields = append(fields, zap.String("slow_query_threshold", t.String()))
	} else {
		fields = append(fields, zap.String("gorm_logger", "custom"))
	}
	startuplog.Section("BigQuery configuration", fields...)

	return gdb, nil
}

func bigQueryDSN(projectID, dataset string) (string, error) {
	if projectID == "" {
		return "", errors.New("fastechodb: bigquery project id is empty")
	}
	if dataset == "" {
		return "", errors.New("fastechodb: bigquery dataset is empty")
	}
	return fmt.Sprintf("bigquery://%s/%s", projectID, dataset), nil
}

func parseBigQueryDSN(raw string) (projectID, dataset string, err error) {
	if raw == "" {
		return "", "", errors.New("fastechodb: bigquery dsn is empty")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("fastechodb: invalid bigquery dsn: %w", err)
	}
	if u.Scheme != "bigquery" {
		return "", "", fmt.Errorf("fastechodb: invalid bigquery dsn scheme %q, expected \"bigquery\"", u.Scheme)
	}
	if u.Hostname() == "" {
		return "", "", errors.New("fastechodb: bigquery project id is empty")
	}
	if u.Path == "" {
		return "", "", errors.New("fastechodb: bigquery dsn path is empty")
	}
	fields := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(fields) > 2 {
		return "", "", errors.New("fastechodb: invalid bigquery dsn path")
	}
	dataset = fields[len(fields)-1]
	if dataset == "" {
		return "", "", errors.New("fastechodb: bigquery dataset is empty")
	}
	return u.Hostname(), dataset, nil
}
