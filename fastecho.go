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
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	echootel "github.com/labstack/echo-otel/v4"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"

	"github.com/ingka-group/fastecho/echozap"
	"github.com/ingka-group/fastecho/env"
	"github.com/ingka-group/fastecho/fctx"
	"github.com/ingka-group/fastecho/internal/version"
	"github.com/ingka-group/fastecho/router"
	"github.com/ingka-group/fastecho/telemetry"
)

const (
	hostname        = "HOSTNAME"
	port            = "PORT"
	swaggerUITitle  = "SWAGGER_UI_TITLE"
	swaggerJSONPath = "SWAGGER_JSON_PATH"
)

const (
	defaultWorkerInitialRestartDelay  = 1 * time.Second
	defaultWorkerMaxRestartDelay      = 30 * time.Second
	defaultWorkerStableResetThreshold = 1 * time.Minute
	defaultWorkerCrashLoopThreshold   = 10
)

var (
	// Environment variables for fastecho to operate.
	envs = env.Map{
		hostname: {
			DefaultValue: "localhost",
		},
		port: {
			DefaultValue: "8080",
			IsInteger:    true,
		},
		swaggerJSONPath: {
			// Defines the path to the swagger.json file on the server. This is used by the swagger UI.
			DefaultValue: "/swagger/swagger.json",
		},
		swaggerUITitle: {
			DefaultValue: "FastEcho Service",
		},
		env.LogLevel: env.NewLogLevelVar(),
	}
)

// server is a wrapper around Echo.
type server struct {
	Echo          *echo.Echo
	Router        *router.Router
	Logger        *zap.Logger
	startupLogger *zap.Logger
	Providers     *telemetry.Providers
	Workers       map[string]Worker

	// envs is the resolved env map: the framework declarations merged with the
	// caller's ExtraEnvs overrides. Internal reads go through it, never through
	// the package-level declaration table (an override replaces the *Var there).
	envs env.Map

	workerInitialRestartDelay  time.Duration
	workerMaxRestartDelay      time.Duration
	workerStableResetThreshold time.Duration
	workerCrashLoopThreshold   int
	workerFailures             metric.Int64Counter
}

type FastEcho struct {
	server *server
}

// Run starts a new instance of fastecho.
func Run(cfg *Config) error {
	s, err := newServer(cfg)
	if err != nil {
		return err
	}

	if cfg.EchoFn != nil {
		if err = cfg.EchoFn(s.Echo); err != nil {
			_ = s.Providers.Shutdown(context.Background())
			return err
		}
	}

	if err = s.Router.Setup(); err != nil {
		_ = s.Providers.Shutdown(context.Background())
		return err
	}

	s.logStartup(
		zap.String("section", "Routes configuration"),
		zap.Strings("routes", s.Router.SortedRoutes(s.Echo)),
	)

	return s.run(s.envs[hostname].Value, s.envs[port].Value)
}

// Initialize sets up a new instance of FastEcho and returns a prepared FastEcho type, but does not
// boot the server.
func Initialize(cfg *Config) (*FastEcho, error) {
	s, err := newServer(cfg)
	if err != nil {
		return nil, err
	}

	return &FastEcho{server: s}, nil
}

// Handler returns the Echo handler for the defined FastEcho server.
func (fe *FastEcho) Handler() http.Handler {
	return fe.server.Echo
}

// Shutdown cleanly shuts down the server and any telemetry providers. Both are
// always attempted and their errors joined - a drain error must not skip the
// telemetry flush, which exports the spans of the requests just drained.
func (fe *FastEcho) Shutdown(ctx context.Context) error {
	echoErr := fe.server.Echo.Shutdown(ctx)
	provErr := fe.server.Providers.Shutdown(ctx)
	return errors.Join(provErr, echoErr)
}

// BindValidate binds the request body to v and validates it using the
// registered validator. Use this at the handler boundary.
func BindValidate(ec echo.Context, v any) error {
	if err := ec.Bind(v); err != nil {
		return err
	}
	return ec.Validate(v)
}

