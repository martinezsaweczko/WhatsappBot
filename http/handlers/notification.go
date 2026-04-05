package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/martinezsaweczko/WhatsappBot/config"
	"github.com/martinezsaweczko/WhatsappBot/http/middleware"
	"github.com/martinezsaweczko/WhatsappBot/model"
	"github.com/martinezsaweczko/WhatsappBot/o11"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
)

// Create Whatsapp Interface.
type WhatsappInterface interface {
	IsConnected() bool
	SendMessage(ctx context.Context, number string, message string) error
}

// NotificationHandlerConfig holds dependencies for the notification handler
type NotificationHandlerConfig struct {
	Log             *slog.Logger
	Observability   *o11.ObservabilityInst
	Cfg             *config.Config
	WhatsAppService WhatsappInterface
	BasePath        string
}

// NotificationHandler handles WhatsApp notification requests
type NotificationHandler struct {
	log             *slog.Logger
	observability   *o11.ObservabilityInst
	cfg             *config.Config
	whatsAppService WhatsappInterface
	handlerCalls    metric.Int64Counter
	basePath        string
}

// NewNotificationHandler creates a new notification handler
func (c *NotificationHandlerConfig) NewNotificationHandler() (*NotificationHandler, error) {
	handlerCalls, err := c.Observability.MeterProvider.Meter(o11.NotificationHandlerMeter).Int64Counter("notification_handler_calls", metric.WithDescription("Number of calls to the notification handler"))
	if err != nil {
		c.Log.Error("Failed to create notification handler counter", "error", err)
		return nil, err
	}

	return &NotificationHandler{
		log:             c.Log,
		observability:   c.Observability,
		cfg:             c.Cfg,
		whatsAppService: c.WhatsAppService,
		handlerCalls:    handlerCalls,
		basePath:        c.BasePath,
	}, nil
}

// RegisterRoutes registers the notification handler route
func (n *NotificationHandler) RegisterRoutes(router Router, middlewares ...middleware.Middleware) {
	path := fmt.Sprintf("%s/notification", n.basePath)
	if len(middlewares) > 0 {
		router.HandleFuncWithMiddleware("POST "+path, n.sendNotification, middlewares...)
	} else {
		router.HandleFunc("POST "+path, n.sendNotification)
	}
}

