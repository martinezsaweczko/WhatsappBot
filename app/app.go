package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/martinezsaweczko/WhatsappBot/config"
)

// Server defines the interface for any HTTP server implementation
// This interface is defined in the consumer (app) package
type Server interface {
	Start() error
	Stop(ctx context.Context) error
}

type App struct {
	ctx    context.Context
	config config.Config
	server Server
}

func NewApp(cfg config.Config) *App {
	return &App{
		config: cfg,
		ctx:    context.Background(),
	}
}

func (app *App) WithServer(server Server) *App {
	app.server = server
	return app
}

func (app *App) Run() error {
	// Start the server
	if err := app.server.Start(); err != nil {
		return err
	}

	// Setup signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Wait for signal
	sig := <-sigChan
	fmt.Printf("Received signal: %v\n", sig)

	// Create a context with timeout for graceful shutdown
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Gracefully shut down the server
	if err := app.server.Stop(shutdownCtx); err != nil {
		fmt.Printf("Error during shutdown: %v\n", err)
	} else {
		fmt.Println("Server shut down gracefully")
	}
	return nil
}
