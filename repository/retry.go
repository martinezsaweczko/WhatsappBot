package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/martinezsaweczko/WhatsappBot/config"
)

// RetryConfig holds retry configuration for database operations
type RetryConfig struct {
	MaxAttempts  int
	InitialDelay time.Duration
	Multiplier   float64
	MaxDelay     time.Duration
	Logger       *slog.Logger
}

// NewRetryConfigFromDBConfig creates RetryConfig from DatabaseConfig
func NewRetryConfigFromDBConfig(dbCfg *config.DatabaseConfig, logger *slog.Logger) *RetryConfig {
	return &RetryConfig{
		MaxAttempts:  dbCfg.RetryAttempts,
		InitialDelay: dbCfg.RetryDelay,
		Multiplier:   dbCfg.RetryMultiplier,
		MaxDelay:     dbCfg.RetryMaxDelay,
		Logger:       logger,
	}
}

// isRetryableError determines if an error should trigger a retry
// Returns true for transient errors like connection issues, timeouts, and deadlocks
// Returns false for permanent errors like syntax errors, constraint violations, etc.
func isRetryableError(err error) bool {
	if err == nil {
		return false
	}

	// Check for context-related errors (timeouts, cancellations)
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	// Check for MySQL-specific errors
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		// Retryable MySQL error codes:
		// 1205: Lock wait timeout exceeded; try restarting transaction
		// 1213: Deadlock found when trying to get lock; try restarting transaction
		// 2002: Can't connect to MySQL server
		// 2003: Can't connect to MySQL server
		// 2006: MySQL server has gone away
		// 2013: Lost connection to MySQL server during query
		retryableErrorCodes := map[uint16]bool{
			1205: true, // Lock wait timeout
			1213: true, // Deadlock
			2002: true, // Connection error
			2003: true, // Connection error
			2006: true, // Server has gone away
			2013: true, // Lost connection
		}
		return retryableErrorCodes[mysqlErr.Number]
	}

	// Check for driver-level errors
	errorStr := err.Error()

	// Connection errors
	if strings.Contains(errorStr, "connection refused") ||
		strings.Contains(errorStr, "connection reset") ||
		strings.Contains(errorStr, "broken pipe") ||
		strings.Contains(errorStr, "i/o timeout") ||
		strings.Contains(errorStr, "network is unreachable") ||
		strings.Contains(errorStr, "no such host") ||
		strings.Contains(errorStr, "connection timeout") {
		return true
	}

	// Server errors
	if strings.Contains(errorStr, "server has gone away") ||
		strings.Contains(errorStr, "lost connection") ||
		strings.Contains(errorStr, "EOF") {
		return true
	}

	// Non-retryable errors:
	// - Syntax errors
	// - Duplicate key errors (1062)
	// - Foreign key constraint errors (1452, 1451)
	// - Access denied (1045)
	// - Table doesn't exist (1146)
	// - Column doesn't exist (1054)
	nonRetryablePatterns := []string{
		"syntax error",
		"duplicate entry",
		"foreign key constraint",
		"access denied",
		"unknown table",
		"unknown column",
		"cannot add or update",
		"no referenced row",
	}

	lowerError := strings.ToLower(errorStr)
	for _, pattern := range nonRetryablePatterns {
		if strings.Contains(lowerError, pattern) {
			return false
		}
	}

	// For sql.ErrNoRows, don't retry (it's a query result, not an error condition)
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}

	// Unknown errors - don't retry by default for safety
	return false
}

// ExecuteWithRetry executes a function with exponential backoff retry logic
// It only retries on transient errors that are likely to succeed on retry
func ExecuteWithRetry(ctx context.Context, retryConfig *RetryConfig, operation func() error) error {
	if retryConfig == nil {
		// Execute without retry if config is not provided
		return operation()
	}

	var lastErr error
	delay := retryConfig.InitialDelay

	for attempt := 0; attempt <= retryConfig.MaxAttempts; attempt++ {
		// Check context before execution
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("context error: %w", err)
		}

		// Execute the operation
		err := operation()
		if err == nil {
			return nil
		}

		lastErr = err

		// Check if error is retryable
		if attempt < retryConfig.MaxAttempts && isRetryableError(err) {
			retryConfig.Logger.Warn(
				"Retryable database error, will retry",
				"attempt", attempt+1,
				"max_attempts", retryConfig.MaxAttempts,
				"delay_ms", delay.Milliseconds(),
				"error", err.Error(),
			)

			// Wait with exponential backoff
			select {
			case <-time.After(delay):
				// Calculate next delay with exponential backoff
				nextDelay := time.Duration(float64(delay) * retryConfig.Multiplier)
				if nextDelay > retryConfig.MaxDelay {
					nextDelay = retryConfig.MaxDelay
				}
				delay = nextDelay
			case <-ctx.Done():
				return fmt.Errorf("context cancelled during retry: %w", ctx.Err())
			}
		} else {
			// Error is not retryable or we're on the last attempt
			if attempt < retryConfig.MaxAttempts {
				retryConfig.Logger.Debug(
					"Non-retryable database error, not retrying",
					"attempt", attempt+1,
					"error", err.Error(),
				)
			}
			return err
		}
	}

	return lastErr
}

// ExecuteQueryWithRetry executes a query function with retry logic
// The operation function should return results and error
func ExecuteQueryWithRetry(ctx context.Context, retryConfig *RetryConfig, operation func() (interface{}, error)) (interface{}, error) {
	if retryConfig == nil {
		// Execute without retry if config is not provided
		return operation()
	}

	var lastErr error
	delay := retryConfig.InitialDelay

	for attempt := 0; attempt <= retryConfig.MaxAttempts; attempt++ {
		// Check context before execution
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("context error: %w", err)
		}

		// Execute the operation
		result, err := operation()
		if err == nil {
			return result, nil
		}

		lastErr = err

		// Check if error is retryable
		if attempt < retryConfig.MaxAttempts && isRetryableError(err) {
			retryConfig.Logger.Warn(
				"Retryable database error, will retry",
				"attempt", attempt+1,
				"max_attempts", retryConfig.MaxAttempts,
				"delay_ms", delay.Milliseconds(),
				"error", err.Error(),
			)

			// Wait with exponential backoff
			select {
			case <-time.After(delay):
				// Calculate next delay with exponential backoff
				nextDelay := time.Duration(math.Ceil(float64(delay) * retryConfig.Multiplier))
				if nextDelay > retryConfig.MaxDelay {
					nextDelay = retryConfig.MaxDelay
				}
				delay = nextDelay
			case <-ctx.Done():
				return nil, fmt.Errorf("context cancelled during retry: %w", ctx.Err())
			}
		} else {
			// Error is not retryable or we're on the last attempt
			if attempt < retryConfig.MaxAttempts {
				retryConfig.Logger.Debug(
					"Non-retryable database error, not retrying",
					"attempt", attempt+1,
					"error", err.Error(),
				)
			}
			return result, err
		}
	}

	return nil, lastErr
}
