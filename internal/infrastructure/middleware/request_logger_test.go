// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package middleware

import (
	stdlog "log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/linuxfoundation/lfx-v2-project-service/internal/infrastructure/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequestLoggerMiddleware(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		path           string
		expectedStatus int
		userAgent      string
		remoteAddr     string
	}{
		{
			name:           "logs GET request correctly",
			method:         "GET",
			path:           "/projects",
			expectedStatus: http.StatusOK,
			userAgent:      "test-agent",
			remoteAddr:     "127.0.0.1:12345",
		},
		{
			name:           "logs POST request correctly",
			method:         "POST",
			path:           "/projects",
			expectedStatus: http.StatusCreated,
			userAgent:      "curl/7.68.0",
			remoteAddr:     "192.168.1.1:54321",
		},
		{
			name:           "logs error status correctly",
			method:         "GET",
			path:           "/nonexistent",
			expectedStatus: http.StatusNotFound,
			userAgent:      "Mozilla/5.0",
			remoteAddr:     "10.0.0.1:8080",
		},
	}

	assertion := assert.New(t)

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Create a test handler that returns the expected status
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Simulate some processing time
				time.Sleep(10 * time.Millisecond)
				w.WriteHeader(tc.expectedStatus)
				w.Write([]byte("test response")) //nolint:errcheck
			})

			// Wrap with RequestLoggerMiddleware
			middleware := RequestLoggerMiddleware()
			wrappedHandler := middleware(handler)

			// Create request
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
			req.Header.Set("User-Agent", tc.userAgent)
			req.RemoteAddr = tc.remoteAddr

			rec := httptest.NewRecorder()

			// Record start time
			start := time.Now()
			wrappedHandler.ServeHTTP(rec, req)
			duration := time.Since(start)

			// Verify response
			assertion.Equal(tc.expectedStatus, rec.Code)
			assertion.Equal("test response", rec.Body.String())

			// Verify duration is reasonable (should be at least 10ms due to sleep)
			assertion.GreaterOrEqual(duration, 10*time.Millisecond)
		})
	}

	t.Run("logs the Host header as request_host", func(t *testing.T) {
		f, err := os.CreateTemp(t.TempDir(), "logs-*.jsonl")
		require.NoError(t, err)

		origStdout, origLogger := os.Stdout, slog.Default()
		origLogWriter, origFlags := stdlog.Writer(), stdlog.Flags()
		t.Cleanup(func() {
			os.Stdout = origStdout
			slog.SetDefault(origLogger)
			// SetDefault does not undo its redirect of the standard logger.
			stdlog.SetOutput(origLogWriter)
			stdlog.SetFlags(origFlags)
			_ = f.Close()
		})
		t.Setenv("LOG_LEVEL", "info")
		os.Stdout = f
		log.InitStructureLogConfig() // handler binds to the swapped os.Stdout
		os.Stdout = origStdout

		handler := RequestLoggerMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/projects", nil))

		out, err := os.ReadFile(f.Name())
		require.NoError(t, err)

		assert.Equal(t, 2, strings.Count(string(out), `"request_host":"example.com"`), "request and response lines carry the Host header")
		assert.NotContains(t, string(out), `"host":`, `"host" is reserved by Datadog for the machine that emitted the line`)
	})
}

func TestResponseWriterWrapper(t *testing.T) {
	assertion := assert.New(t)

	// Create a mock response writer
	rec := httptest.NewRecorder()

	// Wrap it with our responseWriter
	rw := &responseWriter{ResponseWriter: rec, statusCode: http.StatusOK}

	// Test WriteHeader
	rw.WriteHeader(http.StatusNotFound)
	assertion.Equal(http.StatusNotFound, rw.statusCode)
	assertion.Equal(http.StatusNotFound, rec.Code)

	// Test Write
	content := []byte("test content")
	n, err := rw.Write(content)
	assertion.NoError(err)
	assertion.Equal(len(content), n)
	assertion.Equal(content, rec.Body.Bytes())
}
