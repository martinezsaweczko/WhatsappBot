package http_server

import (
	"context"
	"fmt"
	"net"
	"net/http"
)

// Server wraps the standard net/http server implementation
type HTTPServerConfig struct {
	Addr string
    Port int
}

type HTTPServer struct {
    httpServer *http.Server
	listener   net.Listener
}

// New creates a new HTTP server on the specified port
func (h *HTTPServerConfig) New() *HTTPServer {
	addr := fmt.Sprintf("%s:%d", h.Addr, h.Port)

	return &HTTPServer{
		httpServer: &http.Server{
			Addr:    addr,
			Handler: http.NewServeMux(),
		},
	}
}

// Start starts the HTTP server
func (s *HTTPServer) Start() error {
	listener, err := net.Listen("tcp", s.httpServer.Addr)
	if err != nil {
		return err
	}
	s.listener = listener

	go func() {
		if err := s.httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			fmt.Printf("Server error: %v\n", err)
		}
	}()

	fmt.Printf("HTTP server started on %s\n", s.httpServer.Addr)
	return nil
}

// Stop gracefully shuts down the server with context timeout
func (s *HTTPServer) Stop(ctx context.Context) error {
	if s.httpServer != nil {
		return s.httpServer.Shutdown(ctx)
	}
	return nil
}

// RegisterHandler registers an HTTP handler for a path
func (s *HTTPServer) RegisterHandler(path string, handler http.HandlerFunc) {
	if mux, ok := s.httpServer.Handler.(*http.ServeMux); ok {
		mux.HandleFunc(path, handler)
	}
}
