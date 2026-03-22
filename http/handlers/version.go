package handlers

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/martinezsaweczko/WhatsappBot/config"
	"github.com/martinezsaweczko/WhatsappBot/model"
	"github.com/martinezsaweczko/WhatsappBot/o11"
)

// Router defines the interface for registering routes

type VersionHandlerConfig struct {
	Log           *slog.Logger
	Observability o11.ObservabilityInst
	Cfg           config.Config
}

type VersionHandler struct {
	log           *slog.Logger
	observability o11.ObservabilityInst
	cfg           config.Config
}

// NewVersionHandler creates a new version handler
func (v *VersionHandlerConfig) NewVersionHandler() *VersionHandler {
	// This is a wrapper to simplify imports in the app package
	versionHandler := &VersionHandler{
		log:           v.Log,
		observability: v.Observability,
		cfg:           v.Cfg,
	}
	return versionHandler
}

// Register the routes for the version handler
func (v *VersionHandler) RegisterRoutes(router Router) {
	// Register the version handler route
	router.HandleFunc("/version", v.getVersion)
}

// Get version information
//
//	@Summary      Get version information
//	@Description  Get version information
//	@Tags         version
//	@Accept       json
//	@Produce      json
//	@Success      200  {object}   model.VersionInfo
//	@Failure      400  {object}  model.HTTPError
//	@Failure      404  {object}  model.HTTPError
//	@Failure      500  {object}  model.HTTPError
//	@Router       /version [get]
func (v *VersionHandler) getVersion(w http.ResponseWriter, r *http.Request) {
	versionInfo := &model.VersionInfo{
		Version:   "test",
		BuildTime: "test",
		AppName:   "test",
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(versionInfo)
}
