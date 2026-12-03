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

// Package postgres opens a gorm database on Postgres, configured through the
// DB_* environment variables.
package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/pressly/goose/v3"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/ingka-group/fastecho/db"
	"github.com/ingka-group/fastecho/env"
	"github.com/ingka-group/fastecho/internal/startuplog"
)

// DefaultSlowQueryThreshold is the slow-query threshold when no db.WithSlowQueryThreshold is given.
const DefaultSlowQueryThreshold = 200 * time.Millisecond

const (
	dbName            = "DB_NAME"
	dbHostname        = "DB_HOST"
	dbPort            = "DB_PORT"
	dbSSLMode         = "DB_SSL_MODE"
	dbUsername        = "DB_READ_WRITE_USER"
	dbPassword        = "DB_READ_WRITE_PASSWORD"
	dbMaxOpenConn     = "DB_MAX_OPEN_CONNECTIONS"
	dbMaxIdleConn     = "DB_MAX_IDLE_CONNECTIONS"
	dbMaxConnLifeTime = "DB_CONNECTION_MAX_LIFETIME"
)

var (
	dbEnvs = env.Map{
		dbHostname: {
			DefaultValue: "localhost",
		},
		dbPort: {
			DefaultValue: "5432",
			IsInteger:    true,
		},
		dbName:     {},
		dbUsername: {},
		dbPassword: {},
		dbSSLMode: {
			DefaultValue: "disable",
			OneOf:        []string{"enable", "disable"},
		},
		dbMaxOpenConn: {
			DefaultValue: "10",
			IsInteger:    true,
		},
		dbMaxIdleConn: {
			DefaultValue: "10",
			IsInteger:    true,
		},
		dbMaxConnLifeTime: {
			DefaultValue: "1h",
		},
		env.LogLevel: env.NewLogLevelVar(),
	}
)

// DSN builds the Postgres DSN from the DB_* environment variables and appends
// any non-empty extra libpq/pgx parameters (for example
// "default_query_exec_mode=cache_describe"). Pass the result to Open.
func DSN(extra ...string) (string, error) {
	dbConf, err := loadConfig()
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, 1+len(extra))
	parts = append(parts, dbConf.buildDSN())
	for _, arg := range extra {
		if s := strings.TrimSpace(arg); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " "), nil
}

// Open opens a gorm database on Postgres using dsn, with fastecho's JSON
// logger and default slow-query threshold. It does not read DB_* env vars or
// run migrations.
func Open(dsn string, opts ...db.Option) (*gorm.DB, error) {
	if dsn == "" {
		return nil, errors.New("postgres: dsn is empty")
	}
	return db.Open(postgres.Open(dsn), DefaultSlowQueryThreshold, opts...)
}

// New opens a gorm database on Postgres, configured through the DB_*
// environment variables. It also runs any goose migrations found under
// db/migrations before returning.
func New(opts ...db.Option) (*gorm.DB, error) {
	dbConf, err := loadConfig()
	if err != nil {
		return nil, err
	}

	gdb, err := dbConf.setup(opts...)
	if err != nil {
		return nil, err
	}

	slow := "custom logger"
	if t, ok := db.SlowQueryThreshold(gdb); ok {
		slow = t.String()
	}

	startupLogger, _ := startuplog.New()
	if startupLogger != nil {
		defer func() { _ = startupLogger.Sync() }()
		startupLogger.Info("startup",
			zap.String("section", "Database configuration"),
			zap.String("log_level_env", env.GetLogLevel()),
			zap.String("slow_query_threshold", slow),
		)
	}

	sqlDb, err := gdb.DB()
	if err != nil {
		return nil, err
	}

	err = migrateDB(sqlDb, startupLogger)
	if err != nil {
		return nil, err
	}

	return gdb, nil
}

func loadConfig() (*dbConfig, error) {
	if err := dbEnvs.SetEnv(); err != nil {
		return nil, err
	}

	lifetime, err := time.ParseDuration(dbEnvs[dbMaxConnLifeTime].Value)
	if err != nil {
		lifetime = time.Hour
	}

	return &dbConfig{
		Hostname:        dbEnvs[dbHostname].Value,
		Port:            dbEnvs[dbPort].IntValue,
		Name:            dbEnvs[dbName].Value,
		Username:        dbEnvs[dbUsername].Value,
		Password:        dbEnvs[dbPassword].Value,
		SSLMode:         dbEnvs[dbSSLMode].Value,
		TimeZone:        time.UTC,
		MaxIdleConn:     dbEnvs[dbMaxIdleConn].IntValue,
		MaxOpenedConn:   dbEnvs[dbMaxOpenConn].IntValue,
		ConnMaxLifetime: lifetime,
	}, nil
}

// dbConfig contains the database configuration.
type dbConfig struct {
	Hostname        string
	Port            int
	Name            string
	Username        string
	Password        string
	SSLMode         string
	TimeZone        *time.Location
	MaxIdleConn     int
	MaxOpenedConn   int
	ConnMaxLifetime time.Duration
}

// setup creates a new database based on the configuration given.
func (c *dbConfig) setup(opts ...db.Option) (*gorm.DB, error) {
	gdb, err := Open(c.buildDSN(), opts...)
	if err != nil {
		return nil, err
	}

	sqlDb, err := gdb.DB()
	if err != nil {
		return nil, err
	}

	sqlDb.SetMaxIdleConns(c.MaxIdleConn)
	sqlDb.SetMaxOpenConns(c.MaxOpenedConn)
	sqlDb.SetConnMaxLifetime(c.ConnMaxLifetime)

	return gdb, nil
}

// buildDSN builds the Data Source Name (DSN) which represents the database connection string.
func (c *dbConfig) buildDSN() string {
	return fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%d sslmode=%v TimeZone=%s",
		c.Hostname,
		c.Username,
		c.Password,
		c.Name,
		c.Port,
		c.SSLMode,
		c.TimeZone)
}

// migrateDB migrates the database to the latest version using goose.
func migrateDB(sqlDB *sql.DB, startupLogger *zap.Logger) error {
	provider, err := goose.NewProvider(
		goose.DialectPostgres,
		sqlDB,
		os.DirFS("db/migrations"),
	)

	if err != nil {
		if errors.Is(err, goose.ErrNoMigrations) {
			return nil
		}
		return err
	}

	results, err := provider.Up(context.Background())
	if err != nil {
		return err
	}

	for i := range results {
		if results[i].Error != nil {
			return results[i].Error
		}

		if startupLogger != nil {
			startupLogger.Info("migration applied", zap.String("path", results[i].Source.Path))
		}
	}

	return nil
}
