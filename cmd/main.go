package main

// @title           Swagger Example API
// @version         1.0
// @description     This is a sample server celler server.
// @termsOfService  http://swagger.io/terms/

// @contact.name   API Support
// @contact.url    http://www.swagger.io/support
// @contact.email  support@swagger.io

// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html

// @host      localhost:8080
// @BasePath  /api/v1

// @securityDefinitions.apiKey Bearer
// @in header
// @name Authorization

// @externalDocs.description  OpenAPI
// @externalDocs.url          https://swagger.io/resources/open-api/

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"

	"github.com/gofrs/uuid"

	_ "github.com/go-sql-driver/mysql"
	"github.com/martinezsaweczko/WhatsappBot/app"
	"github.com/martinezsaweczko/WhatsappBot/config"
	"github.com/martinezsaweczko/WhatsappBot/docs"
	"github.com/martinezsaweczko/WhatsappBot/http_server"
	"github.com/martinezsaweczko/WhatsappBot/model"
	"github.com/martinezsaweczko/WhatsappBot/o11"
	"github.com/martinezsaweczko/WhatsappBot/repository"
	"github.com/martinezsaweczko/WhatsappBot/services"
	_ "github.com/mattn/go-sqlite3"
)

// Buildinfo variables set via LDFlags in the Makefile
var (
	version   string
	buildTime string
	appName   string
)

// initializeDatabase creates and configures the database connection pool
func initializeDatabase(ctx context.Context, dbCfg *config.DatabaseConfig, log *slog.Logger) (*sql.DB, error) {
	connString := dbCfg.GetConnectionString()
	db, err := sql.Open("mysql", connString)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}

	// Test the connection
	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(dbCfg.MaxConn)
	db.SetMaxIdleConns(dbCfg.MinConn)
	db.SetConnMaxLifetime(0) // connections never expire

	log.Info("Database connection pool initialized",
		"endpoint", dbCfg.Endpoint,
		"port", dbCfg.Port,
		"database", dbCfg.Database,
		"max_connections", dbCfg.MaxConn,
		"min_connections", dbCfg.MinConn,
	)

	return db, nil
}

