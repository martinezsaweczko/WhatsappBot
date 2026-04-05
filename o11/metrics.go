package o11

// MetricsNamespace defines the common namespace for all metrics in the application
const MetricsNamespace = "github.com/martinezsaweczko/WhatsappBot"

// Meter names for different components
const (
	NotificationRepositoryMeter = MetricsNamespace + "/repository/notification"
	WhatsAppServiceMeter        = MetricsNamespace + "/services/whatsapp"
	HealthHandlerMeter          = MetricsNamespace + "/handlers/health"
	VersionHandlerMeter         = MetricsNamespace + "/handlers/version"
	TokenHandlerMeter           = MetricsNamespace + "/handlers/token"
	NotificationHandlerMeter    = MetricsNamespace + "/handlers/notification"
)