func newServer(cfg *Config) (*server, error) {
	s := &server{
		workerInitialRestartDelay:  defaultWorkerInitialRestartDelay,
		workerMaxRestartDelay:      defaultWorkerMaxRestartDelay,
		workerStableResetThreshold: defaultWorkerStableResetThreshold,
		workerCrashLoopThreshold:   defaultWorkerCrashLoopThreshold,
	}

	// If no configuration is passed,
	// the service should still run with default values
	if cfg == nil {
		cfg = &Config{}
	}

	err := s.setup(cfg)
	if err != nil {
		return nil, err
	}

	return s, nil
}

// setup wires the server in dependency order: startup logger, env, logger, telemetry, middlewares, and routes.
func (s *server) setup(cfg *Config) (err error) {
	s.Echo = echo.New()
	s.Echo.HideBanner = true
	s.Echo.HidePort = true

	startupLogger, err := echozap.NewStartup()
	if err != nil {
		return err
	}
	s.startupLogger = startupLogger
	s.logStartup(zap.String("fastecho_version", version.Get()))

	if err = s.loadEnv(cfg); err != nil {
		return err
	}
	if err = s.setupLogger(); err != nil {
		return err
	}
	if err = s.setupTelemetry(cfg); err != nil {
		return err
	}
	defer func() {
		// only shutdown if we errored prematurely
		if err != nil {
			_ = s.Providers.Shutdown(context.Background())
		}
	}()

	s.middlewares(cfg)

	if err = s.setupRouter(cfg); err != nil {
		return err
	}

	s.Workers = cfg.Workers
	return nil
}

// loadEnv merges the framework envs with any caller-supplied extras, resolves
// them, and keeps the resolved map on the server for every later phase.
func (s *server) loadEnv(cfg *Config) error {
	allEnvs := make(env.Map)
	maps.Copy(allEnvs, envs)
	maps.Copy(allEnvs, cfg.ExtraEnvs)

	if err := allEnvs.SetEnv(); err != nil {
		return err
	}
	s.envs = allEnvs
	return nil
}

// setupLogger builds the zap logger and reports the resolved log level.
func (s *server) setupLogger() error {
	// Normalized read (warn + dev fallback on unknown values) — the same value
	// echozap.New builds the logger from, so the banner cannot disagree with it.
	logLevel := env.GetLogLevel()
	logger, err := echozap.New()
	if err != nil {
		return err
	}
	s.Logger = logger

	s.logStartup(
		zap.String("section", "Log configuration"),
		zap.String("log_level_env", logLevel),
		zap.String("echozap_level", s.Logger.Level().String()),
	)

	return nil
}

// setupTelemetry starts the telemetry providers and logs their resolved
// configuration.
func (s *server) setupTelemetry(cfg *Config) error {
	providers, err := telemetry.Init(context.Background(), telemetry.Config{
		SkipTraces:  cfg.Opts.Tracing.Skip,
		SkipMetrics: cfg.Opts.Metrics.Skip,
	})
	if err != nil {
		return err
	}
	s.Providers = providers

	// One counter for all workers, labelled per worker/kind at record time.
	// Created here by construction so it exists whenever workers can run;
	// MeterProvider is always non-nil (noop when metrics are skipped).
	s.workerFailures, _ = providers.MeterProvider.Meter(telemetry.ScopeName).Int64Counter(
		"fastecho.worker.failures",
		metric.WithDescription("background worker panics and error exits"),
		metric.WithUnit("{failure}"),
	)

	s.logTelemetryConfig(s.Providers.Info())

	return nil
}

