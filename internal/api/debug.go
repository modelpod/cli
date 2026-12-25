package api

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// DebugLogger writes redacted HTTP diagnostics to stderr when --debug is set.
type DebugLogger struct {
	w       io.Writer
	mu      sync.Mutex
	secrets []string
}

// NewDebugLogger creates a redacted logger writing to w (nil disables logging).
func NewDebugLogger(w io.Writer) *DebugLogger {
	return &DebugLogger{w: w}
}

// AddSecret registers a secret string so it is redacted from every debug line.
func (d *DebugLogger) AddSecret(s string) {
	if d == nil || len(s) < 6 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.secrets = append(d.secrets, s)
}

// Logf emits a redacted debug line.
func (d *DebugLogger) Logf(format string, args ...any) {
	if d == nil || d.w == nil {
		return
	}
	line := fmt.Sprintf(format, args...)
	d.mu.Lock()
	for _, secret := range d.secrets {
		line = strings.ReplaceAll(line, secret, "[REDACTED]")
	}
	d.mu.Unlock()
	fmt.Fprintf(d.w, "[debug] %s\n", line)
}

// LogRequest logs the HTTP method, URL, and sanitized headers.
func (d *DebugLogger) LogRequest(req *http.Request) {
	if d == nil || d.w == nil {
		return
	}
	d.Logf("--> %s %s", req.Method, req.URL.String())
	for k, vals := range req.Header {
		lower := strings.ToLower(k)
		if lower == "authorization" || lower == "x-api-key" || lower == "cookie" {
			d.Logf("    %s: [REDACTED]", k)
			continue
		}
		d.Logf("    %s: %s", k, strings.Join(vals, ", "))
	}
}