// Send WhatsApp notification
//
//	@Summary      Send WhatsApp notification
//	@Description  Send a WhatsApp message to a specified number
//	@Tags         notifications
//	@Accept       json
//	@Produce      json
//	@Param        request body model.NotificationRequest true "Notification request with number and message"
//	@Success      200  {object}  model.NotificationResponse
//	@Failure      400  {object}  model.ErrorResponse
//	@Failure      500  {object}  model.ErrorResponse
//	@Router       /notification [post]
func (n *NotificationHandler) sendNotification(w http.ResponseWriter, r *http.Request) {

	ctx, span := n.observability.Trace.Tracer("notification_handler").Start(r.Context(), "sendNotificationHandler")
	defer span.End()

	// Parse the request body
	var req model.NotificationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		n.log.Warn("Failed to decode notification request", "error", err.Error())
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(model.ErrorResponse{Error: "invalid request body"})
		n.handlerCalls.Add(ctx, 1,
			metric.WithAttributes(attribute.String("method", r.Method)),
			metric.WithAttributes(attribute.Int("http_code", http.StatusBadRequest)),
			metric.WithAttributes(attribute.String("path", fmt.Sprintf("%s/notification", n.basePath))),
		)
		span.SetStatus(codes.Error, "Failed to decode request body")
		span.RecordError(err)
		return
	}

	// Validate request
	if req.Number == "" || req.Message == "" {
		n.log.Warn("Missing required fields in notification request")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(model.ErrorResponse{Error: "number and message are required"})
		n.handlerCalls.Add(ctx, 1,
			metric.WithAttributes(attribute.String("method", r.Method)),
			metric.WithAttributes(attribute.Int("http_code", http.StatusBadRequest)),
			metric.WithAttributes(attribute.String("path", fmt.Sprintf("%s/notification", n.basePath))),
		)
		span.SetStatus(codes.Error, "Missing required fields in notification request")
		span.RecordError(fmt.Errorf("number and message are required"))
		return
	}

	// Validate request fields using the model's Validate method
	if err := req.Validate(); err != nil {

		n.log.Warn("Validation failed for notification request", "error", err.Error())
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(model.ErrorResponse{Error: err.Error()})
		n.handlerCalls.Add(ctx, 1,
			metric.WithAttributes(attribute.String("method", r.Method)),
			metric.WithAttributes(attribute.Int("http_code", http.StatusBadRequest)),
			metric.WithAttributes(attribute.String("path", fmt.Sprintf("%s/notification", n.basePath))),
		)
		span.SetStatus(codes.Error, "Validation failed for notification request")
		span.RecordError(err)
		return
	}

	// Check if WhatsApp service is initialized and connected
	if !n.whatsAppService.IsConnected() {
		n.log.Error("WhatsApp service is not connected")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(model.NotificationResponse{
			Status:  "error",
			Message: "WhatsApp service not available",
			Error:   "WhatsApp client is not connected",
		})
		n.handlerCalls.Add(ctx, 1,
			metric.WithAttributes(attribute.String("method", r.Method)),
			metric.WithAttributes(attribute.Int("http_code", http.StatusServiceUnavailable)),
			metric.WithAttributes(attribute.String("path", fmt.Sprintf("%s/notification", n.basePath))),
		)
		span.SetStatus(codes.Error, "WhatsApp service is not connected")
		span.RecordError(fmt.Errorf("WhatsApp client is not connected"))

		return
	}

	// Send the message
	err := n.whatsAppService.SendMessage(ctx, req.Number, req.Message)
	if err != nil {
		// Check if error is a NotificationError and get appropriate HTTP status code
		var httpStatusCode int
		var errorMessage string

		if notifErr, ok := model.AsType[*model.NotificationError](err); ok {
			httpStatusCode = notifErr.GetHTTPStatusCode()
			errorMessage = notifErr.Message
			n.log.Error("Notification error occurred",
				"error_type", notifErr.Type,
				"error_message", notifErr.Message,
				"cause", notifErr.Cause,
				"number", req.Number,
				"http_code", httpStatusCode,
			)
			span.SetStatus(codes.Error, "Notification error occurred")
			span.RecordError(notifErr)
		} else {
			httpStatusCode = http.StatusInternalServerError
			errorMessage = "An unexpected error occurred"
			n.log.Error("Failed to send WhatsApp message", "error", err, "number", req.Number)
			span.SetStatus(codes.Error, "Failed to send WhatsApp message")
			span.RecordError(err)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(httpStatusCode)
		json.NewEncoder(w).Encode(model.NotificationResponse{
			Status:  "error",
			Message: "Failed to send message",
			Error:   errorMessage,
		})
		n.handlerCalls.Add(ctx, 1,
			metric.WithAttributes(attribute.String("method", r.Method)),
			metric.WithAttributes(attribute.Int("http_code", httpStatusCode)),
			metric.WithAttributes(attribute.String("path", fmt.Sprintf("%s/notification", n.basePath))),
		)
		return
	}

	// Success response
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(model.NotificationResponse{
		Status:  "success",
		Message: "Notification sent successfully",
	})

	span.SetStatus(codes.Ok, "")

	n.handlerCalls.Add(ctx, 1,
		metric.WithAttributes(attribute.String("method", r.Method)),
		metric.WithAttributes(attribute.Int("http_code", http.StatusOK)),
		metric.WithAttributes(attribute.String("path", fmt.Sprintf("%s/notification", n.basePath))),
	)
}
