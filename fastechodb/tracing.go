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
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/ingka-group/fastecho/fctx"
)

const (
	instrumentationName = "github.com/ingka-group/fastecho/fastechodb"
	spanKey             = "fastecho:span"
	parentKey           = "fastecho:parent"
)

type register interface {
	Register(name string, fn func(*gorm.DB)) error
}

// registerTracing adds an OpenTelemetry span per query, with the SQL and its
// values, to gdb. A query only gets a span when its context already holds
// one: a DB span outside a trace becomes its own root trace per query and
// floods trace search.
//
// The callbacks are written here instead of using gorm.io/plugin/opentelemetry:
//
//   - The plugin binds one tracer at init time, so it cannot resolve the
//     per-request/worker tracer from fctx, and it creates root spans outside
//     a trace.
//   - The plugin restores the parent context with a direct type assertion on
//     its wrapper. The BigQuery driver wraps Statement.Context during a query,
//     so the assertion fails and later queries on the same statement get the
//     wrong parent. The parent is kept in the statement instead.
//   - As of v0.1.16, the plugin also pulls in the MySQL and ClickHouse drivers
//     (which resolves goose's clickhouse-go dependency) and does not handle
//     BigQuery's db.system.name or Explain placeholders.
func registerTracing(gdb *gorm.DB) error {
	cb := gdb.Callback()
	hooks := []struct {
		name          string
		before, after register
	}{
		{"create", cb.Create().Before("gorm:create"), cb.Create().After("gorm:create")},
		{"query", cb.Query().Before("gorm:query"), cb.Query().After("gorm:query")},
		{"update", cb.Update().Before("gorm:update"), cb.Update().After("gorm:update")},
		{"delete", cb.Delete().Before("gorm:delete"), cb.Delete().After("gorm:delete")},
		{"row", cb.Row().Before("gorm:row"), cb.Row().After("gorm:row")},
		{"raw", cb.Raw().Before("gorm:raw"), cb.Raw().After("gorm:raw")},
	}
	for _, h := range hooks {
		if err := h.before.Register("fastecho:trace_before_"+h.name, startSpan(h.name)); err != nil {
			return err
		}
		if err := h.after.Register("fastecho:trace_after_"+h.name, endSpan); err != nil {
			return err
		}
	}

	return nil
}

func tracerFor(ctx context.Context) trace.Tracer {
	if t, ok := fctx.TracerFrom(ctx); ok {
		return t
	}

	return otel.Tracer(instrumentationName)
}

func startSpan(operation string) func(*gorm.DB) {
	return func(tx *gorm.DB) {
		parent := tx.Statement.Context
		if !trace.SpanContextFromContext(parent).IsValid() {
			return
		}
		ctx, span := tracerFor(parent).Start(parent, "gorm."+operation, trace.WithSpanKind(trace.SpanKindClient))
		tx.Statement.Context = ctx
		tx.InstanceSet(spanKey, span)
		tx.InstanceSet(parentKey, parent)
	}
}

func endSpan(tx *gorm.DB) {
	spanValue, _ := tx.InstanceGet(spanKey)
	span, ok := spanValue.(trace.Span)
	if !ok {
		return
	}
	tx.InstanceSet(spanKey, nil)
	defer span.End()

	parentValue, _ := tx.InstanceGet(parentKey)
	tx.InstanceSet(parentKey, nil)
	if parent, ok := parentValue.(context.Context); ok {
		tx.Statement.Context = parent
	}
	if !span.IsRecording() {
		return
	}

	query := explain(tx)
	var operation string
	if fields := strings.Fields(query); len(fields) > 0 {
		operation = strings.ToLower(fields[0])
	}
	attrs := []attribute.KeyValue{
		attribute.String("db.query.text", query),
	}
	if operation != "" {
		attrs = append(attrs, attribute.String("db.operation.name", operation))
	}
	switch tx.Dialector.Name() {
	case "postgres":
		attrs = append(attrs, attribute.String("db.system.name", "postgresql"))
	case "bigquery":
		attrs = append(attrs, attribute.String("db.system.name", "bigquery"))
	}
	if table := tx.Statement.Table; table != "" {
		attrs = append(attrs, attribute.String("db.collection.name", table))
		if operation != "" {
			span.SetName(operation + " " + table)
		}
	}
	if tx.Statement.RowsAffected >= 0 {
		attrs = append(attrs, attribute.Int64("db.rows_affected", tx.Statement.RowsAffected))
	}
	span.SetAttributes(attrs...)

	if err := tx.Error; err != nil && !isExpected(err) {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
}

func isExpected(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound) ||
		errors.Is(err, sql.ErrNoRows) ||
		errors.Is(err, driver.ErrSkip) ||
		errors.Is(err, io.EOF)
}

// explain cuts the SQL template to maxQueryBytes before inlining so batch
// inserts do not format thousands of discarded values.
func explain(tx *gorm.DB) string {
	prefix := truncateSQL(tx.Statement.SQL.String())
	vars := tx.Statement.Vars
	if n := strings.Count(prefix, "?") + strings.Count(prefix, "$"); n < len(vars) {
		vars = vars[:n]
	}

	// The BigQuery dialector writes `?` placeholders, but its own Explain only
	// replaces `$n`, so it would keep the `?`.
	explainSQL := tx.Dialector.Explain
	if tx.Dialector.Name() == "bigquery" {
		explainSQL = func(query string, vars ...any) string { return logger.ExplainSQL(query, nil, `'`, vars...) }
	}

	return truncateSQL(explainSQL(prefix, vars...))
}