func (s *server) logTelemetryConfig(info telemetry.Info) {
	fields := []zap.Field{
		zap.String("section", "Telemetry configuration"),
		zap.String("service_name", info.ServiceName),
		zap.Bool("traces_enabled", info.TracesEnabled),
	}
	if info.TracesEnabled {
		fields = append(fields, zap.String("traces_exporter", info.TracesExporter))
		if info.TracesOTLPProtocol != "" {
			fields = append(fields,
				zap.String("traces_otlp_protocol", info.TracesOTLPProtocol),
				zap.String("traces_otlp_endpoint", info.TracesOTLPEndpoint),
			)
		}
	}
	fields = append(fields, zap.Bool("metrics_enabled", info.MetricsEnabled))
	if info.MetricsEnabled {
		fields = append(fields, zap.String("metrics_exporter", info.MetricsExporter))
	}
	fields = append(fields, zap.String("metrics_delivery", info.MetricsDelivery))
	if info.MetricsOTLPProtocol != "" {
		fields = append(fields,
			zap.String("metrics_otlp_protocol", info.MetricsOTLPProtocol),
			zap.String("metrics_otlp_endpoint", info.MetricsOTLPEndpoint),
		)
	}
	s.logStartup(fields...)
}

func (s *server) logStartup(fields ...zap.Field) {
	if s.startupLogger != nil {
		s.startupLogger.Info("startup", fields...)
	}
}

// setupRouter builds the router and validator, then registers caller and plugin
// routes and validations onto them.
func (s *server) setupRouter(cfg *Config) error {
	fastechoRouter, err := router.NewRouter(
		router.Config{
			Echo:             s.Echo,
			Routes:           cfg.Routes,
			SkipMetrics:      cfg.Opts.Metrics.Skip,
			SkipHealthChecks: cfg.Opts.HealthChecks.Skip,
			HealthChecksDB:   cfg.Opts.HealthChecks.DB,
			SwaggerTitle:     s.envs[swaggerUITitle].Value,
			SwaggerPath:      s.envs[swaggerJSONPath].Value,
			MetricsGatherer:  s.Providers.PrometheusGatherer,
		},
	)
	if err != nil {
		return err
	}

	vdt, err := router.NewValidator()
	if err != nil {
		return err
	}
	if cfg.ValidationRegistrar != nil {
		if err = cfg.ValidationRegistrar(vdt); err != nil {
			return err
		}
	}

	for _, plugin := range cfg.Plugins {
		if plugin.ValidationRegistrar != nil {
			if err = plugin.ValidationRegistrar(vdt); err != nil {
				return errors.New("error registering plugin validation: " + err.Error())
			}
		}
		if err = plugin.Routes(s.Echo, fastechoRouter); err != nil {
			return errors.New("error registering plugin routes: " + err.Error())
		}
	}

	s.Echo.Validator = vdt
	s.Router = fastechoRouter

	return nil
}

