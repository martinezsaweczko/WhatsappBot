package repository

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/gofrs/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"

	"github.com/martinezsaweczko/WhatsappBot/config"
	"github.com/martinezsaweczko/WhatsappBot/model"
	"github.com/martinezsaweczko/WhatsappBot/o11"
)

// NotificationRepository handles database operations for notifications
type NotificationRepository struct {
	db                *sql.DB
	retryConfig       *RetryConfig
	circuitBreaker    *CircuitBreaker
	log               *slog.Logger
	observability     *o11.ObservabilityInst
	queriesCounter    metric.Int64Counter
	errorsCounter     metric.Int64Counter
	durationHistogram metric.Float64Histogram
}

// NotificationRepositoryConfig holds dependencies for the notification repository
type NotificationRepositoryConfig struct {
	DB            *sql.DB
	Log           *slog.Logger
	Observability *o11.ObservabilityInst
	DBConfig      *config.DatabaseConfig
}

// NewNotificationRepository creates a new notification repository with observability
func (c *NotificationRepositoryConfig) NewNotificationRepository() (*NotificationRepository, error) {
	if c.DBConfig == nil {
		// Fallback to basic repository without retry and circuit breaker
		return &NotificationRepository{
			db:             c.DB,
			retryConfig:    nil,
			circuitBreaker: nil,
			log:            c.Log,
			observability:  c.Observability,
		}, nil
	}

	// Create metrics
	meter := c.Observability.MeterProvider.Meter(o11.NotificationRepositoryMeter)

	queriesCounter, err := meter.Int64Counter(
		"notification_queries",
		metric.WithDescription("Total number of notification queries executed"),
	)
	if err != nil {
		c.Log.Error("Failed to create queries counter", "error", err)
		return nil, err
	}

	errorsCounter, err := meter.Int64Counter(
		"notification_query_errors",
		metric.WithDescription("Total number of notification query errors"),
	)
	if err != nil {
		c.Log.Error("Failed to create errors counter", "error", err)
		return nil, err
	}

	durationHistogram, err := meter.Float64Histogram(
		"notification_query_duration_seconds",
		metric.WithDescription("Time taken to execute notification queries in seconds"),
	)
	if err != nil {
		c.Log.Error("Failed to create duration histogram", "error", err)
		return nil, err
	}

	retryConfig := NewRetryConfigFromDBConfig(c.DBConfig, c.Log)
	circuitBreaker := NewCircuitBreaker(
		c.DBConfig.CircuitBreakerFailureThreshold,
		c.DBConfig.CircuitBreakerSuccessThreshold,
		c.DBConfig.CircuitBreakerTimeout,
		c.DBConfig.CircuitBreakerHalfOpenMax,
		c.Log,
	)

	return &NotificationRepository{
		db:                c.DB,
		retryConfig:       retryConfig,
		circuitBreaker:    circuitBreaker,
		log:               c.Log,
		observability:     c.Observability,
		queriesCounter:    queriesCounter,
		errorsCounter:     errorsCounter,
		durationHistogram: durationHistogram,
	}, nil
}

// NewNotificationRepository creates a new notification repository (deprecated, use config pattern)
func NewNotificationRepository(db *sql.DB) *NotificationRepository {
	return &NotificationRepository{
		db:          db,
		retryConfig: nil,
	}
}

// Create inserts a new notification into the database
func (r *NotificationRepository) Create(ctx context.Context, target string, message string) (*model.Notification, error) {
	ctx, span := r.observability.Trace.Tracer("notification_repository").Start(ctx, "Create")
	defer span.End()

	start := time.Now()

	if r.db == nil {
		r.errorsCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "create"),
			attribute.String("error_type", "db_not_initialized"),
		))
		span.SetStatus(codes.Error, "Database connection not initialized")
		span.RecordError(fmt.Errorf("database connection not initialized"))

		return nil, fmt.Errorf("database connection not initialized")
	}

	// Generate a new UUID for the notification
	id, err := uuid.NewV4()
	if err != nil {
		r.errorsCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "create"),
			attribute.String("error_type", "uuid_generation"),
		))
		span.SetStatus(codes.Error, "Failed to generate UUID")
		span.RecordError(fmt.Errorf("failed to generate UUID: %w", err))
		return nil, fmt.Errorf("failed to generate UUID: %w", err)
	}

	notification := &model.Notification{
		ID:      [16]byte(id.Bytes()),
		Target:  target,
		Message: message,
	}

	query := `
		INSERT INTO notifications (id, target, message)
		VALUES (?, ?, ?)
	`

	// Execute with circuit breaker and retry
	err = r.circuitBreaker.Execute(ctx, func() error {
		if r.retryConfig != nil {
			return ExecuteWithRetry(ctx, r.retryConfig, func() error {
				_, execErr := r.db.ExecContext(ctx, query, notification.ID[:], target, message)
				return execErr
			})
		}
		_, execErr := r.db.ExecContext(ctx, query, notification.ID[:], target, message)
		return execErr
	})

	duration := time.Since(start).Seconds()
	if err != nil {
		r.errorsCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "create"),
			attribute.String("error_type", "insert_failed"),
		))
		r.durationHistogram.Record(ctx, duration, metric.WithAttributes(
			attribute.String("operation", "create"),
			attribute.String("status", "error"),
		))
		span.SetStatus(codes.Error, "Failed to insert notification")
		span.RecordError(fmt.Errorf("failed to insert notification: %w", err))
		return nil, fmt.Errorf("failed to insert notification: %w", err)
	}

	r.queriesCounter.Add(ctx, 1, metric.WithAttributes(
		attribute.String("operation", "create"),
		attribute.String("status", "success"),
	))
	r.durationHistogram.Record(ctx, duration, metric.WithAttributes(
		attribute.String("operation", "create"),
		attribute.String("status", "success"),
	))

	span.SetStatus(codes.Ok, "")
	return notification, nil
}

