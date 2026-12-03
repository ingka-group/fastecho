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
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/pressly/goose/v3"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/ingka-group/fastecho/env"
	"github.com/ingka-group/fastecho/internal/banner"
)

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
	dbQueryExecMode   = "DB_QUERY_EXEC_MODE"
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
		// Validated by pgx when the connection string is parsed. Empty keeps the pgx default.
		dbQueryExecMode: {
			Optional: true,
		},
		env.LogLevel: env.NewLogLevelVar(),
	}
)

// NewDB creates a new *gorm.DB configured through the DB_* environment
// variables. It also runs any goose migrations found under db/migrations
// before returning.
func NewDB(cfg *gorm.Config) (*gorm.DB, error) {
	var db *gorm.DB

	fmt.Println("\n⚡ fastecho: initializing database")

	err := dbEnvs.SetEnv()
	if err != nil {
		return nil, err
	}

	lifetime, err := time.ParseDuration(dbEnvs[dbMaxConnLifeTime].Value)
	if err != nil {
		lifetime = time.Hour
	}

	// Normalized read: an unknown LOG_LEVEL warns and falls back to info instead
	// of failing NewDB.
	logLevel := env.GetLogLevel()

	dbConf := &dbConfig{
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
		QueryExecMode:   dbEnvs[dbQueryExecMode].Value,
	}

	db, err = dbConf.setup(cfg, logLevel)
	if err != nil {
		return nil, err
	}

	queryExecMode := dbConf.QueryExecMode
	if queryExecMode == "" {
		queryExecMode = "pgx default"
	}

	_, gormLevelStr := gormLogLevel(logLevel)
	banner.Section("Database configuration",
		"LOG_LEVEL (env)", logLevel,
		"GORM level", gormLevelStr,
		"DB_QUERY_EXEC_MODE (env)", queryExecMode,
	)

	sqlDb, err := db.DB()
	if err != nil {
		return nil, err
	}

	err = migrateDB(sqlDb)
	if err != nil {
		return nil, err
	}

	return db, nil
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
	QueryExecMode   string
}

// gormLogLevel maps LOG_LEVEL to gorm's level. gorm's levels say which SQL it
// logs: Info logs every query, Warn slow queries and warnings, Error only
// failed queries. The string is the gorm level name for the startup banner.
func gormLogLevel(level string) (logger.LogLevel, string) {
	switch level {
	case env.DebugLogLevel:
		return logger.Info, "info"
	case env.InfoLogLevel, env.WarnLogLevel:
		return logger.Warn, "warn"
	default:
		return logger.Error, "error"
	}
}

// setup creates a new database based on the configuration given.
func (c *dbConfig) setup(cfg *gorm.Config, logLevel string) (*gorm.DB, error) {
	dsn, err := c.buildDSN()
	if err != nil {
		return nil, err
	}

	if cfg == nil {
		gormLevel, _ := gormLogLevel(logLevel)
		cfg = &gorm.Config{
			Logger: logger.Default.LogMode(gormLevel),
		}
	}

	db, err := gorm.Open(
		postgres.Open(dsn),
		cfg,
	)
	if err != nil {
		return nil, err
	}

	sqlDb, err := db.DB()
	if err != nil {
		return nil, err
	}

	sqlDb.SetMaxIdleConns(c.MaxIdleConn)
	sqlDb.SetMaxOpenConns(c.MaxOpenedConn)
	sqlDb.SetConnMaxLifetime(c.ConnMaxLifetime)

	return db, nil
}

// buildDSN builds the Data Source Name (DSN) which represents the database connection string.
func (c *dbConfig) buildDSN() (string, error) {
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%d sslmode=%v TimeZone=%s",
		c.Hostname,
		c.Username,
		c.Password,
		c.Name,
		c.Port,
		c.SSLMode,
		c.TimeZone)

	if c.QueryExecMode != "" {
		dsn += " default_query_exec_mode=" + c.QueryExecMode
	}

	return dsn, nil
}

// migrateDB migrates the database to the latest version using goose.
func migrateDB(db *sql.DB) error {
	provider, err := goose.NewProvider(
		goose.DialectPostgres,
		db,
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

		fmt.Printf("  [%d] Migration applied: %s\n", i+1, results[i].Source.Path)
	}

	return nil
}
