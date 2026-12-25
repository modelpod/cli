// Package media downloads generated media results safely without sending
// user credentials to object storage hosts.
package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gabriel-vasile/mimetype"
)

// DefaultMaxDownloadBytes bounds a single downloaded result.
const DefaultMaxDownloadBytes int64 = 2 << 30 // 2 GiB

// DownloadTimeout bounds one result download.
const DownloadTimeout = 15 * time.Minute

const (
	mb           = 1 << 20
	sniffBytes   = 3072
	maxRedirects = 5
)

var allowedExtensions = map[string]string{
	"image/png":       "png",
	"image/jpeg":      "jpg",
	"image/webp":      "webp",
	"image/gif":       "gif",
	"audio/mpeg":      "mp3",
	"audio/wav":       "wav",
	"audio/x-wav":     "wav",
	"audio/mp4":       "m4a",
	"audio/x-m4a":     "m4a",
	"video/mp4":       "mp4",
	"video/webm":      "webm",
	"video/quicktime": "mov",
}

// Downloader saves generated results to disk using a separate HTTP client that
// never attaches an Authorization header.
type Downloader struct {
	client   *http.Client
	MaxBytes int64
	Force    bool
}

// NewDownloader returns a Downloader with safe defaults.
func NewDownloader() *Downloader {
	return NewDownloaderWithClient(&http.Client{})
}

// NewDownloaderWithClient wraps base (tests pass a TLS test client). The
// redirect policy is always replaced with the https-only one.
func NewDownloaderWithClient(base *http.Client) *Downloader {
	c := *base
	c.Jar = nil
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" {
			return fmt.Errorf("refusing redirect to non-https URL")
		}
		return nil
	}
	return &Downloader{client: &c, MaxBytes: DefaultMaxDownloadBytes}
}

// Save downloads rawURL into dir as "<prefix>-<index>.<ext>" and returns the
// final file path. The filename is generated locally so the remote server
// cannot choose a path, and the extension comes from sniffing content bytes.
func (d *Downloader) Save(ctx context.Context, rawURL, dir, prefix string, index int) (string, error) {
	resp, err := d.open(ctx, rawURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".modelpod-*.part")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	done := false
	defer func() {
		tmp.Close()
		if !done {
			os.Remove(tmpName)
		}
	}()

	header := make([]byte, sniffBytes)
	n, err := io.ReadFull(resp.Body, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("download failed: %w", err)
	}
	header = header[:n]

	final := filepath.Join(dir, fmt.Sprintf("%s-%d.%s", safeName(prefix), index, resultExt(header)))
	release, err := d.reserve(final)
	if err != nil {
		return "", err
	}
	defer func() {
		if !done {
			release()
		}
	}()

	if err := d.writeBody(tmp, header, resp.Body); err != nil {
		return "", err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, final); err != nil {
		return "", err
	}
	done = true
	return final, nil
}

func (d *Downloader) open(ctx context.Context, rawURL string) (*http.Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid result URL")
	}
	if u.Scheme != "https" {
		return nil, fmt.Errorf("refusing to download over %q: only https result URLs are fetched", u.Scheme)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download failed: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > d.MaxBytes {
		resp.Body.Close()
		return nil, fmt.Errorf("result is larger than the %d MB download limit", d.MaxBytes/mb)
	}
	return resp, nil
}

func (d *Downloader) reserve(final string) (func(), error) {
	if d.Force {
		return func() {}, nil
	}
	placeholder, err := os.OpenFile(final, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("%s already exists (use --force to overwrite)", final)
		}
		return nil, err
	}
	placeholder.Close()
	return func() { os.Remove(final) }, nil
}

func (d *Downloader) writeBody(tmp *os.File, header []byte, body io.Reader) error {
	if _, err := tmp.Write(header); err != nil {
		return err
	}
	written, err := io.Copy(tmp, io.LimitReader(body, d.MaxBytes-int64(len(header))+1))
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	if int64(len(header))+written > d.MaxBytes {
		return fmt.Errorf("result is larger than the %d MB download limit", d.MaxBytes/mb)
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	return tmp.Close()
}

func resultExt(header []byte) string {
	mt := mimetype.Detect(header)
	if ext, ok := allowedExtensions[mt.String()]; ok {
		return ext
	}
	return "bin"
}

func safeName(id string) string {
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
		if b.Len() >= 80 {
			break
		}
	}
	name := strings.TrimLeft(b.String(), "-")
	if name == "" {
		return "asset"
	}
	return name
}
