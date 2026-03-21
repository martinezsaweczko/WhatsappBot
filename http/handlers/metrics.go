package handlers

import (
	"log/slog"
	"net/http"

	"github.com/martinezsaweczko/WhatsappBot/config"
	"github.com/martinezsaweczko/WhatsappBot/o11"
)

// Handler is an alias for http.Handler
type Handler = http.Handler

// Router defines the interface for registering routes
type Router interface {
	Handle(pattern string, handler http.Handler)
}

type MetricsHandlerConfig struct {
	Log          *slog.Logger
	Obervability o11.ObservabilityInst
	Cfg          config.Config
}

type MetricsHandler struct {
	log          *slog.Logger
	obervability o11.ObservabilityInst
	cfg          config.Config
}

// NewMetricsHandler creates a new metrics handler
func (m *MetricsHandlerConfig) NewMetricsHandler() *MetricsHandler {
	// This is a wrapper to simplify imports in the app package
	metricsHandler := &MetricsHandler{
		log:          m.Log,
		obervability: m.Obervability,
		cfg:          m.Cfg,
	}
	return metricsHandler
}

// ServeHTTP implements the http.Handler interface
// func (m *MetricsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
// 	// This will be handled by the actual prometheus handler passed to registerRoutes
// 	w.WriteHeader(http.StatusOK)
// 	w.Write([]byte("OK"))
// }

// Register the routes for the metrics handler
func (m *MetricsHandler) RegisterRoutes(router Router, handler http.Handler) {
	// Register the metrics handler route
	if m.cfg.O11.PrometheusPath != "" {
		router.Handle(m.cfg.O11.PrometheusPath, handler)
	}
}
