package config

import (
	"flag"
)

type Config struct {
	HttpServer ServerConfig
	Log        LogConfig
}

type ConfigError struct {
	Message        string
	AppendedErrors []error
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

	// Flags server
	flag.StringVar(&serverAddress, "http-address", "localhost", "HTTP server address")
	flag.IntVar(&serverPort, "http-port", 8080, "HTTP server port")
	flag.IntVar(&serverTimeout, "http-timeout", 30, "HTTP server timeout in seconds")
	flag.IntVar(&serverReadTimeout, "http-read-timeout", 10, "HTTP server read timeout in seconds")
	flag.IntVar(&serverWriteTimeout, "http-write-timeout", 10, "HTTP server write timeout in seconds")

	// Flags log
	flag.StringVar(&logLevel, "log-level", "info", "Log level (debug, info, warn, error)")
	flag.StringVar(&logFilePath, "log-file-path", "stdout", "Log file path (default is stdout)")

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

	if len(listErrors) > 0 {
		return nil, &ConfigError{Message: "Invalid configuration", AppendedErrors: listErrors}
	}

	return config, nil
}
