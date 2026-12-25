// Package auth stores, resolves, and refreshes ModelPod CLI credentials.
//
// Credentials are bound to the normalized base URL that issued them so a token
// stored for app.modelpod.ai is never sent to a different host.
package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/zalando/go-keyring"
)

// EnvAPIKey is the environment variable for API key authentication (mp_key_...).
const EnvAPIKey = "MODELPOD_API_KEY"

// Credential is stored per host: either an OAuth token pair or a personal API key.
type Credential struct {
	APIKey       string    `json:"api_key,omitempty"`
	AccessToken  string    `json:"access_token,omitempty"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	ExpiresAt    time.Time `json:"expires_at,omitzero"`
	ClientID     string    `json:"client_id,omitempty"`
	Resource     string    `json:"resource,omitempty"`
	Scope        string    `json:"scope,omitempty"`
	Email        string    `json:"email,omitempty"`
}

// IsAPIKey reports whether this credential is an API key rather than OAuth tokens.
func (c Credential) IsAPIKey() bool { return c.APIKey != "" }

// Mask returns a redacted form of the secret safe for display.
func (c Credential) Mask() string {
	if c.IsAPIKey() {
		return MaskToken(c.APIKey)
	}
	return MaskToken(c.AccessToken)
}

// MaskToken redacts a secret down to a short prefix and suffix.
func MaskToken(t string) string {
	switch {
	case t == "":
		return "(none)"
	case len(t) < 16:
		return "****"
	default:
		return t[:8] + "..." + t[len(t)-4:]
	}
}

// Store persists credentials in the OS keychain, falling back to a 0600 file.
type Store struct {
	Dir               string
	KeychainAvailable bool
}

const keyringService = "modelpod-cli"

// ErrNoCredential means nothing is stored for a host.
var ErrNoCredential = errors.New("no stored credential for this host")

// NewStore probes the system keychain once and returns a Store.
func NewStore(dir string) *Store {
	return &Store{Dir: dir, KeychainAvailable: keyringAvailable()}
}

func keyringAvailable() bool {
	_, err := keyring.Get("modelpod-cli-availability-probe", "probe")
	return err == nil || errors.Is(err, keyring.ErrNotFound)
}

// Path returns the fallback credentials.json path.
func (s *Store) Path() string {
	return filepath.Join(s.Dir, "credentials.json")
}

// Backend names the active storage backend: "keychain" or "file".
func (s *Store) Backend() string {
	if s.KeychainAvailable {
		return "keychain"
	}
	return "file"
}

// Save stores cred keyed by normalized baseURL.
func (s *Store) Save(baseURL string, cred Credential) error {
	if s.KeychainAvailable {
		data, err := json.Marshal(cred)
		if err != nil {
			return err
		}
		return keyring.Set(keyringService, baseURL, string(data))
	}
	creds, err := s.readAll()
	if err != nil {
		return err
	}
	next := make(map[string]Credential, len(creds)+1)
	for host, c := range creds {
		next[host] = c
	}
	next[baseURL] = cred
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	return atomicWrite0600(s.Path(), data)
}

// Get loads the credential stored for baseURL, or ErrNoCredential.
func (s *Store) Get(baseURL string) (Credential, error) {
	if s.KeychainAvailable {
		raw, err := keyring.Get(keyringService, baseURL)
		if errors.Is(err, keyring.ErrNotFound) {
			return Credential{}, ErrNoCredential
		}
		if err != nil {
			return Credential{}, fmt.Errorf("read keychain: %w", err)
		}
		var cred Credential
		if err := json.Unmarshal([]byte(raw), &cred); err != nil {
			return Credential{}, fmt.Errorf("decode keychain entry: %w", err)
		}
		return cred, nil
	}
	creds, err := s.readAll()
	if err != nil {
		return Credential{}, err
	}
	cred, ok := creds[baseURL]
	if !ok {
		return Credential{}, ErrNoCredential
	}
	return cred, nil
}

// Delete removes the stored credential for baseURL.
func (s *Store) Delete(baseURL string) error {
	if s.KeychainAvailable {
		err := keyring.Delete(keyringService, baseURL)
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		return err
	}
	creds, err := s.readAll()
	if err != nil {
		return err
	}
	if _, ok := creds[baseURL]; !ok {
		return nil
	}
	next := make(map[string]Credential, len(creds))
	for host, c := range creds {
		if host != baseURL {
			next[host] = c
		}
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	return atomicWrite0600(s.Path(), data)
}

func (s *Store) readAll() (map[string]Credential, error) {
	path := s.Path()
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]Credential{}, nil
	}
	if err != nil {
		return nil, err
	}
	if !checkFilePerms(info) {
		return nil, fmt.Errorf("refusing to read %s: it must be a regular file readable only by you (mode 0600, found %s). Run: chmod 600 %s", path, info.Mode(), path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var creds map[string]Credential
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return creds, nil
}

func checkFilePerms(info os.FileInfo) bool {
	if !info.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode().Perm()&0o077 == 0
}

func atomicWrite0600(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".credentials-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
