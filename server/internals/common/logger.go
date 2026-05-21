package common

import (
	"fmt"
	"net/http"
	"time"
)

// ResponseWriter wrapper to capture the status code sent to the client
type loggingResponseWriter struct {
	http.ResponseWriter
	statusCode int
}

func NewLoggingResponseWriter(w http.ResponseWriter) *loggingResponseWriter {
	return &loggingResponseWriter{w, http.StatusOK}
}

func (lrw *loggingResponseWriter) WriteHeader(code int) {
	lrw.statusCode = code
	lrw.ResponseWriter.WriteHeader(code)
}

// RequestLogger is a middleware that logs every incoming HTTP request and outgoing response
func RequestLogger(port string, nodeName string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		lrw := NewLoggingResponseWriter(w)

		// Process request
		next.ServeHTTP(lrw, r)

		duration := time.Since(start)

		// Format output log containing port, node, method, path, remote address, status, and duration
		fmt.Printf("[%s:%s] %s %s from %s | Status: %d | Duration: %v\n",
			nodeName,
			port,
			r.Method,
			r.URL.String(),
			r.RemoteAddr,
			lrw.statusCode,
			duration,
		)
	})
}