// GetByID retrieves a notification by its ID
func (r *NotificationRepository) GetByID(ctx context.Context, id [16]byte) (*model.Notification, error) {
	_, span := r.observability.Trace.Tracer("notification_repository").Start(ctx, "GetByID")
	defer span.End()

	start := time.Now()

	if r.db == nil {
		r.errorsCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "get_by_id"),
			attribute.String("error_type", "db_not_initialized"),
		))
		span.SetStatus(codes.Error, "Database connection not initialized")
		span.RecordError(fmt.Errorf("database connection not initialized"))
		return nil, fmt.Errorf("database connection not initialized")
	}

	query := `
		SELECT id, target, message, created_at
		FROM notifications
		WHERE id = ?
	`

	var result interface{}
	var err error

	// Execute with circuit breaker and retry
	err = r.circuitBreaker.Execute(ctx, func() error {
		var cbErr error
		if r.retryConfig != nil {
			result, cbErr = ExecuteQueryWithRetry(ctx, r.retryConfig, func() (interface{}, error) {
				notification := &model.Notification{}
				scanErr := r.db.QueryRowContext(ctx, query, id[:]).Scan(
					&notification.ID,
					&notification.Target,
					&notification.Message,
					&notification.CreatedAt,
				)
				if scanErr != nil {
					if scanErr == sql.ErrNoRows {
						return nil, fmt.Errorf("notification not found")
					}
					return nil, scanErr
				}
				return notification, nil
			})
		} else {
			notification := &model.Notification{}
			cbErr = r.db.QueryRowContext(ctx, query, id[:]).Scan(
				&notification.ID,
				&notification.Target,
				&notification.Message,
				&notification.CreatedAt,
			)
			if cbErr != nil {
				if cbErr == sql.ErrNoRows {
					return fmt.Errorf("notification not found")
				}
				return cbErr
			}
			result = notification
		}
		return cbErr
	})

	duration := time.Since(start).Seconds()
	if err != nil {
		r.errorsCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "get_by_id"),
			attribute.String("error_type", "query_failed"),
		))
		r.durationHistogram.Record(ctx, duration, metric.WithAttributes(
			attribute.String("operation", "get_by_id"),
			attribute.String("status", "error"),
		))
		if err.Error() == "notification not found" {
			return nil, err
		}
		return nil, fmt.Errorf("failed to get notification: %w", err)
	}

	r.queriesCounter.Add(ctx, 1, metric.WithAttributes(
		attribute.String("operation", "get_by_id"),
		attribute.String("status", "success"),
	))
	r.durationHistogram.Record(ctx, duration, metric.WithAttributes(
		attribute.String("operation", "get_by_id"),
		attribute.String("status", "success"),
	))

	return result.(*model.Notification), nil
}

