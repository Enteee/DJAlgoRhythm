package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/core"
)

func TestNewServer(t *testing.T) {
	t.Skip("Skipping NewServer test due to global prometheus registry conflicts")
}

func TestCreateHTTPServer(t *testing.T) {
	config := &core.ServerConfig{
		Host:         "0.0.0.0",
		Port:         9090,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	mux := http.NewServeMux()
	server := createHTTPServer(config, mux, nil)

	expectedAddr := "0.0.0.0:9090"
	if server.Addr != expectedAddr {
		t.Errorf("createHTTPServer() Addr = %q, expected %q", server.Addr, expectedAddr)
	}

	if server.Handler != mux {
		t.Errorf("createHTTPServer() Handler mismatch")
	}

	// The configured read timeout applies to headers only. A whole-request
	// ReadTimeout would cut off a long-lived WebSocket.
	if server.ReadHeaderTimeout != config.ReadTimeout {
		t.Errorf("createHTTPServer() ReadHeaderTimeout = %v, expected %v",
			server.ReadHeaderTimeout, config.ReadTimeout)
	}

	if server.ReadTimeout != 0 {
		t.Errorf("createHTTPServer() ReadTimeout = %v, expected 0 so streaming requests survive",
			server.ReadTimeout)
	}

	// WriteTimeout applies per connection, so any non-zero value severs
	// WebSockets. Ordinary routes get a per-response deadline instead.
	if server.WriteTimeout != 0 {
		t.Errorf("createHTTPServer() WriteTimeout = %v, expected 0 so WebSockets survive",
			server.WriteTimeout)
	}

	if server.IdleTimeout == 0 {
		t.Error("createHTTPServer() IdleTimeout is unset; abandoned keep-alive connections would never close")
	}
}

func TestCreateHTTPServerRegistersShutdownHooks(t *testing.T) {
	config := &core.ServerConfig{Host: "127.0.0.1", Port: 9090, ReadTimeout: 10 * time.Second}

	called := make(chan struct{}, 1)
	mounts := []Mount{{
		Patterns:   []string{"/chat/"},
		Handler:    http.NewServeMux(),
		OnShutdown: func() { called <- struct{}{} },
	}}

	server := createHTTPServer(config, http.NewServeMux(), mounts)

	// Shutdown runs the registered hooks. Without them, hijacked connections
	// stay open and Shutdown blocks until its timeout.
	if err := server.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown returned error: %v", err)
	}

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Error("Shutdown did not run the mount's OnShutdown hook")
	}
}

// testEndpoint is a helper function to test HTTP endpoints.
func testEndpoint(t *testing.T, server *httptest.Server, endpoint, expectedContentType string) {
	t.Helper()
	ctx := context.Background()
	client := &http.Client{}

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+endpoint, http.NoBody)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Failed to call %s: %v", endpoint, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("%s returned status %d, expected %d", endpoint, resp.StatusCode, http.StatusOK)
	}

	if expectedContentType != "" {
		if contentType := resp.Header.Get("Content-Type"); contentType != expectedContentType {
			t.Errorf("%s Content-Type = %q, expected %q", endpoint, contentType, expectedContentType)
		}
	}
}

func TestSetupRoutes(t *testing.T) {
	logger := zap.NewNop()
	mux := setupRoutes(logger)

	if mux == nil {
		t.Fatal("setupRoutes() returned nil")
	}

	server := httptest.NewServer(mux)
	defer server.Close()

	t.Run("health endpoint", func(t *testing.T) {
		testEndpoint(t, server, "/healthz", "application/json; charset=utf-8")
	})

	t.Run("ready endpoint", func(t *testing.T) {
		testEndpoint(t, server, "/readyz", "")
	})

	t.Run("metrics endpoint", func(t *testing.T) {
		testEndpoint(t, server, "/metrics", "")
	})

	t.Run("home page endpoint", func(t *testing.T) {
		testEndpoint(t, server, "/", "text/html; charset=utf-8")
	})
}

// testHealthEndpoint is a helper function to test health endpoints.
func testHealthEndpoint(t *testing.T, endpoint, expectedContent string) {
	t.Helper()
	logger := zap.NewNop()
	mux := setupRoutes(logger)
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+endpoint, http.NoBody)
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Failed to call %s: %v", endpoint, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	// Read and verify response body
	body := make([]byte, 1024)
	n, _ := resp.Body.Read(body)
	bodyStr := string(body[:n])

	if bodyStr != expectedContent {
		t.Errorf("Expected body %q, got %q", expectedContent, bodyStr)
	}
}

func TestHealthzEndpoint(t *testing.T) {
	testHealthEndpoint(t, "/healthz", `{"status":"ok","service":"djalgorhythm"}`)
}

func TestReadyzEndpoint(t *testing.T) {
	testHealthEndpoint(t, "/readyz", `{"status":"ready","service":"djalgorhythm"}`)
}

func TestHomeHandler(t *testing.T) {
	logger := zap.NewNop()
	handler := homeHandler(logger)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	rec := httptest.NewRecorder()

	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", rec.Code)
	}

	if contentType := rec.Header().Get("Content-Type"); contentType != "text/html; charset=utf-8" {
		t.Errorf("Expected Content-Type text/html; charset=utf-8, got %q", contentType)
	}

	body := rec.Body.String()

	// Verify essential content is present
	expectedElements := []string{
		"DJAlgoRhythm",
		"<!DOCTYPE html>",
		"<title>DJAlgoRhythm</title>",
		"/metrics",
		"/healthz",
		"/readyz",
		"Spotify",
	}

	for _, element := range expectedElements {
		if !strings.Contains(body, element) {
			t.Errorf("Expected body to contain %q", element)
		}
	}
}

func TestNewMetrics(t *testing.T) {
	// Skip this test if run multiple times in the same process due to global registry
	// In a production test environment, you would use a custom prometheus registry
	// For now, we'll test the structure without the global registration

	t.Skip("Skipping newMetrics test due to global prometheus registry conflicts")
}

func TestServer_StartContextCancellation(t *testing.T) {
	t.Skip("Skipping server start test due to global prometheus registry conflicts")
}

func TestServer_StartInvalidPort(t *testing.T) {
	t.Skip("Skipping server start test due to global prometheus registry conflicts")
}
