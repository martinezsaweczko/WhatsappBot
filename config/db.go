package config

import (
	"fmt"
	"time"
)

type DatabaseConfig struct {
	Endpoint string
	Port     int
	User     string
	Password string
	Database string
	MaxConn  int
	MinConn  int
	// Retry configuration
	RetryAttempts   int           // Number of retry attempts on failure
	RetryDelay      time.Duration // Initial delay between retries
	RetryMultiplier float64       // Multiplier for exponential backoff (e.g., 2.0 for doubling)
	RetryMaxDelay   time.Duration // Maximum delay between retries
	// Circuit breaker configuration
	CircuitBreakerFailureThreshold int           // Number of failures to open circuit
	CircuitBreakerSuccessThreshold int           // Number of successes to close circuit
	CircuitBreakerTimeout          time.Duration // Time to wait before trying half-open
	CircuitBreakerHalfOpenMax      int           // Max requests allowed in half-open state
}

func (d *DatabaseConfig) validate() error {
	if d.Endpoint == "" {
		return fmt.Errorf("database endpoint cannot be empty")
	}
	if d.Port <= 0 || d.Port > 65535 {
		return fmt.Errorf("database port must be between 1 and 65535")
	}
	if d.User == "" {
		return fmt.Errorf("database user cannot be empty")
	}
	if d.Password == "" {
		return fmt.Errorf("database password cannot be empty")
	}
	if d.Database == "" {
		return fmt.Errorf("database name cannot be empty")
	}
	if d.MaxConn <= 0 {
		return fmt.Errorf("max connections must be greater than 0")
	}
	if d.MinConn < 0 {
		return fmt.Errorf("min connections cannot be negative")
	}
	if d.RetryAttempts < 0 {
		return fmt.Errorf("retry attempts cannot be negative")
	}
	if d.RetryDelay < 0 {
		return fmt.Errorf("retry delay cannot be negative")
	}
	if d.RetryMultiplier < 1.0 {
		return fmt.Errorf("retry multiplier must be >= 1.0")
	}
	if d.RetryMaxDelay < d.RetryDelay {
		return fmt.Errorf("retry max delay must be >= retry delay")
	}
	if d.CircuitBreakerFailureThreshold <= 0 {
		return fmt.Errorf("circuit breaker failure threshold must be > 0")
	}
	if d.CircuitBreakerSuccessThreshold <= 0 {
		return fmt.Errorf("circuit breaker success threshold must be > 0")
	}
	if d.CircuitBreakerTimeout <= 0 {
		return fmt.Errorf("circuit breaker timeout must be > 0")
	}
	if d.CircuitBreakerHalfOpenMax <= 0 {
		return fmt.Errorf("circuit breaker half-open max must be > 0")
	}
	return nil
}

// GetConnectionString returns the MySQL connection string
func (d *DatabaseConfig) GetConnectionString() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true&multiStatements=true",
		d.User, d.Password, d.Endpoint, d.Port, d.Database)
}