// ListByTarget retrieves all notifications for a given target
func (r *NotificationRepository) ListByTarget(ctx context.Context, target string) ([]*model.Notification, error) {
	if r.db == nil {
		_, span := r.observability.Trace.Tracer("notification_repository").Start(ctx, "ListByTarget")
		defer span.End()
		span.SetStatus(codes.Error, "Database connection not initialized")
		span.RecordError(fmt.Errorf("database connection not initialized"))
		return nil, fmt.Errorf("database connection not initialized")
	}

	query := `
		SELECT id, target, message, created_at
		FROM notifications
		WHERE target = ?
		ORDER BY created_at DESC
	`

	var result interface{}
	var err error

	// Execute with circuit breaker and retry
	err = r.circuitBreaker.Execute(ctx, func() error {
		var cbErr error
		if r.retryConfig != nil {
			result, cbErr = ExecuteQueryWithRetry(ctx, r.retryConfig, func() (interface{}, error) {
				rows, queryErr := r.db.QueryContext(ctx, query, target)
				if queryErr != nil {
					return nil, queryErr
				}
				defer rows.Close()

				var notifications []*model.Notification
				for rows.Next() {
					notification := &model.Notification{}
					scanErr := rows.Scan(
						&notification.ID,
						&notification.Target,
						&notification.Message,
						&notification.CreatedAt,
					)
					if scanErr != nil {
						return nil, scanErr
					}
					notifications = append(notifications, notification)
				}

				if rowErr := rows.Err(); rowErr != nil {
					return nil, rowErr
				}

				return notifications, nil
			})
		} else {
			rows, queryErr := r.db.QueryContext(ctx, query, target)
			if queryErr != nil {
				return queryErr
			}
			defer rows.Close()

			var notifications []*model.Notification
			for rows.Next() {
				notification := &model.Notification{}
				scanErr := rows.Scan(
					&notification.ID,
					&notification.Target,
					&notification.Message,
					&notification.CreatedAt,
				)
				if scanErr != nil {
					return scanErr
				}
				notifications = append(notifications, notification)
			}

			if rowErr := rows.Err(); rowErr != nil {
				return rowErr
			}

			result = notifications
		}
		return cbErr
	})

	if err != nil {
		return nil, fmt.Errorf("failed to list notifications: %w", err)
	}

	return result.([]*model.Notification), nil
}

// Delete removes a notification from the database
func (r *NotificationRepository) Delete(ctx context.Context, id [16]byte) error {
	if r.db == nil {
		return fmt.Errorf("database connection not initialized")
	}

	query := `DELETE FROM notifications WHERE id = ?`

	// Execute with circuit breaker and retry
	err := r.circuitBreaker.Execute(ctx, func() error {
		if r.retryConfig != nil {
			return ExecuteWithRetry(ctx, r.retryConfig, func() error {
				result, execErr := r.db.ExecContext(ctx, query, id[:])
				if execErr != nil {
					return execErr
				}

				rowsAffected, rowErr := result.RowsAffected()
				if rowErr != nil {
					return rowErr
				}

				if rowsAffected == 0 {
					return fmt.Errorf("notification not found")
				}

				return nil
			})
		}

		result, execErr := r.db.ExecContext(ctx, query, id[:])
		if execErr != nil {
			return execErr
		}

		rowsAffected, rowErr := result.RowsAffected()
		if rowErr != nil {
			return rowErr
		}

		if rowsAffected == 0 {
			return fmt.Errorf("notification not found")
		}

		return nil
	})

	return err
}

// Count returns the total number of notifications
func (r *NotificationRepository) Count(ctx context.Context) (int64, error) {
	if r.db == nil {
		return 0, fmt.Errorf("database connection not initialized")
	}

	query := `SELECT COUNT(*) FROM notifications`

	var result interface{}
	var err error

	// Execute with circuit breaker and retry
	err = r.circuitBreaker.Execute(ctx, func() error {
		var cbErr error
		if r.retryConfig != nil {
			result, cbErr = ExecuteQueryWithRetry(ctx, r.retryConfig, func() (interface{}, error) {
				var count int64
				scanErr := r.db.QueryRowContext(ctx, query).Scan(&count)
				if scanErr != nil {
					return nil, scanErr
				}
				return count, nil
			})
		} else {
			var count int64
			cbErr = r.db.QueryRowContext(ctx, query).Scan(&count)
			if cbErr != nil {
				return cbErr
			}
			result = count
		}
		return cbErr
	})

	if err != nil {
		return 0, fmt.Errorf("failed to count notifications: %w", err)
	}

	return result.(int64), nil
}

// GetCircuitBreakerState returns the current circuit breaker state
func (r *NotificationRepository) GetCircuitBreakerState() CircuitBreakerState {
	return r.circuitBreaker.GetState()
}

// GetCircuitBreakerMetrics returns circuit breaker metrics
func (r *NotificationRepository) GetCircuitBreakerMetrics() map[string]interface{} {
	return r.circuitBreaker.GetMetrics()
}

// ResetCircuitBreaker manually resets the circuit breaker to closed state
func (r *NotificationRepository) ResetCircuitBreaker() {
	r.circuitBreaker.Reset()
}
