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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/utils/tests"

	"github.com/ingka-group/fastecho/db"
)

func TestNewDBOptions_DisableTracing(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	opts := append(newDBOptions(), db.WithLogger(zap.NewNop()))
	gdb, err := db.Open(tests.DummyDialector{}, &gorm.Config{DryRun: true, DisableAutomaticPing: true}, time.Second, opts...)
	require.NoError(t, err)

	ctx, span := otel.Tracer("test").Start(context.Background(), "request")
	gdb.WithContext(ctx).Exec("SELECT 1")
	span.End()

	assert.Len(t, rec.Ended(), 1, "only the request span, no DB span")
}
