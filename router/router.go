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

package router

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	swguicdn "github.com/swaggest/swgui/v5cdn"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/ingka-group/fastecho/echozap"
	"github.com/ingka-group/fastecho/errs"
	"github.com/ingka-group/fastecho/health"
)

// Router contains all the available routes of the service.
type Router struct {
	Routes []Route
	logger *zap.Logger
}

// Config contains the configuration for the router.
type Config struct {
	Echo             *echo.Echo
	Routes           func(e *echo.Echo, r *Router) error
	SkipMetrics      bool
	SkipHealthChecks bool
	HealthChecksDB   *gorm.DB
	SwaggerTitle     string
	SwaggerPath      string
	MetricsGatherer  prometheus.Gatherer // served at /metrics (merged OTel + default registry); nil when metrics aren't scraped
	Logger           *zap.Logger
}

// Route contains the details of a route.
type Route struct {
	group       *echo.Group
	path        string
	handlerFunc echo.HandlerFunc
	restVerb    string
}

// NewRouter creates a new Router.
func NewRouter(cfg Config) (*Router, error) {
	r := &Router{
		Routes: make([]Route, 0),
		logger: cfg.Logger,
	}

	if !cfg.SkipHealthChecks {
		healthHandler := health.NewHandler(cfg.HealthChecksDB)

		r.Routes = append(r.Routes, Route{
			path:        "/health/ready",
			group:       cfg.Echo.Group(""),
			handlerFunc: healthHandler.Ready,
			restVerb:    http.MethodGet,
		})

		r.Routes = append(r.Routes, Route{
			path:        "/health/live",
			group:       cfg.Echo.Group(""),
			handlerFunc: healthHandler.Live,
			restVerb:    http.MethodGet,
		})
	}

	if cfg.Routes != nil {
		err := cfg.Routes(cfg.Echo, r)
		if err != nil {
			return nil, err
		}
	}

	if !cfg.SkipMetrics {
		r.addMetrics(cfg.Echo, cfg.MetricsGatherer)
	}

	r.addSwagger(cfg.Echo, cfg.SwaggerTitle, cfg.SwaggerPath)

	return r, nil
}

// AddRoute adds a route.
func AddRoute(r *Router, group *echo.Group, path string, handlerFunc echo.HandlerFunc, restVerb string) *Router {
	r.Routes = append(r.Routes, Route{
		group:       group,
		path:        path,
		handlerFunc: handlerFunc,
		restVerb:    restVerb,
	})

	return r
}

// addMetrics serves the provided gatherer at /metrics. With the default
// prometheus exporter telemetry.Init supplies the merged registry (OTel
// metrics + prometheus.DefaultGatherer); under OTLP push it supplies nil and
// /metrics is not mounted — an endpoint without the service's real metrics
// would advertise the wrong pipeline, and no endpoint is clearer than a
// misleading one.
func (r *Router) addMetrics(e *echo.Echo, gatherer prometheus.Gatherer) *Router {
	if gatherer == nil {
		return r
	}
	// EnableOpenMetrics so exemplars (the trace_id/span_id the OTel exporter attaches
	// to metrics) survive exposition; the classic Prometheus text format can't encode
	// them. Content-negotiated, so a non-OpenMetrics scraper still gets plain text.
	e.GET("/metrics", echo.WrapHandler(promhttp.HandlerFor(gatherer, promhttp.HandlerOpts{
		EnableOpenMetrics: true,
	})))
	return r
}

const (
	swaggerPath = "/swagger"
)

// addSwagger adds a handler for swagger documentation to the given route.
func (r *Router) addSwagger(e *echo.Echo, title, path string) *Router {
	// Register the swagger.json to the server as a static resource
	e.File("swagger/swagger.json", "api/swagger.json")

	e.GET(swaggerPath, serveSwaggerUI(title, path))
	return r
}

// Setup configures the routes for echo.
func (r *Router) Setup() error {
	for _, route := range r.Routes {
		if route.group == nil {
			return errs.New("group is not defined for the route: " + route.path)
		}
		switch route.restVerb {
		case http.MethodGet:
			route.group.GET(route.path, route.handlerFunc)
		case http.MethodPost:
			route.group.POST(route.path, route.handlerFunc)
		case http.MethodPatch:
			route.group.PATCH(route.path, route.handlerFunc)
		case http.MethodDelete:
			route.group.DELETE(route.path, route.handlerFunc)
		case http.MethodPut:
			route.group.PUT(route.path, route.handlerFunc)
		default:
			return errs.New(
				fmt.Sprintf("not suitable router method found for: %s", route.restVerb),
			)
		}
	}

	return nil
}

// PrintRoutes prints all the available routes registered in the Echo framework,
// sorted by path then method so the boot output is stable across restarts.
func (r *Router) PrintRoutes(e *echo.Echo) {
	routes := e.Routes()
	slices.SortFunc(routes, func(a, b *echo.Route) int {
		if a.Path != b.Path {
			return strings.Compare(a.Path, b.Path)
		}
		return strings.Compare(a.Method, b.Method)
	})

	items := make([]string, len(routes))
	for i, route := range routes {
		items[i] = fmt.Sprintf("%s %s", route.Method, route.Path)
	}

	log := r.logger
	if log == nil {
		var err error
		log, err = echozap.NewStartup()
		if err != nil {
			return
		}
		defer func() { _ = log.Sync() }()
	}
	log.Info("startup",
		zap.String("section", "Routes configuration"),
		zap.Strings("routes", items),
	)
}

// serveSwaggerUI serves the swagger UI.
func serveSwaggerUI(title, path string) echo.HandlerFunc {
	return func(c echo.Context) error {
		swguicdn.NewHandler(
			title, path, swaggerPath,
		).ServeHTTP(c.Response().Writer, c.Request())

		return nil
	}
}
