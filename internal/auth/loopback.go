package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// ClientName is registered via RFC 7591 Dynamic Client Registration.
	ClientName = "ModelPod CLI"
	// Scopes requested for OAuth 2.1 login on ModelPod.
	Scopes = "profile email"
	// LoginTimeout bounds how long the loopback listener waits for browser approval.
	LoginTimeout = 5 * time.Minute

	callbackPath = "/callback"
)

// PKCE holds an RFC 7636 S256 verifier/challenge pair.
type PKCE struct {
	Verifier  string
	Challenge string
}

// NewPKCE generates a 32-byte verifier and its S256 challenge.
func NewPKCE() (PKCE, error) {
	verifier, err := randomURLSafe(32)
	if err != nil {
		return PKCE{}, err
	}
	sum := sha256.Sum256([]byte(verifier))
	return PKCE{
		Verifier:  verifier,
		Challenge: base64.RawURLEncoding.EncodeToString(sum[:]),
	}, nil
}

// NewState generates a 32-byte random state parameter.
func NewState() (string, error) { return randomURLSafe(32) }

func randomURLSafe(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("generate random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// StateMatches compares expected and received OAuth state in constant time.
func StateMatches(expected, got string) bool {
	if expected == "" || got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(got)) == 1
}

// MCPResource returns the RFC 8707 resource identifier for the ModelPod MCP endpoint.
func MCPResource(baseURL string) string {
	return strings.TrimRight(baseURL, "/") + "/mcp"
}

// AuthorizeURL builds the OAuth 2.1 PKCE authorization URL.
func AuthorizeURL(baseURL, clientID, redirectURI, state string, pkce PKCE) string {
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {Scopes},
		"state":                 {state},
		"code_challenge":        {pkce.Challenge},
		"code_challenge_method": {"S256"},
		"resource":              {MCPResource(baseURL)},
	}
	return strings.TrimRight(baseURL, "/") + "/oauth/authorize?" + q.Encode()
}

type callbackResult struct {
	code string
	err  error
}

// Listener is a one-shot loopback OAuth callback server bound strictly to 127.0.0.1:0.
type Listener struct {
	ln      net.Listener
	srv     *http.Server
	state   string
	results chan callbackResult
	once    sync.Once
}

// Listen starts a loopback listener on 127.0.0.1 with an OS-assigned port.
func Listen(state string) (*Listener, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("open loopback listener: %w", err)
	}
	l := &Listener{
		ln:      ln,
		state:   state,
		results: make(chan callbackResult, 1),
	}
	mux := http.NewServeMux()
	mux.HandleFunc(callbackPath, l.handle)
	l.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = l.srv.Serve(ln) }()
	return l, nil
}

// RedirectURI returns the exact redirect_uri for DCR, /oauth/authorize, and /oauth/token.
func (l *Listener) RedirectURI() string {
	return fmt.Sprintf("http://127.0.0.1:%d%s", l.ln.Addr().(*net.TCPAddr).Port, callbackPath)
}

// Wait blocks until the browser delivers a callback or ctx expires.
func (l *Listener) Wait(ctx context.Context) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case res := <-l.results:
		return res.code, res.err
	}
}

// Close shuts down the loopback server.
func (l *Listener) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return l.srv.Shutdown(ctx)
}

const (
	callbackOKHTML  = `<!doctype html><meta charset="utf-8"><title>ModelPod CLI</title><body style="font-family:system-ui,sans-serif;max-width:480px;margin:4rem auto;padding:0 1rem"><h1>Signed in to ModelPod CLI</h1><p>You can close this window and return to your terminal.</p></body>`
	callbackErrHTML = `<!doctype html><meta charset="utf-8"><title>ModelPod CLI</title><body style="font-family:system-ui,sans-serif;max-width:480px;margin:4rem auto;padding:0 1rem"><h1>Sign-in did not complete</h1><p>Return to your terminal for details.</p></body>`
)

func (l *Listener) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	if !StateMatches(l.state, q.Get("state")) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, callbackErrHTML)
		return
	}
	if errCode := q.Get("error"); errCode != "" {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, callbackErrHTML)
		l.once.Do(func() {
			l.results <- callbackResult{err: fmt.Errorf("authorization denied: %s", errCode)}
		})
		return
	}
	code := q.Get("code")
	if code == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, callbackErrHTML)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, callbackOKHTML)
	l.once.Do(func() {
		l.results <- callbackResult{code: code}
	})
}

// OAuthClient performs RFC 7591 DCR, token exchange, refresh, and revocation.
type OAuthClient struct {
	BaseURL string
	HTTP    *http.Client
}

func (c *OAuthClient) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// TokenResponse represents the OAuth 2.1 token endpoint payload.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

type oauthErrorResponse struct {
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// RegisterPublicClient registers an ephemeral public PKCE client via POST /oauth/register.
func (c *OAuthClient) RegisterPublicClient(ctx context.Context, redirectURI string) (string, error) {
	body, err := json.Marshal(map[string]any{
		"client_name":                ClientName,
		"redirect_uris":              []string{redirectURI},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"scope":                      Scopes,
		"token_endpoint_auth_method": "none",
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/oauth/register", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("register OAuth client: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", parseOAuthError("register OAuth client", resp.StatusCode, raw)
	}
	var out struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.ClientID == "" {
		return "", errors.New("register OAuth client: server returned empty client_id")
	}
	return out.ClientID, nil
}

// ExchangeCode exchanges an authorization code + PKCE verifier for tokens.
func (c *OAuthClient) ExchangeCode(ctx context.Context, clientID, code, redirectURI, verifier string) (TokenResponse, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
		"resource":      {MCPResource(c.BaseURL)},
	}
	return c.postToken(ctx, form)
}

// Refresh renews an access token using a rotating refresh token.
func (c *OAuthClient) Refresh(ctx context.Context, clientID, refreshToken string) (TokenResponse, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID},
		"refresh_token": {refreshToken},
		"resource":      {MCPResource(c.BaseURL)},
	}
	return c.postToken(ctx, form)
}

func (c *OAuthClient) postToken(ctx context.Context, form url.Values) (TokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return TokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return TokenResponse{}, fmt.Errorf("token request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return TokenResponse{}, parseOAuthError("token exchange", resp.StatusCode, raw)
	}
	var tok TokenResponse
	if err := json.Unmarshal(raw, &tok); err != nil {
		return TokenResponse{}, fmt.Errorf("decode token response: %w", err)
	}
	if tok.AccessToken == "" {
		return TokenResponse{}, errors.New("token response missing access_token")
	}
	return tok, nil
}

// Revoke revokes an access or refresh token on the server.
func (c *OAuthClient) Revoke(ctx context.Context, clientID, token, tokenTypeHint string) error {
	if token == "" {
		return nil
	}
	form := url.Values{
		"token":           {token},
		"token_type_hint": {tokenTypeHint},
	}
	if clientID != "" {
		form.Set("client_id", clientID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/oauth/revoke", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return parseOAuthError("revoke token", resp.StatusCode, raw)
	}
	return nil
}

func parseOAuthError(action string, status int, raw []byte) error {
	var e oauthErrorResponse
	if json.Unmarshal(raw, &e) == nil && e.Error != "" {
		if e.ErrorDescription != "" {
			return fmt.Errorf("%s failed (%d %s): %s", action, status, e.Error, e.ErrorDescription)
		}
		return fmt.Errorf("%s failed (%d %s)", action, status, e.Error)
	}
	return fmt.Errorf("%s failed with HTTP %d", action, status)
}
