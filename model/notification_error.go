package model

import (
	"errors"
	"fmt"
	"net/http"
)

// ErrorType represents the type of notification error
type ErrorType string

const (
	TimeoutError            ErrorType = "timeout"
	DisconnectedError       ErrorType = "whatsapp_disconnected"
	DatabaseError           ErrorType = "database_error"
	UnknownError            ErrorType = "unknown"
	InvalidInputError       ErrorType = "invalid_input"
	ServiceUnavailableError ErrorType = "service_unavailable"
)

// NotificationError represents a domain-level notification error
type NotificationError struct {
	Type    ErrorType
	Message string
	Cause   error
}

// Error implements the error interface
func (ne *NotificationError) Error() string {
	if ne.Cause != nil {
		return fmt.Sprintf("%s: %s (caused by: %v)", ne.Type, ne.Message, ne.Cause)
	}
	return fmt.Sprintf("%s: %s", ne.Type, ne.Message)
}

// GetHTTPStatusCode returns the appropriate HTTP status code for the error type
func (ne *NotificationError) GetHTTPStatusCode() int {
	switch ne.Type {
	case TimeoutError:
		return http.StatusGatewayTimeout // 504
	case DisconnectedError, ServiceUnavailableError:
		return http.StatusServiceUnavailable // 503
	case DatabaseError:
		return http.StatusServiceUnavailable // 503
	case InvalidInputError:
		return http.StatusBadRequest // 400
	default:
		return http.StatusInternalServerError // 500
	}
}

// AsType attempts to convert an error to the specified error type using generic type parameters
// Returns the converted error and a boolean indicating success
// Example: if notifErr, ok := AsType[*NotificationError](err); ok { ... }
func AsType[E error](err error) (E, bool) {
	var target E
	ok := errors.As(err, &target)
	return target, ok
}

// IsNotificationError checks if an error is a NotificationError
// Deprecated: Use AsType[*NotificationError](err) instead
func IsNotificationError(err error) (*NotificationError, bool) {
	return AsType[*NotificationError](err)
}

// NewTimeoutError creates a new timeout error
func NewTimeoutError(message string, cause error) *NotificationError {
	return &NotificationError{
		Type:    TimeoutError,
		Message: message,
		Cause:   cause,
	}
}

// NewDisconnectedError creates a new disconnected error
func NewDisconnectedError(message string) *NotificationError {
	return &NotificationError{
		Type:    DisconnectedError,
		Message: message,
		Cause:   nil,
	}
}

// NewDatabaseError creates a new database error
func NewDatabaseError(message string, cause error) *NotificationError {
	return &NotificationError{
		Type:    DatabaseError,
		Message: message,
		Cause:   cause,
	}
}

// NewServiceUnavailableError creates a new service unavailable error
func NewServiceUnavailableError(message string) *NotificationError {
	return &NotificationError{
		Type:    ServiceUnavailableError,
		Message: message,
		Cause:   nil,
	}
}
