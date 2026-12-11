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
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/driver/bigquery"
	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"

	"github.com/ingka-group/fastecho/fctx"
)

// postgresLikeDialector writes `?` placeholders and inlines values in Explain, like a real dialector.
type postgresLikeDialector struct{}

func (postgresLikeDialector) Name() string                                   { return "test" }
func (postgresLikeDialector) Migrator(*gorm.DB) gorm.Migrator                { return nil }
func (postgresLikeDialector) DataTypeOf(*schema.Field) string                { return "" }
func (postgresLikeDialector) DefaultValueOf(*schema.Field) clause.Expression { return nil }
func (postgresLikeDialector) QuoteTo(w clause.Writer, s string)              { _, _ = w.WriteString(s) }

func (postgresLikeDialector) Initialize(db *gorm.DB) error {
	callbacks.RegisterDefaultCallbacks(db, &callbacks.Config{})
	db.ConnPool = txPool{}

	return nil
}

func (postgresLikeDialector) BindVarTo(w clause.Writer, _ *gorm.Statement, _ any) {
	_ = w.WriteByte('?')
}

func (postgresLikeDialector) Explain(query string, vars ...any) string {
	return logger.ExplainSQL(query, nil, `'`, vars...)
}

// explainSpy records how many values each Explain call gets.
type explainSpy struct {
	postgresLikeDialector
	varCounts *[]int
}

func (d explainSpy) Explain(query string, vars ...any) string {
	*d.varCounts = append(*d.varCounts, len(vars))

	return d.postgresLikeDialector.Explain(query, vars...)
}

var errNotExecuted = errors.New("dry run: queries are not executed")

// txPool lets dry-run tests begin and commit a transaction. Dry run never executes queries.
type txPool struct{}

func (txPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errNotExecuted
}

func (txPool) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errNotExecuted
}

func (txPool) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errNotExecuted
}

func (txPool) QueryRowContext(context.Context, string, ...any) *sql.Row       { return nil }
func (txPool) BeginTx(context.Context, *sql.TxOptions) (gorm.ConnPool, error) { return &tx{}, nil }

type tx struct{ txPool }

func (*tx) Commit() error   { return nil }
func (*tx) Rollback() error { return nil }

func recordSpans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	return rec
}

func tracedDB(t *testing.T, dialector gorm.Dialector) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(dialector, &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	require.NoError(t, err)
	require.NoError(t, registerTracing(db))

	return db
}

func requestContext(t *testing.T) (context.Context, trace.Span) {
	t.Helper()
	ctx, span := otel.Tracer("test").Start(context.Background(), "GET /orders")
	t.Cleanup(func() { span.End() })

	return ctx, span
}

func dbSpans(rec *tracetest.SpanRecorder, parent trace.Span) []sdktrace.ReadOnlySpan {
	var spans []sdktrace.ReadOnlySpan
	for _, s := range rec.Ended() {
		if s.SpanContext().SpanID() != parent.SpanContext().SpanID() {
			spans = append(spans, s)
		}
	}

	return spans
}

func queryText(t *testing.T, span sdktrace.ReadOnlySpan) string {
	t.Helper()
	for _, attr := range span.Attributes() {
		if attr.Key == "db.query.text" {
			return attr.Value.AsString()
		}
	}
	t.Fatalf("span %q has no db.query.text", span.Name())

	return ""
}

func TestTrace_SpanIsChildOfRequestSpan(t *testing.T) {
	rec := recordSpans(t)
	db := tracedDB(t, postgresLikeDialector{})
	ctx, parent := requestContext(t)

	var rows []map[string]any
	require.NoError(t, db.WithContext(ctx).Table("orders").Where("id = ?", 7).Find(&rows).Error)

	spans := dbSpans(rec, parent)
	require.Len(t, spans, 1)
	assert.Equal(t, parent.SpanContext().SpanID(), spans[0].Parent().SpanID())
	assert.Equal(t, "select orders", spans[0].Name())
	assert.Equal(t, "SELECT * FROM orders WHERE id = 7", queryText(t, spans[0]))
}

