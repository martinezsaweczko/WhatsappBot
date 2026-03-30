package services

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

// WhatsAppService handles WhatsApp message sending
type WhatsAppService struct {
	client *whatsmeow.Client
	log    *slog.Logger
}

// NewWhatsAppService creates a new WhatsApp service
func NewWhatsAppService(log *slog.Logger) *WhatsAppService {
	return &WhatsAppService{
		log: log,
	}
}

// Initialize sets up the WhatsApp client with a store
func (w *WhatsAppService) Initialize(ctx context.Context, storePath string) error {
	// Create a logger adapter for whatsmeow using your slog.Logger
	dbLog := NewSLogAdapter(w.log.WithGroup("whatsapp_db"))
	clientLog := NewSLogAdapter(w.log.WithGroup("whatsapp_client"))

	// Create database store
	container, err := sqlstore.New(ctx, "sqlite3", fmt.Sprintf("file:%s?_foreign_keys=on", storePath), dbLog)
	if err != nil {
		w.log.Error("Failed to create store", "error", err)
		return err
	}

	// Get or create device
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		w.log.Error("Failed to get device", "error", err)
		return err
	}

	// Create WhatsApp client
	client := whatsmeow.NewClient(device, clientLog)
	w.client = client

	// Connect the client
	// if err := w.client.Connect(); err != nil {
	// 	w.log.Error("Failed to connect WhatsApp client", "error", err)
	// 	return err
	// }

	// w.log.Info("WhatsApp client connected successfully")
	return nil
}

// Start client connection and handle events (e.g., QR code for authentication)
func (w *WhatsAppService) Start(ctx context.Context) {

	// Check if device is already logged in
	client := w.GetClient()
	if client.Store.ID == nil {
		w.log.Info("WhatsApp device not logged in, generating QR code for login...")

		// Get QR channel for login
		qrChan, _ := client.GetQRChannel(ctx)
		whatsAppErr := client.Connect()
		if whatsAppErr != nil {
			w.log.Error("Failed to connect WhatsApp client", "error", whatsAppErr)
			w.Disconnect()
			os.Exit(1)
		}

		// Wait for QR code or login completion
		for evt := range qrChan {
			if evt.Event == "code" {
				// Generate and display QR code in terminal
				w.log.Info("QR Code for WhatsApp login generated", "code", evt.Code)
				qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
			} else if evt.Event == "success" {
				w.log.Info("WhatsApp login successful")
				break
			} else {
				w.log.Info("WhatsApp login event", "event", evt.Event)
			}
		}
	} else {
		w.log.Info("WhatsApp device already logged in, connecting...")
		if !client.IsConnected() {
			whatsAppErr := client.Connect()
			if whatsAppErr != nil {
				w.log.Error("Failed to connect WhatsApp client", "error", whatsAppErr)
				w.Disconnect()
				os.Exit(1)
			}
		}
	}
}

// SendMessage sends a message to a WhatsApp number
func (w *WhatsAppService) SendMessage(ctx context.Context, phoneNumber, message string) error {
	if w.client == nil {
		return fmt.Errorf("WhatsApp client not initialized")
	}

	if !w.client.IsConnected() {
		w.log.Error("WhatsApp client is not connected")
		return fmt.Errorf("WhatsApp client is not connected")
	}

	// Convert phone number to JID format (e.g., "1234567890@s.whatsapp.net")
	jid := types.NewJID(phoneNumber, types.DefaultUserServer)

	// Create a text message
	msg := &waE2E.Message{
		Conversation: proto.String(message),
	}

	// Send the message
	response, err := w.client.SendMessage(ctx, jid, msg)
	if err != nil {
		w.log.Error("Failed to send message", "error", err, "jid", jid)
		return fmt.Errorf("failed to send message: %w", err)
	}

	w.log.Info("Message sent successfully", "jid", jid, "message_id", response)
	return nil
}

// Disconnect disconnects the WhatsApp client
func (w *WhatsAppService) Disconnect() error {
	if w.client != nil {
		w.client.Disconnect()
		w.log.Info("WhatsApp client disconnected")
	}
	return nil
}

// IsConnected checks if the WhatsApp client is connected
func (w *WhatsAppService) IsConnected() bool {
	if w.client == nil {
		return false
	}
	return w.client.IsConnected()
}

// GetClient returns the underlying whatsmeow client
func (w *WhatsAppService) GetClient() *whatsmeow.Client {
	return w.client
}

// SLogAdapter adapts slog.Logger to waLog.Logger interface
type SLogAdapter struct {
	log *slog.Logger
}

// NewSLogAdapter creates a new adapter for slog.Logger
func NewSLogAdapter(log *slog.Logger) waLog.Logger {
	return &SLogAdapter{log: log}
}

// Debugf logs a debug message
func (a *SLogAdapter) Debugf(msg string, args ...interface{}) {
	a.log.Debug(fmt.Sprintf(msg, args...))
}

// Infof logs an info message
func (a *SLogAdapter) Infof(msg string, args ...interface{}) {
	a.log.Info(fmt.Sprintf(msg, args...))
}

// Warnf logs a warning message
func (a *SLogAdapter) Warnf(msg string, args ...interface{}) {
	a.log.Warn(fmt.Sprintf(msg, args...))
}

// Errorf logs an error message
func (a *SLogAdapter) Errorf(msg string, args ...interface{}) {
	a.log.Error(fmt.Sprintf(msg, args...))
}

// Sub creates a sub-logger with a prefix
func (a *SLogAdapter) Sub(prefix string) waLog.Logger {
	return NewSLogAdapter(a.log.WithGroup(prefix))
}
