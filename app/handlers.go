package app

import (
	"github.com/martinezsaweczko/WhatsappBot/http/handlers"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// initHandlers initializes all HTTP handlers and registers them with the server
func (app *App) initHandlers() {

	// Initialize metrics handler
	metricsHandlerConf := handlers.MetricsHandlerConfig{
		Log:           app.log,
		Observability: app.observability,
		Cfg:           app.config,
	}

	app.handlers = &Handlers{}
	app.handlers.metricsHandler = metricsHandlerConf.NewMetricsHandler()

}

// registerRoutes registers all HTTP routes to the server's mux
func (app *App) registerRoutes() {

	// Register metrics handler
	if app.config.O11.PrometheusPath != "" {
		app.log.Info("Registering metrics handler", "path", app.config.O11.PrometheusPath)
		app.handlers.metricsHandler.RegisterRoutes(app.server, promhttp.Handler())
	}
}
