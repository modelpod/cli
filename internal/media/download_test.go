package media

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Minimal valid 1x1 PNG header + bytes.
var samplePNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89,
}

func TestDownloaderHTTPSAndSniff(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("downloader sent Authorization header")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(samplePNG)
	}))
	defer srv.Close()

	d := NewDownloaderWithClient(srv.Client())
	dir := t.TempDir()

	path, err := d.Save(context.Background(), srv.URL+"/file", dir, "../../job-123", 1)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !strings.HasSuffix(path, ".png") || filepath.Dir(path) != dir {
		t.Fatalf("unexpected path: %s", path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("missing saved file: %v", err)
	}

	// Refuses overwrite without Force.
	if _, err := d.Save(context.Background(), srv.URL+"/file", dir, "../../job-123", 1); err == nil {
		t.Fatal("expected overwrite refusal")
	}

	// Allows overwrite with Force.
	d.Force = true
	if _, err := d.Save(context.Background(), srv.URL+"/file", dir, "../../job-123", 1); err != nil {
		t.Fatalf("Force save: %v", err)
	}

	// Refuses plain HTTP.
	if _, err := d.Save(context.Background(), "http://example.com/a.png", dir, "job", 1); err == nil {
		t.Fatal("expected http refusal")
	}
}
