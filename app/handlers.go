package app

import (
	_ "github.com/martinezsaweczko/WhatsappBot/docs" // This is required to serve swagger docs, it registers the swagger files with the httpSwagger handler
	"github.com/martinezsaweczko/WhatsappBot/http/handlers"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	httpSwagger "github.com/swaggo/http-swagger"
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

	// Initialize version handler
	versionHandlerConf := handlers.VersionHandlerConfig{
		Log:           app.log,
		Observability: app.observability,
		Cfg:           app.config,
	}
	app.handlers.versionHandler = versionHandlerConf.NewVersionHandler()

	// Initialize swagger handler
	swaggerHandlerConf := handlers.SwaggerHandlerConfig{
		Log:           app.log,
		Observability: app.observability,
		Cfg:           app.config,
	}
	swaggerHandler := swaggerHandlerConf.NewSwaggerHandler()
	app.handlers.swaggerHandler = swaggerHandler
}

// registerRoutes registers all HTTP routes to the server's mux
func (app *App) registerRoutes() {

	// Register metrics handler
	if app.config.O11.PrometheusPath != "" {
		app.log.Info("Registering metrics handler", "path", app.config.O11.PrometheusPath)
		app.handlers.metricsHandler.RegisterRoutes(app.server, promhttp.Handler())
	}

	// Register version handler
	app.handlers.versionHandler.RegisterRoutes(app.server)

	// Register swagger handler
	app.handlers.swaggerHandler.RegisterRoutes(app.server, httpSwagger.WrapHandler)
}
