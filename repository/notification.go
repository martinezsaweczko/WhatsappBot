package repository

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/gofrs/uuid"
	"github.com/martinezsaweczko/WhatsappBot/config"
	"github.com/martinezsaweczko/WhatsappBot/model"
)

// NotificationRepository handles database operations for notifications
type NotificationRepository struct {
	db             *sql.DB
	retryConfig    *RetryConfig
	circuitBreaker *CircuitBreaker
}

// NewNotificationRepository creates a new notification repository
func NewNotificationRepository(db *sql.DB) *NotificationRepository {
	return &NotificationRepository{
		db:          db,
		retryConfig: nil,
	}
}

// NewNotificationRepositoryWithRetry creates a notification repository with retry configuration
func NewNotificationRepositoryWithRetry(db *sql.DB, dbCfg *config.DatabaseConfig, logger *slog.Logger) *NotificationRepository {
	retryConfig := NewRetryConfigFromDBConfig(dbCfg, logger)
	circuitBreaker := NewCircuitBreaker(
		dbCfg.CircuitBreakerFailureThreshold,
		dbCfg.CircuitBreakerSuccessThreshold,
		dbCfg.CircuitBreakerTimeout,
		dbCfg.CircuitBreakerHalfOpenMax,
		logger,
	)
	return &NotificationRepository{
		db:             db,
		retryConfig:    retryConfig,
		circuitBreaker: circuitBreaker,
	}
}

// Create inserts a new notification into the database
func (r *NotificationRepository) Create(ctx context.Context, target string, message string) (*model.Notification, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database connection not initialized")
	}

	// Generate a new UUID for the notification
	id, err := uuid.NewV4()
	if err != nil {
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

	if err != nil {
		return nil, fmt.Errorf("failed to insert notification: %w", err)
	}

	return notification, nil
}

// GetByID retrieves a notification by its ID
func (r *NotificationRepository) GetByID(ctx context.Context, id [16]byte) (*model.Notification, error) {
	if r.db == nil {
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

	if err != nil {
		if err.Error() == "notification not found" {
			return nil, err
		}
		return nil, fmt.Errorf("failed to get notification: %w", err)
	}

	return result.(*model.Notification), nil
}

// ListByTarget retrieves all notifications for a given target
func (r *NotificationRepository) ListByTarget(ctx context.Context, target string) ([]*model.Notification, error) {
	if r.db == nil {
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
