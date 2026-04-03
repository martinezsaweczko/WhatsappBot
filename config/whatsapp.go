package config

import (
	"fmt"
	"time"
)

// WhatsAppConfig holds WhatsApp service configuration
type WhatsAppConfig struct {
	Timeout time.Duration
}

// validate checks if WhatsApp configuration is valid
func (wc *WhatsAppConfig) validate() error {
	if wc.Timeout <= 0 {
		return fmt.Errorf("whatsapp timeout must be greater than 0, got %v", wc.Timeout)
	}
	if wc.Timeout > 5*time.Minute {
		return fmt.Errorf("whatsapp timeout too long (max 5 minutes), got %v", wc.Timeout)
	}
	return nil
}
