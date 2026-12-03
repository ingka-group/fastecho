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
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/ingka-group/fastecho/echozap"
)

type options struct {
	slowQueryThreshold time.Duration
	maxLoggedSQLBytes  int
	logger             *zap.Logger
	gormConfig         *gorm.Config
}

// Option changes how Open sets up the database.
type Option func(*options)

// WithSlowQueryThreshold logs queries slower than d as warnings. 0 disables slow-query logging.
func WithSlowQueryThreshold(d time.Duration) Option {
	return func(o *options) { o.slowQueryThreshold = d }
}

// WithMaxLoggedSQLBytes limits recorded SQL (in logs and spans) to n bytes
// (UTF-8 safe). Values <= 0 disable truncation. Defaults to
// DefaultMaxLoggedSQLBytes (2048), matching Tempo's 2048-byte per-attribute
// limit.
func WithMaxLoggedSQLBytes(n int) Option {
	return func(o *options) { o.maxLoggedSQLBytes = n }
}

// WithLogger writes the gorm logs through z instead of a new echozap logger.
func WithLogger(z *zap.Logger) Option {
	return func(o *options) { o.logger = z }
}

// WithGormConfig passes a custom gorm.Config to gorm.Open. The caller's config
// is not mutated; when cfg.Logger is nil, fastecho sets its JSON zap logger.
func WithGormConfig(cfg *gorm.Config) Option {
	return func(o *options) { o.gormConfig = cfg }
}

// Open opens a gorm database. When no custom gorm logger is provided via
// WithGormConfig, it sets a JSON logger on zap with defaultSlowQueryThreshold,
// unless WithSlowQueryThreshold overrides it.
// Driver packages such as db/postgres and db/bigquery call Open.
func Open(dialector gorm.Dialector, defaultSlowQueryThreshold time.Duration, opts ...Option) (*gorm.DB, error) {
	o := options{
		slowQueryThreshold: defaultSlowQueryThreshold,
		maxLoggedSQLBytes:  DefaultMaxLoggedSQLBytes,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}

	c := gorm.Config{}
	if o.gormConfig != nil {
		c = *o.gormConfig
	}

	if c.Logger == nil {
		z := o.logger
		if z == nil {
			var err error
			if z, err = echozap.New(); err != nil {
				return nil, err
			}
		}
		c.Logger = newLogger(z, o.slowQueryThreshold, o.maxLoggedSQLBytes)
	}

	return gorm.Open(dialector, &c)
}

// SlowQueryThreshold returns the slow-query threshold of gdb's logger, and
// false when gdb does not use the logger from NewLogger.
func SlowQueryThreshold(gdb *gorm.DB) (time.Duration, bool) {
	if gdb == nil || gdb.Config == nil {
		return 0, false
	}
	l, ok := gdb.Config.Logger.(*gormLogger)
	if !ok {
		return 0, false
	}
	return l.slowQueryThreshold, true
}
