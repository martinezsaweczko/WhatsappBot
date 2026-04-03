package config

import (
	"flag"
	"fmt"
	"strings"
	"time"
)

type Config struct {
	HttpServer ServerConfig
	Log        LogConfig
	O11        O11Config
	JWT        JWTConfig
	Database   DatabaseConfig
	WhatsApp   WhatsAppConfig
}

type ConfigError struct {
	Message        string
	AppendedErrors []error
}

// Error implements the error interface for ConfigError
// It formats all validation errors into a single error message
func (ce *ConfigError) Error() string {
	if len(ce.AppendedErrors) == 0 {
		return ce.Message
	}

	var errMessages []string
	for _, err := range ce.AppendedErrors {
		errMessages = append(errMessages, err.Error())
	}

	return fmt.Sprintf("%s:\n  - %s", ce.Message, strings.Join(errMessages, "\n  - "))
}

// Load configuration from file or environment variables
// Parse for stdin
// Return the configuration struct
func LoadConfig() (*Config, *ConfigError) {
	config := &Config{}
	// Initialize HttpServerConfig fields
	config.HttpServer = ServerConfig{}
	listErrors := []error{}

	// Define command-line flags for HTTP server configuration
	var serverAddress string
	var serverPort int
	var serverTimeout int
	var serverReadTimeout int
	var serverWriteTimeout int

	// Define command-line flags for LOG configuration
	var logLevel string
	var logFilePath string

	// Define command-line flags for O11 configuration
	var o11TracerEndpoint string
	var o11PrometheusPath string

	// Define command-line flags for JWT configuration
	var jwtPublicKeyPath string
	var jwtPrivateKeyPath string

	// Define command-line flags for Database configuration
	var dbEndpoint string
	var dbPort int
	var dbUser string
	var dbPassword string
	var dbName string
	var dbMaxConn int
	var dbMinConn int
	var dbRetryAttempts int
	var dbRetryDelay int // milliseconds
	var dbRetryMultiplier float64
	var dbRetryMaxDelay int // milliseconds
	var dbCBFailureThreshold int
	var dbCBSuccessThreshold int
	var dbCBTimeout int // milliseconds
	var dbCBHalfOpenMax int

	// Define command-line flags for WhatsApp configuration
	var whatsappTimeout int // seconds

	// Flags server
	flag.StringVar(&serverAddress, "http-address", "localhost", "HTTP server address")
	flag.IntVar(&serverPort, "http-port", 8080, "HTTP server port")
	flag.IntVar(&serverTimeout, "http-timeout", 30, "HTTP server timeout in seconds")
	flag.IntVar(&serverReadTimeout, "http-read-timeout", 10, "HTTP server read timeout in seconds")
	flag.IntVar(&serverWriteTimeout, "http-write-timeout", 10, "HTTP server write timeout in seconds")

	// Flags log
	flag.StringVar(&logLevel, "log-level", "info", "Log level (debug, info, warn, error)")
	flag.StringVar(&logFilePath, "log-file-path", "stdout", "Log file path (default is stdout)")

	//O11 flags
	flag.StringVar(&o11TracerEndpoint, "o11-tracer-endpoint", "", "OpenTelemetry tracer endpoint (gRPC, without http:// or https://)")
	flag.StringVar(&o11PrometheusPath, "o11-prometheus-path", "", "OpenTelemetry Prometheus metrics path (default is /metrics)")

	// JWT flags
	flag.StringVar(&jwtPublicKeyPath, "jwt-public-key-path", "keys/public.pem", "Path to JWT public key file")
	flag.StringVar(&jwtPrivateKeyPath, "jwt-private-key-path", "keys/private.pem", "Path to JWT private key file")

	// Database flags
	flag.StringVar(&dbEndpoint, "db-endpoint", "localhost", "Database endpoint")
	flag.IntVar(&dbPort, "db-port", 3306, "Database port")
	flag.StringVar(&dbUser, "db-user", "root", "Database user")
	flag.StringVar(&dbPassword, "db-password", "", "Database password")
	flag.StringVar(&dbName, "db-name", "whatsappbot", "Database name")
	flag.IntVar(&dbMaxConn, "db-max-conn", 25, "Database maximum connections")
	flag.IntVar(&dbMinConn, "db-min-conn", 5, "Database minimum connections")
	flag.IntVar(&dbRetryAttempts, "db-retry-attempts", 3, "Number of database retry attempts on failure")
	flag.IntVar(&dbRetryDelay, "db-retry-delay", 100, "Initial delay between retries in milliseconds")
	flag.Float64Var(&dbRetryMultiplier, "db-retry-multiplier", 2.0, "Exponential backoff multiplier for retries (default 2.0)")
	flag.IntVar(&dbRetryMaxDelay, "db-retry-max-delay", 5000, "Maximum delay between retries in milliseconds")
	// Circuit breaker flags
	flag.IntVar(&dbCBFailureThreshold, "db-cb-failure-threshold", 5, "Circuit breaker: number of failures to open")
	flag.IntVar(&dbCBSuccessThreshold, "db-cb-success-threshold", 2, "Circuit breaker: number of successes to close")
	flag.IntVar(&dbCBTimeout, "db-cb-timeout", 30000, "Circuit breaker: timeout before half-open in milliseconds")
	flag.IntVar(&dbCBHalfOpenMax, "db-cb-half-open-max", 1, "Circuit breaker: max requests in half-open state")

	// WhatsApp flags
	flag.IntVar(&whatsappTimeout, "whatsapp-timeout", 20, "WhatsApp service timeout in seconds")

	flag.Parse()

	config.HttpServer.Address = serverAddress
	config.HttpServer.Port = serverPort
	config.HttpServer.Timeout = serverTimeout
	config.HttpServer.ReadTimeout = serverReadTimeout
	config.HttpServer.WriteTimeout = serverWriteTimeout

	if err := config.HttpServer.validate(); err != nil {
		listErrors = append(listErrors, err)
	}

	config.Log.Level = logLevel
	config.Log.FilePath = logFilePath

	if err := config.Log.validate(); err != nil {
		listErrors = append(listErrors, err)
	}

	// Set O11 configuration
	o11Conf := &O11Config{
		TracerEndpoint: o11TracerEndpoint,
		PrometheusPath: o11PrometheusPath,
	}

	config.O11 = *o11Conf

	if err := o11Conf.Validate(); err != nil {
		listErrors = append(listErrors, err)
	}

	// Set JWT configuration
	config.JWT = JWTConfig{
		PublicKeyPath:  jwtPublicKeyPath,
		PrivateKeyPath: jwtPrivateKeyPath,
	}

	if err := config.JWT.LoadKeys(); err != nil {
		listErrors = append(listErrors, err)
	}

	// Set Database configuration
	config.Database = DatabaseConfig{
		Endpoint:                       dbEndpoint,
		Port:                           dbPort,
		User:                           dbUser,
		Password:                       dbPassword,
		Database:                       dbName,
		MaxConn:                        dbMaxConn,
		MinConn:                        dbMinConn,
		RetryAttempts:                  dbRetryAttempts,
		RetryDelay:                     time.Duration(dbRetryDelay) * time.Millisecond,
		RetryMultiplier:                dbRetryMultiplier,
		RetryMaxDelay:                  time.Duration(dbRetryMaxDelay) * time.Millisecond,
		CircuitBreakerFailureThreshold: dbCBFailureThreshold,
		CircuitBreakerSuccessThreshold: dbCBSuccessThreshold,
		CircuitBreakerTimeout:          time.Duration(dbCBTimeout) * time.Millisecond,
		CircuitBreakerHalfOpenMax:      dbCBHalfOpenMax,
	}

	if err := config.Database.validate(); err != nil {
		listErrors = append(listErrors, err)
	}

	// Set WhatsApp configuration
	config.WhatsApp = WhatsAppConfig{
		Timeout: time.Duration(whatsappTimeout) * time.Second,
	}

	if err := config.WhatsApp.validate(); err != nil {
		listErrors = append(listErrors, err)
	}

	if len(listErrors) > 0 {
		return nil, &ConfigError{Message: "Invalid configuration", AppendedErrors: listErrors}
	}

	return config, nil
}