func TestTrace_QueryOutsideTraceCreatesNoSpan(t *testing.T) {
	rec := recordSpans(t)
	db := tracedDB(t, postgresLikeDialector{})

	var rows []map[string]any
	require.NoError(t, db.WithContext(context.Background()).Table("orders").Find(&rows).Error)
	require.NoError(t, db.Table("orders").Find(&rows).Error)

	assert.Empty(t, rec.Ended())
}

func TestTrace_TransactionKeepsParent(t *testing.T) {
	rec := recordSpans(t)
	db := tracedDB(t, postgresLikeDialector{})
	ctx, parent := requestContext(t)

	var rows []map[string]any
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Table("users").Where("id = ?", 1).Find(&rows).Error
	})
	require.NoError(t, err)

	spans := dbSpans(rec, parent)
	require.Len(t, spans, 1)
	assert.Equal(t, parent.SpanContext().SpanID(), spans[0].Parent().SpanID())
}

func TestTrace_ReusedStatementKeepsParent(t *testing.T) {
	rec := recordSpans(t)
	db := tracedDB(t, postgresLikeDialector{})
	ctx, parent := requestContext(t)

	var count int64
	var rows []map[string]any
	q := db.WithContext(ctx).Table("orders").Where("id = ?", 7)
	require.NoError(t, q.Count(&count).Error)
	require.NoError(t, q.Find(&rows).Error)

	spans := dbSpans(rec, parent)
	require.Len(t, spans, 2)
	for _, s := range spans {
		assert.Equal(t, parent.SpanContext().SpanID(), s.Parent().SpanID(), s.Name())
	}
}

func TestTrace_LargeInsertExplainsOnlyTheKeptPart(t *testing.T) {
	rec := recordSpans(t)
	var varCounts []int
	db := tracedDB(t, explainSpy{varCounts: &varCounts})
	ctx, parent := requestContext(t)

	rows := make([]map[string]any, 5000)
	for i := range rows {
		rows[i] = map[string]any{"created_at": "2026-01-01", "user_id": 42, "kind": "click", "value": 1.5}
	}
	require.NoError(t, db.WithContext(ctx).Table("events").Create(&rows).Error)

	spans := dbSpans(rec, parent)
	require.Len(t, spans, 1)
	query := queryText(t, spans[0])
	assert.True(t, strings.HasPrefix(query, "INSERT INTO events"), query)
	assert.LessOrEqual(t, len(query), 2048)
	require.Len(t, varCounts, 1)
	assert.Less(t, varCounts[0], 2048, "Explain formatted values that the cut throws away")
}

func TestTrace_BigQueryInlinesValues(t *testing.T) {
	rec := recordSpans(t)
	db := tracedDB(t, bigquery.Open("bigquery://project/dataset"))
	ctx, parent := requestContext(t)

	var rows []map[string]any
	require.NoError(t, db.WithContext(ctx).Table("t").Where("id = ? AND name = ?", 7, "x").Find(&rows).Error)

	spans := dbSpans(rec, parent)
	require.Len(t, spans, 1)
	query := queryText(t, spans[0])
	assert.Contains(t, query, "id = 7 AND name = 'x'")
	assert.NotContains(t, query, "?")
}

func TestTruncateSQL_ShortQueryUnchanged(t *testing.T) {
	assert.Equal(t, "SELECT 1", truncateSQL("SELECT 1"))
}

func TestTruncateSQL_LongQueryCutAt2048Bytes(t *testing.T) {
	in := "INSERT INTO events VALUES " + strings.Repeat("('2026-01-01',1,'a','b','c',1.5,2.5),", 5000)

	out := truncateSQL(in)

	assert.Len(t, out, 2048)
	assert.True(t, strings.HasPrefix(in, out))
}

func TestTruncateSQL_DoesNotSplitMultiByteCharacter(t *testing.T) {
	even := truncateSQL(strings.Repeat("é", 1500))
	assert.Len(t, even, 2048)
	assert.True(t, utf8.ValidString(even))

	odd := truncateSQL("a" + strings.Repeat("é", 1500))
	assert.Len(t, odd, 2047)
	assert.True(t, utf8.ValidString(odd))
}

