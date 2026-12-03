// Copyright © 2026 Ingka Holding B.V. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// You may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package fctx

import (
	"context"

	"github.com/labstack/echo/v4"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var noStacktrace = zap.LevelEnablerFunc(func(zapcore.Level) bool { return false })

type loggerKey struct{}
type tracerKey struct{}
type requestIDKey struct{}

// WithLogger stores the logger in ctx.
func WithLogger(ctx context.Context, l *zap.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, l)
}

// WithTracer stores the tracer in ctx.
func WithTracer(ctx context.Context, t trace.Tracer) context.Context {
	return context.WithValue(ctx, tracerKey{}, t)
}

// WithRequestID stores the request ID in ctx.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// MiddlewareConfig configures [MiddlewareWithConfig].
type MiddlewareConfig struct {
	// SuppressStacktraceOnSampledSpan drops stack traces from the request
	// logger when the request carries a sampled span, because the exported
	// trace already points at the failing span.
	SuppressStacktraceOnSampledSpan bool
}

// Middleware injects logger, tracer, and request ID into the request's
// context.Context, making them available via [Logger], [Tracer], and
// [RequestID].
//
// tracer may be nil (tracing disabled). [Tracer] returns a no-op fallback.
func Middleware(logger *zap.Logger, tracer trace.Tracer) echo.MiddlewareFunc {
	return MiddlewareWithConfig(logger, tracer, MiddlewareConfig{})
}

// MiddlewareWithConfig is [Middleware] with [MiddlewareConfig].
func MiddlewareWithConfig(logger *zap.Logger, tracer trace.Tracer, cfg MiddlewareConfig) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ec echo.Context) error {
			req := ec.Request()
			ctx := req.Context()

			if reqID := ec.Response().Header().Get(echo.HeaderXRequestID); reqID != "" {
				ctx = WithRequestID(ctx, reqID)
				trace.SpanFromContext(ctx).SetAttributes(
					attribute.String("fastecho.request_id", reqID),
				)
			}

			reqLogger := logger.With(Fields(ctx)...)
			if cfg.SuppressStacktraceOnSampledSpan && trace.SpanContextFromContext(ctx).IsSampled() {
				reqLogger = reqLogger.WithOptions(zap.AddStacktrace(noStacktrace))
			}
			ctx = WithLogger(ctx, reqLogger)
			if tracer != nil {
				ctx = WithTracer(ctx, tracer)
			}

			ec.SetRequest(req.WithContext(ctx))
			return next(ec)
		}
	}
}
