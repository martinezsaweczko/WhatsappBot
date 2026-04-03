package repository

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// CircuitBreakerState represents the state of the circuit breaker
type CircuitBreakerState string

const (
	StateClosed   CircuitBreakerState = "closed"    // Normal operation
	StateOpen     CircuitBreakerState = "open"      // Rejecting requests
	StateHalfOpen CircuitBreakerState = "half_open" // Testing recovery
)

// CircuitBreaker implements the circuit breaker pattern for database operations
type CircuitBreaker struct {
	mu                   sync.RWMutex
	state                CircuitBreakerState
	failureCount         int
	lastFailureTime      time.Time
	successCount         int
	failureThreshold     int           // Number of failures to trigger open state
	successThreshold     int           // Number of successes in half-open to close
	timeout              time.Duration // Time to wait before trying half-open
	halfOpenMaxRequests  int           // Max requests allowed in half-open state
	halfOpenRequestCount int           // Current request count in half-open
	logger               *slog.Logger
}

// NewCircuitBreaker creates a new circuit breaker
func NewCircuitBreaker(
	failureThreshold int,
	successThreshold int,
	timeout time.Duration,
	halfOpenMaxRequests int,
	logger *slog.Logger,
) *CircuitBreaker {
	return &CircuitBreaker{
		state:               StateClosed,
		failureThreshold:    failureThreshold,
		successThreshold:    successThreshold,
		timeout:             timeout,
		halfOpenMaxRequests: halfOpenMaxRequests,
		logger:              logger,
	}
}

// Execute wraps an operation with circuit breaker logic
func (cb *CircuitBreaker) Execute(ctx context.Context, operation func() error) error {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	// Check current state
	switch cb.state {
	case StateClosed:
		return cb.executeClosed(ctx, operation)
	case StateOpen:
		return cb.executeOpen(ctx)
	case StateHalfOpen:
		return cb.executeHalfOpen(ctx, operation)
	default:
		return fmt.Errorf("unknown circuit breaker state: %s", cb.state)
	}
}

// executeClosed executes operation in closed state (normal operation)
func (cb *CircuitBreaker) executeClosed(ctx context.Context, operation func() error) error {
	err := operation()

	if err != nil {
		cb.recordFailure()
		// Check if we should open the circuit
		if cb.failureCount >= cb.failureThreshold {
			cb.state = StateOpen
			cb.logger.Warn("Circuit breaker opened: failure threshold reached",
				"state", cb.state,
				"failure_count", cb.failureCount,
				"threshold", cb.failureThreshold,
			)
		}
		return err
	}

	// Reset failure count on success
	cb.failureCount = 0
	return nil
}

// executeOpen rejects requests when circuit is open
func (cb *CircuitBreaker) executeOpen(ctx context.Context) error {
	// Check if we should transition to half-open
	if time.Since(cb.lastFailureTime) >= cb.timeout {
		cb.state = StateHalfOpen
		cb.halfOpenRequestCount = 0
		cb.successCount = 0
		cb.logger.Info("Circuit breaker transitioned to half-open: timeout elapsed",
			"state", cb.state,
			"last_failure_time", cb.lastFailureTime,
			"timeout", cb.timeout,
		)
		// Recursively call to execute in half-open state
		return cb.executeHalfOpen(ctx, nil)
	}

	timeUntilRetry := cb.timeout - time.Since(cb.lastFailureTime)
	return fmt.Errorf("circuit breaker is open (database unavailable), retry in %s", timeUntilRetry)
}

// executeHalfOpen tests if the database has recovered
func (cb *CircuitBreaker) executeHalfOpen(ctx context.Context, operation func() error) error {
	// Limit requests in half-open state
	if cb.halfOpenRequestCount >= cb.halfOpenMaxRequests {
		return fmt.Errorf("circuit breaker half-open: max requests reached, waiting for recovery")
	}

	if operation == nil {
		return fmt.Errorf("circuit breaker half-open: no operation to execute")
	}

	cb.halfOpenRequestCount++
	err := operation()

	if err != nil {
		// Failure in half-open state, go back to open
		cb.recordFailure()
		cb.state = StateOpen
		cb.halfOpenRequestCount = 0
		cb.logger.Warn("Circuit breaker reopened: failure in half-open state",
			"state", cb.state,
			"error", err.Error(),
		)
		return err
	}

	// Success in half-open state
	cb.successCount++
	if cb.successCount >= cb.successThreshold {
		cb.state = StateClosed
		cb.failureCount = 0
		cb.successCount = 0
		cb.halfOpenRequestCount = 0
		cb.logger.Info("Circuit breaker closed: database recovered",
			"state", cb.state,
			"success_count", cb.successCount,
		)
	}

	return nil
}

// recordFailure records a failure and updates timestamp
func (cb *CircuitBreaker) recordFailure() {
	cb.failureCount++
	cb.lastFailureTime = time.Now()
}

// GetState returns the current state of the circuit breaker (thread-safe)
func (cb *CircuitBreaker) GetState() CircuitBreakerState {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// GetMetrics returns current circuit breaker metrics (thread-safe)
func (cb *CircuitBreaker) GetMetrics() map[string]interface{} {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	return map[string]interface{}{
		"state":              cb.state,
		"failure_count":      cb.failureCount,
		"failure_threshold":  cb.failureThreshold,
		"success_count":      cb.successCount,
		"success_threshold":  cb.successThreshold,
		"half_open_requests": cb.halfOpenRequestCount,
		"half_open_max":      cb.halfOpenMaxRequests,
		"last_failure_time":  cb.lastFailureTime,
		"timeout_duration":   cb.timeout,
	}
}

// Reset manually resets the circuit breaker to closed state
func (cb *CircuitBreaker) Reset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.state = StateClosed
	cb.failureCount = 0
	cb.successCount = 0
	cb.halfOpenRequestCount = 0
	cb.logger.Info("Circuit breaker manually reset", "state", cb.state)
}

// String returns the current state as string
func (cb *CircuitBreaker) String() string {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return string(cb.state)
}