func main() {

	// Create context for the application
	ctx := context.Background()
	// Create an instance of the application
	cfg, err := config.LoadConfig()
	if err != nil {
		fmt.Printf("Configuration error: %v\n", err)
		os.Exit(1)
	}

	// Create logger with config options
	file, errFile := config.LogFilePath(cfg.Log.FilePath)
	if errFile != nil {
		fmt.Printf("Error opening log file: %v\n", errFile)
		os.Exit(1)
	}

	defer file.Close()

	logLevel := config.ParseLogLevel(cfg.Log.Level)
	log := slog.New(slog.NewTextHandler(file, &slog.HandlerOptions{Level: logLevel}))

	// Group execution UUID for all logs in this run
	executionID, _ := uuid.NewV4()
	log = log.With("execution_id", executionID)

	httpConf := &http_server.HTTPServerConfig{
		Addr:         cfg.HttpServer.Address,
		Port:         cfg.HttpServer.Port,
		Timeout:      cfg.HttpServer.Timeout,
		ReadTimeout:  cfg.HttpServer.ReadTimeout,
		WriteTimeout: cfg.HttpServer.WriteTimeout,
		Log:          log,
	}

	// Print build info and configuration details to the log
	log.Info("Build Info information", "version", version, "build_time", buildTime, "app_name", appName)
	log.Info("Configuration loaded", "http_address", httpConf.Addr, "http_port", httpConf.Port, "http_timeout", httpConf.Timeout, "http_read_timeout", httpConf.ReadTimeout, "http_write_timeout", httpConf.WriteTimeout, "log_level", cfg.Log.Level, "log_file_path", cfg.Log.FilePath)
	log.Info("Database configuration",
		"endpoint", cfg.Database.Endpoint,
		"port", cfg.Database.Port,
		"database", cfg.Database.Database,
		"max_conn", cfg.Database.MaxConn,
		"min_conn", cfg.Database.MinConn,
		"retry_attempts", cfg.Database.RetryAttempts,
		"retry_delay_ms", cfg.Database.RetryDelay.Milliseconds(),
		"retry_multiplier", cfg.Database.RetryMultiplier,
		"retry_max_delay_ms", cfg.Database.RetryMaxDelay.Milliseconds(),
	)
	log.Info("Circuit breaker configuration",
		"failure_threshold", cfg.Database.CircuitBreakerFailureThreshold,
		"success_threshold", cfg.Database.CircuitBreakerSuccessThreshold,
		"timeout_ms", cfg.Database.CircuitBreakerTimeout.Milliseconds(),
		"half_open_max_requests", cfg.Database.CircuitBreakerHalfOpenMax,
	)
	log.Info("WhatsApp service configuration",
		"timeout_seconds", cfg.WhatsApp.Timeout.Seconds(),
	)

	// Add app name to O11 configuration
	configO11 := &config.O11Config{
		TracerEndpoint: cfg.O11.TracerEndpoint,
		PrometheusPath: cfg.O11.PrometheusPath,
		ServiceName:    appName,
	}

	// Validate O11 configuration
	if err := configO11.Validate(); err != nil {
		log.Error("Invalid O11 configuration", "error", err)
		os.Exit(1)
	}

	cfg.O11 = *configO11

	// Set up OpenTelemetry providers.
	otelShutdown, observabilityInst, otelErr := o11.SetupOTelSDK(ctx, &cfg.O11)
	if otelErr != nil {
		log.Error("OpenTelemetry setup error", "error", otelErr)
		os.Exit(1)
	}

	defer otelShutdown(ctx)

	// Set programatically swagger info
	// programmatically set swagger info
	docs.SwaggerInfo.Title = "Go Api Template"
	docs.SwaggerInfo.Description = "Template API"
	docs.SwaggerInfo.Version = "1.0"
	docs.SwaggerInfo.Host = fmt.Sprintf("%s:%d", httpConf.Addr, httpConf.Port)
	docs.SwaggerInfo.BasePath = "/api/v1"
	docs.SwaggerInfo.Schemes = []string{"http", "https"}

	//httpServer is an implementation of the Server interface defined in the app package
	httpServer := httpConf.New()

	// Initialize database connection pool
	log.Info("Initializing database connection pool...")
	db, dbErr := initializeDatabase(ctx, &cfg.Database, log)
	if dbErr != nil {
		log.Error("Failed to initialize database", "error", dbErr)
		os.Exit(1)
	}
	defer db.Close()

	// Initialize notification repository
	notificationRepo := &repository.NotificationRepositoryConfig{
		DB:            db,
		Log:           log,
		Observability: &observabilityInst,
		DBConfig:      &cfg.Database,
	}

	notificationRepoObject, errNotif := notificationRepo.NewNotificationRepository()
	if errNotif != nil {
		log.Error("Failed to initialize notification repository", "error", errNotif)
		os.Exit(1)
	}

	log.Info("Notification repository initialized with resilience patterns",
		"retry_enabled", true,
		"circuit_breaker_enabled", true,
		"retry_attempts", cfg.Database.RetryAttempts,
		"retry_delay_ms", cfg.Database.RetryDelay.Milliseconds(),
		"circuit_breaker_state", "closed",
	)

	// Initialize WhatsApp service and client
	log.Info("Initializing WhatsApp client...", "timeout", cfg.WhatsApp.Timeout)
	whatsAppService := services.WhatsAppServiceConfig{
		Log:            log,
		WhatsAppConfig: &cfg.WhatsApp,
		Observability:  &observabilityInst,
	}

	whatsappServiceObject, errWhatsApp := whatsAppService.NewWhatsAppService()
	if errWhatsApp != nil {
		log.Error("Failed to initialize WhatsApp service", "error", errWhatsApp)
		os.Exit(1)
	}

	whatsappServiceObject.WithNotificationRepository(notificationRepoObject)

	// TODO: Change whatsapp_store.db to a configurable path and ensure it is created with appropriate permissions before running the app
	whatsAppErr := whatsappServiceObject.Initialize(ctx, "./whatsapp_store.db")
	if whatsAppErr != nil {
		log.Error("Failed to initialize WhatsApp service", "error", whatsAppErr)
		os.Exit(1)
	}

	whatsappServiceObject.Start(ctx)
	log.Info("WhatsApp client is ready")

	// Build app with all dependencies injected
	app := app.NewApp(cfg).
		WithServer(httpServer).
		WithLog(log).
		WithObservability(&observabilityInst).
		WithBuildInfo(model.BuildInfo{
			Version:   version,
			BuildTime: buildTime,
			AppName:   appName,
		}).
		WithBasePath("/api/v1").
		WithWhatsAppService(whatsappServiceObject)

	// Run the application
	errApp := app.Run()
	if errApp != nil {
		log.Error("Application error", "error", errApp)
		os.Exit(1)
	}

	log.Info("Application terminated")

	// Cleanup: disconnect WhatsApp client
	whatsappServiceObject.Disconnect()
}
