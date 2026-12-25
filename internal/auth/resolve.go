package auth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Source names where the active credential came from.
type Source string

const (
	SourceEnv    Source = "env"
	SourceAPIKey Source = "stored_api_key"
	SourceOAuth  Source = "oauth"
	SourceNone   Source = "none"
	refreshSkew         = 60 * time.Second
)

// Resolved is the active credential ready for use on a request.
type Resolved struct {
	Token      string
	Source     Source
	Credential Credential
}

// Resolver looks up credentials for a single normalized base URL and refreshes
// expired OAuth access tokens automatically.
type Resolver struct {
	BaseURL string
	Store   *Store
	OAuth   *OAuthClient
	Now     func() time.Time
}

func (r *Resolver) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// Resolve returns the active bearer token for BaseURL.
// MODELPOD_API_KEY always takes precedence over stored credentials.
func (r *Resolver) Resolve(ctx context.Context) (Resolved, error) {
	if envKey := strings.TrimSpace(os.Getenv(EnvAPIKey)); envKey != "" {
		return Resolved{
			Token:      envKey,
			Source:     SourceEnv,
			Credential: Credential{APIKey: envKey},
		}, nil
	}
	if r.Store == nil {
		return Resolved{}, ErrNoCredential
	}
	cred, err := r.Store.Get(r.BaseURL)
	if err != nil {
		return Resolved{}, err
	}
	if cred.IsAPIKey() {
		return Resolved{Token: cred.APIKey, Source: SourceAPIKey, Credential: cred}, nil
	}
	if cred.AccessToken != "" && (cred.ExpiresAt.IsZero() || r.now().Add(refreshSkew).Before(cred.ExpiresAt)) {
		return Resolved{Token: cred.AccessToken, Source: SourceOAuth, Credential: cred}, nil
	}
	return r.ForceRefresh(ctx)
}

// ForceRefresh refreshes the stored OAuth credential if a refresh token exists.
func (r *Resolver) ForceRefresh(ctx context.Context) (Resolved, error) {
	if strings.TrimSpace(os.Getenv(EnvAPIKey)) != "" {
		return Resolved{}, errors.New("API key from MODELPOD_API_KEY was rejected")
	}
	if r.Store == nil {
		return Resolved{}, ErrNoCredential
	}
	cred, err := r.Store.Get(r.BaseURL)
	if err != nil {
		return Resolved{}, err
	}
	if cred.IsAPIKey() {
		return Resolved{}, errors.New("stored API key was rejected; run `modelpod auth login --with-api-key` to update it")
	}
	if cred.RefreshToken == "" || r.OAuth == nil {
		return Resolved{}, errors.New("session expired; run `modelpod auth login`")
	}
	tok, err := r.OAuth.Refresh(ctx, cred.ClientID, cred.RefreshToken)
	if err != nil {
		return Resolved{}, fmt.Errorf("refresh session: %w (run `modelpod auth login`)", err)
	}
	next := cred
	next.AccessToken = tok.AccessToken
	if tok.RefreshToken != "" {
		next.RefreshToken = tok.RefreshToken
	}
	if tok.TokenType != "" {
		next.TokenType = tok.TokenType
	}
	if tok.Scope != "" {
		next.Scope = tok.Scope
	}
	if tok.ExpiresIn > 0 {
		next.ExpiresAt = r.now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	}
	if err := r.Store.Save(r.BaseURL, next); err != nil {
		return Resolved{}, fmt.Errorf("save refreshed token: %w", err)
	}
	return Resolved{Token: next.AccessToken, Source: SourceOAuth, Credential: next}, nil
}