func TestTrace_SetsDBSystemName(t *testing.T) {
	for _, tc := range []struct{ dialector, want string }{
		{"postgres", "postgresql"},
		{"bigquery", "bigquery"},
	} {
		t.Run(tc.dialector, func(t *testing.T) {
			rec := recordSpans(t)
			db := tracedDB(t, namedDialector{name: tc.dialector})
			ctx, parent := requestContext(t)

			var rows []map[string]any
			require.NoError(t, db.WithContext(ctx).Table("orders").Find(&rows).Error)

			spans := dbSpans(rec, parent)
			require.Len(t, spans, 1)
			assert.Contains(t, spans[0].Attributes(), attribute.String("db.system.name", tc.want))
		})
	}
}

type namedDialector struct {
	postgresLikeDialector
	name string
}

func (d namedDialector) Name() string { return d.name }

func TestTrace_ReusedStatementClearsSpanBetweenQueries(t *testing.T) {
	rec := recordSpans(t)
	db := tracedDB(t, postgresLikeDialector{})
	ctx, parent := requestContext(t)

	var count int64
	var rows []map[string]any
	q := db.WithContext(ctx).Table("orders").Where("id = ?", 7)
	require.NoError(t, q.Count(&count).Error)

	// Reuse the same statement without a trace in context; endSpan must not
	// restore the previous query's parent context or touch its span.
	untraced := context.Background()
	q.Statement.Context = untraced
	require.NoError(t, q.Find(&rows).Error)

	assert.Equal(t, untraced, q.Statement.Context)
	assert.Len(t, dbSpans(rec, parent), 1)
}

func TestTrace_MultilineSQLParsesOperationName(t *testing.T) {
	rec := recordSpans(t)
	db := tracedDB(t, postgresLikeDialector{})
	ctx, parent := requestContext(t)

	require.NoError(t, db.WithContext(ctx).Exec("SELECT\n\tid\nFROM orders").Error)

	spans := dbSpans(rec, parent)
	require.Len(t, spans, 1)
	assert.Contains(t, spans[0].Attributes(), attribute.String("db.operation.name", "select"))
}

func TestTrace_UsesTracerFromContext(t *testing.T) {
	globalRec := recordSpans(t)

	ctxRec := tracetest.NewSpanRecorder()
	ctxTP := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(ctxRec))
	customTracer := ctxTP.Tracer("worker")

	ctx, parent := customTracer.Start(context.Background(), "worker.tick")
	t.Cleanup(func() { parent.End() })
	ctx = fctx.WithTracer(ctx, customTracer)

	db := tracedDB(t, postgresLikeDialector{})
	var rows []map[string]any
	require.NoError(t, db.WithContext(ctx).Table("orders").Where("id = ?", 7).Find(&rows).Error)

	assert.Empty(t, globalRec.Ended())
	spans := dbSpans(ctxRec, parent)
	require.Len(t, spans, 1)
	assert.Equal(t, parent.SpanContext().SpanID(), spans[0].Parent().SpanID())
}

func TestTrace_NonRecordingSpanSkipsExplainAndRestoresParent(t *testing.T) {
	tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.NeverSample()))
	tracer := tp.Tracer("unsampled")

	ctx, parent := tracer.Start(context.Background(), "GET /orders")
	t.Cleanup(func() { parent.End() })
	require.True(t, parent.SpanContext().IsValid())
	require.False(t, parent.IsRecording())
	ctx = fctx.WithTracer(ctx, tracer)

	var varCounts []int
	db := tracedDB(t, explainSpy{varCounts: &varCounts})
	var rows []map[string]any
	q := db.WithContext(ctx).Table("orders").Where("id = ?", 7)
	require.NoError(t, q.Find(&rows).Error)

	assert.Empty(t, varCounts)
	assert.Equal(t, ctx, q.Statement.Context)
}