// middlewares configures all the middlewares for Echo.
func (s *server) middlewares(cfg *Config) {
	skip := func(c echo.Context) bool {
		return isSwaggerRoute(c) || isMetricsRoute(c) || isHealthRoute(c)
	}

	// 1. Safety net, outermost: catches panics thrown by the middlewares
	// themselves. Handler panics are caught by the inner recover (registered
	// last), which still sees the span and correlation context; by the time a
	// panic unwinds to this layer echootel has restored the pre-request
	// context, so this logs bare.
	s.Echo.Use(middleware.RecoverWithConfig(middleware.RecoverConfig{
		DisablePrintStack: true,
		LogErrorFunc: func(c echo.Context, err error, stack []byte) error {
			req := c.Request()
			s.Logger.Error("panic recovered (middleware)",
				zap.Error(err),
				zap.String("method", req.Method),
				zap.String("uri", req.RequestURI),
				zap.ByteString("stack", stack),
			)
			return err
		},
	}))

	// 2. Request ID, before trace: so it can be set as a span attribute.
	s.Echo.Use(middleware.RequestIDWithConfig(middleware.RequestIDConfig{
		Skipper:   skip,
		Generator: fctx.NewRequestID,
	}))

	// 3. echootel trace + metrics, registered only when a signal is on.
	// ServerName is left blank so server.address comes from the request Host.
	if !cfg.Opts.Tracing.Skip || !cfg.Opts.Metrics.Skip {
		s.Echo.Use(echootel.NewMiddlewareWithConfig(echootel.Config{
			TracerProvider: s.Providers.TracerProvider,
			MeterProvider:  s.Providers.MeterProvider,
			Skipper:        skip,
		}))
	}

	// 4. fctx: enriches the request logger + sets fastecho.request_id on the span.
	// Providers is always non-nil; a noop tracer when tracing is skipped.
	tracer := s.Providers.TracerProvider.Tracer(telemetry.ScopeName)
	s.Echo.Use(fctx.Middleware(s.Logger, tracer))

	// 5. Gzip.
	s.Echo.Use(middleware.GzipWithConfig(middleware.GzipConfig{
		Skipper: func(c echo.Context) bool { return isSwaggerRoute(c) || isMetricsRoute(c) },
	}))

	// 6. Access log: sees the final status of every request, including panics
	// converted to errors by the recover below it.
	if !cfg.Opts.Logs.Skip {
		s.Echo.Use(echozap.ZapLoggerMiddlewareWithConfig(s.Logger, echozap.ZapLoggerMiddlewareConfig{
			Skipper: skip,
		}))
	}

	// 7. Recover, innermost: converts handler panics to errors while the span,
	// request logger, and request id are still live, so the access log, the
	// HTTP metrics, the span status, and this log line all record the failure.
	s.Echo.Use(middleware.RecoverWithConfig(middleware.RecoverConfig{
		DisablePrintStack: true,
		LogErrorFunc: func(c echo.Context, err error, stack []byte) error {
			req := c.Request()
			fields := append(fctx.Fields(req.Context()),
				zap.Error(err),
				zap.String("method", req.Method),
				zap.String("path", c.Path()),
				zap.String("uri", req.RequestURI),
				zap.ByteString("stack", stack),
			)
			s.Logger.Error("panic recovered", fields...)
			return err
		},
	}))
}

// run starts the server and listens for interrupt signals to gracefully shut it down.
func (s *server) run(host string, port string) error {
	// Catch-all for crashes the runtime can still report: on a runtime-fatal
	// error (stack overflow, concurrent map writes, out-of-memory, etc.) or an
	// unrecovered panic, the runtime writes a full stack dump to stderr before
	// exiting. "all" includes every goroutine, not just the offending one, so a
	// restarted service always leaves a traceable cause in the logs. Mirrors
	// GOTRACEBACK=all without relying on the deployment to set it. Note: this
	// cannot help on SIGKILL / kernel OOM-kill, where the process dies instantly.
	debug.SetTraceback("all")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return s.serve(ctx, host, port)
}

// serve starts the HTTP server and shuts it down gracefully once ctx is done.
func (s *server) serve(ctx context.Context, host string, port string) error {
	defer func() { _ = s.Providers.Shutdown(context.Background()) }()

	// Flush buffered logs on the way out
	defer func() { _ = s.Logger.Sync() }()

	// Start background workers, tracked so shutdown can wait for them to drain.
	var workers sync.WaitGroup
	for name, w := range s.Workers {
		workers.Go(func() { s.runWorker(ctx, name, w) })
	}

	// Start server
	go func() {
		serviceURL := fmt.Sprintf("%s:%v", host, port)
		if err := s.Echo.Start(serviceURL); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.Echo.Logger.Panicf("Shutting down the server! \n%s", err)
		}
	}()

	// Wait for the shutdown signal, then drain in-flight requests with a 10s timeout.
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := s.Echo.Shutdown(shutdownCtx)

	// Wait for workers to unwind, bounded by the same shutdown budget.
	s.drainWorkers(shutdownCtx, &workers)

	return err
}

// isMetricsRoute returns whether the request is to metrics endpoint.
func isMetricsRoute(ctx echo.Context) bool {
	return strings.Contains(ctx.Request().URL.Path, "/metrics")
}

// isSwaggerRoute returns whether the request is to swagger endpoint.
func isSwaggerRoute(ctx echo.Context) bool {
	return strings.Contains(ctx.Request().URL.Path, "/swagger/")
}

// isHealthRoute returns whether the request is to health endpoint.
func isHealthRoute(ctx echo.Context) bool {
	return strings.Contains(ctx.Request().URL.Path, "/health")
}
