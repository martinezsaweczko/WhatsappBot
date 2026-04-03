package model

import (
	"fmt"
	"time"
)

// NotificationRequest represents a WhatsApp notification request
type NotificationRequest struct {
	Number  string `json:"number" binding:"required"`
	Message string `json:"message" binding:"required"`
}

// NotificationResponse represents the response from sending a notification
type NotificationResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
}

// Notification represents a stored notification in the database
type Notification struct {
	ID        [16]byte  `db:"id"`
	Target    string    `db:"target"`
	Message   string    `db:"message"`
	CreatedAt time.Time `db:"created_at"`
}

func (n *NotificationRequest) Validate() error {
	// Chek if number is not null and is a valid phone number format (basic check)
	if n.Number == "" {
		return fmt.Errorf("number is required")
	}
	// Format must be digits only and between 10 to 15 characters (basic international format check)
	if len(n.Number) < 10 || len(n.Number) > 15 {
		return fmt.Errorf("number must be between 10 and 15 digits")
	}
	// Not starting with 00 neither + (basic check for international format)
	if n.Number[0] == '0' && n.Number[1] == '0' {
		return fmt.Errorf("number should not start with 00, use international format without leading zeros")
	}
	if n.Number[0] == '+' {
		return fmt.Errorf("number should not start with +, use international format without leading zeros")
	}

	if n.Message == "" {
		return fmt.Errorf("message is required")
	}
	return nil
}
