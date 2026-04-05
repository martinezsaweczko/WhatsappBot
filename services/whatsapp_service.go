package services

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/protobuf/proto"

	"github.com/martinezsaweczko/WhatsappBot/config"
	"github.com/martinezsaweczko/WhatsappBot/model"
	"github.com/martinezsaweczko/WhatsappBot/o11"
	"github.com/martinezsaweczko/WhatsappBot/repository"
)

// WhatsAppService handles WhatsApp message sending
type WhatsAppService struct {
	client                   *whatsmeow.Client
	log                      *slog.Logger
	timeout                  time.Duration
	notificationRepository   *repository.NotificationRepository
	observability            *o11.ObservabilityInst
	notificationsSentCounter metric.Int64Counter
	messageDurationHistogram metric.Float64Histogram
}

// WhatsAppServiceConfig holds dependencies for the WhatsApp service
type WhatsAppServiceConfig struct {
	Log            *slog.Logger
	Observability  *o11.ObservabilityInst
	WhatsAppConfig *config.WhatsAppConfig
}

// NewWhatsAppService creates a new WhatsApp service with configuration
func (c *WhatsAppServiceConfig) NewWhatsAppService() (*WhatsAppService, error) {
	c.Log.Info("Creating WhatsApp service with configuration", "timeout_seconds", c.WhatsAppConfig.Timeout.Seconds())

	// Create metrics
	meter := c.Observability.MeterProvider.Meter(o11.WhatsAppServiceMeter)

	notificationsSentCounter, err := meter.Int64Counter(
		"notifications_sent",
		metric.WithDescription("Total number of notifications sent (with status label: OK or KO)"),
	)
	if err != nil {
		c.Log.Error("Failed to create notifications sent counter", "error", err)
		return nil, err
	}

	messageDurationHistogram, err := meter.Float64Histogram(
		"notification_duration_seconds",
		metric.WithDescription("Time taken to send notifications in seconds"),
	)
	if err != nil {
		c.Log.Error("Failed to create notification duration histogram", "error", err)
		return nil, err
	}

	return &WhatsAppService{
		log:                      c.Log,
		timeout:                  c.WhatsAppConfig.Timeout,
		notificationRepository:   nil,
		observability:            c.Observability,
		notificationsSentCounter: notificationsSentCounter,
		messageDurationHistogram: messageDurationHistogram,
	}, nil
}

// WithNotificationRepository sets the notification repository for persisting sent messages
func (w *WhatsAppService) WithNotificationRepository(repo *repository.NotificationRepository) *WhatsAppService {
	w.notificationRepository = repo
	return w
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

	_, span := w.observability.Trace.Tracer("whatsapp_service").Start(ctx, "Initialize")
	defer span.End()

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

// SendMessage sends a message to a WhatsApp number with timeout
func (w *WhatsAppService) SendMessage(ctx context.Context, phoneNumber, message string) error {
	ctx, span := w.observability.Trace.Tracer("whatsapp_service").Start(ctx, "SendMessage")
	defer span.End()

	start := time.Now()

	if w.client == nil {
		w.notificationsSentCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("status", "KO"),
			attribute.String("error_type", "client_not_initialized"),
		))
		span.SetStatus(codes.Error, "WhatsApp client not initialized")
		span.RecordError(fmt.Errorf("WhatsApp client not initialized"))
		return model.NewServiceUnavailableError("WhatsApp client not initialized")
	}

	if !w.client.IsConnected() {
		w.log.Error("WhatsApp client is not connected")
		w.notificationsSentCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("status", "KO"),
			attribute.String("error_type", "client_disconnected"),
		))
		span.SetStatus(codes.Error, "WhatsApp client is not connected")
		span.RecordError(fmt.Errorf("WhatsApp client is not connected"))
		return model.NewDisconnectedError("WhatsApp client is not connected")
	}

	w.log.Info("Sending WhatsApp message", "phone_number", phoneNumber, "message_length", len(message))
	w.log.Info("Timeout for WhatsApp message send", "timeout_seconds", w.timeout.Seconds())
	// Create a context with timeout for the WhatsApp operation
	ctxWithTimeout, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()

	// Convert phone number to JID format (e.g., "1234567890@s.whatsapp.net")
	jid := types.NewJID(phoneNumber, types.DefaultUserServer)

	// Create a text message
	msg := &waE2E.Message{
		Conversation: proto.String(message),
	}

	// Send the message with timeout
	response, err := w.client.SendMessage(ctxWithTimeout, jid, msg)
	if err != nil {
		duration := time.Since(start).Seconds()
		w.messageDurationHistogram.Record(ctx, duration, metric.WithAttributes(
			attribute.String("status", "error"),
		))

		if ctxWithTimeout.Err() == context.DeadlineExceeded {
			w.log.Error("WhatsApp message send timeout", "error", err, "jid", jid, "timeout", w.timeout)
			w.notificationsSentCounter.Add(ctx, 1, metric.WithAttributes(
				attribute.String("status", "KO"),
				attribute.String("error_type", "timeout"),
			))
			span.SetStatus(codes.Error, "WhatsApp message send timeout")
			span.RecordError(err)
			return model.NewTimeoutError(
				fmt.Sprintf("WhatsApp service timeout: operation took longer than %v", w.timeout),
				err,
			)
		}
		w.log.Error("Failed to send message", "error", err, "jid", jid)
		w.notificationsSentCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("status", "KO"),
			attribute.String("error_type", "send_failed"),
		))
		span.SetStatus(codes.Error, "Failed to send WhatsApp message")
		span.RecordError(err)
		return model.NewServiceUnavailableError(fmt.Sprintf("failed to send message: %v", err))
	}

	duration := time.Since(start).Seconds()
	w.messageDurationHistogram.Record(ctx, duration, metric.WithAttributes(
		attribute.String("status", "success"),
	))
	w.notificationsSentCounter.Add(ctx, 1, metric.WithAttributes(
		attribute.String("status", "OK"),
		attribute.String("phone_number", phoneNumber),
	))

	w.log.Info("Message sent successfully", "jid", jid, "message_id", response)

	// Persist notification to repository if available
	if w.notificationRepository != nil {
		_, persistErr := w.notificationRepository.Create(ctx, phoneNumber, message)
		if persistErr != nil {
			// Log the error but don't fail the send operation
			// The message was already sent, we just couldn't persist it
			w.log.Warn("Failed to persist notification to repository",
				"error", persistErr,
				"phone_number", phoneNumber,
				"message_id", response,
			)
			span.SetStatus(codes.Error, "Failed to persist notification to repository")
			span.RecordError(persistErr)

		} else {
			w.log.Debug("Notification persisted to repository",
				"phone_number", phoneNumber,
				"message_id", response,
			)
			span.SetStatus(codes.Ok, "Notification persisted to repository")
			span.RecordError(persistErr)
		}
	}

	span.SetStatus(codes.Ok, "")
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
