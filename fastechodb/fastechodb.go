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

// Package fastechodb opens gorm databases that log JSON through zap and trace
// queries with OpenTelemetry.
package fastechodb

import (
	"maps"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/ingka-group/fastecho/echozap"
)

type options struct {
	slowQueryThreshold time.Duration
	logger             *zap.Logger
	gormConfig         *gorm.Config
	tracing            bool
}

// Option changes how database constructors set up the database.
type Option func(*options)

// WithLogSlowQueries logs queries slower than threshold as warnings. 0 disables slow-query logging.
func WithLogSlowQueries(threshold time.Duration) Option {
	return func(o *options) { o.slowQueryThreshold = threshold }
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

// WithTracing turns the OpenTelemetry span per query on or off. It is on by default.
func WithTracing(enabled bool) Option {
	return func(o *options) { o.tracing = enabled }
}

// open opens a gorm database. When no custom gorm logger is provided via
// WithGormConfig, it sets a JSON logger on zap with defaultSlowQueryThreshold,
// unless WithLogSlowQueries overrides it.
// Each query whose context holds a span gets a child span, unless
// WithTracing(false) is given.
func open(dialector gorm.Dialector, defaultSlowQueryThreshold time.Duration, opts ...Option) (*gorm.DB, error) {
	o := options{slowQueryThreshold: defaultSlowQueryThreshold, tracing: true}
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}

	c := gorm.Config{}
	if o.gormConfig != nil {
		c = *o.gormConfig
		c.ClauseBuilders = maps.Clone(c.ClauseBuilders)
		c.Plugins = maps.Clone(c.Plugins)
	}

	if c.Logger == nil {
		z := o.logger
		if z == nil {
			var err error
			if z, err = echozap.New(); err != nil {
				return nil, err
			}
		}
		c.Logger = newLogger(z, o.slowQueryThreshold)
	}

	gdb, err := gorm.Open(dialector, &c)
	if err != nil {
		return nil, err
	}

	if o.tracing {
		if err := registerTracing(gdb); err != nil {
			return nil, err
		}
	}

	return gdb, nil
}

// slowQueryThreshold returns the slow-query threshold of gdb's logger, and
// false when gdb does not use fastecho's gorm logger.
func slowQueryThreshold(gdb *gorm.DB) (time.Duration, bool) {
	if gdb == nil || gdb.Config == nil {
		return 0, false
	}
	l, ok := gdb.Config.Logger.(*gormLogger)
	if !ok {
		return 0, false
	}
	return l.slowQueryThreshold, true
}
