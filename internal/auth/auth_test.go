package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestStoreFileFallbackAndPerms(t *testing.T) {
	dir := t.TempDir()
	s := &Store{Dir: dir, KeychainAvailable: false}

	cred := Credential{APIKey: "mp_key_1234567890abcdef"}
	if err := s.Save("https://app.modelpod.ai", cred); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := s.Get("https://app.modelpod.ai")
	if err != nil || got.APIKey != cred.APIKey {
		t.Fatalf("Get = (%+v, %v)", got, err)
	}
	// Host isolation: another host must not see the credential.
	if _, err := s.Get("https://evil.example.com"); err != ErrNoCredential {
		t.Fatalf("expected ErrNoCredential for other host, got %v", err)
	}

	if runtime.GOOS != "windows" {
		if err := os.Chmod(s.Path(), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Get("https://app.modelpod.ai"); err == nil {
			t.Fatal("expected refusal for 0644 credentials.json")
		}
		_ = os.Chmod(s.Path(), 0o600)

		// Symlink must be refused.
		link := filepath.Join(dir, "real.json")
		_ = os.Rename(s.Path(), link)
		_ = os.Symlink(link, s.Path())
		if _, err := s.Get("https://app.modelpod.ai"); err == nil {
			t.Fatal("expected refusal for symlink credentials.json")
		}
		_ = os.Remove(s.Path())
		_ = os.Rename(link, s.Path())
	}

	if err := s.Delete("https://app.modelpod.ai"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("https://app.modelpod.ai"); err != ErrNoCredential {
		t.Fatalf("expected ErrNoCredential after delete, got %v", err)
	}
}

func TestLoopbackDCRAndRefresh(t *testing.T) {
	pkce, err := NewPKCE()
	if err != nil || pkce.Verifier == "" || pkce.Challenge == "" {
		t.Fatalf("NewPKCE: %v", err)
	}
	state, err := NewState()
	if err != nil {
		t.Fatal(err)
	}
	ln, err := Listen(state)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	// Wrong state is ignored; valid state delivers code.
	resp, err := http.Get(ln.RedirectURI() + "?state=wrong&code=bad")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	resp, err = http.Get(ln.RedirectURI() + "?state=" + state + "&code=good_code")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	code, err := ln.Wait(context.Background())
	if err != nil || code != "good_code" {
		t.Fatalf("Wait = (%q, %v)", code, err)
	}

	// Mock OAuth server for DCR + token + refresh.
	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/register":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"client_id": "mp_cli_test123"})
		case "/oauth/token":
			_ = r.ParseForm()
			if r.FormValue("grant_type") == "refresh_token" {
				_ = json.NewEncoder(w).Encode(TokenResponse{
					AccessToken:  "new_access_token",
					RefreshToken: "new_refresh_token",
					ExpiresIn:    3600,
				})
				return
			}
			if !strings.HasSuffix(r.FormValue("resource"), "/mcp") {
				t.Errorf("missing /mcp resource param: %q", r.FormValue("resource"))
			}
			_ = json.NewEncoder(w).Encode(TokenResponse{
				AccessToken:  "access_1",
				RefreshToken: "refresh_1",
				ExpiresIn:    3600,
			})
		case "/oauth/revoke":
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer oauthSrv.Close()

	oc := &OAuthClient{BaseURL: oauthSrv.URL, HTTP: oauthSrv.Client()}
	cid, err := oc.RegisterPublicClient(context.Background(), ln.RedirectURI())
	if err != nil || cid != "mp_cli_test123" {
		t.Fatalf("RegisterPublicClient = (%q, %v)", cid, err)
	}
	tok, err := oc.ExchangeCode(context.Background(), cid, "good_code", ln.RedirectURI(), pkce.Verifier)
	if err != nil || tok.AccessToken != "access_1" {
		t.Fatalf("ExchangeCode = (%+v, %v)", tok, err)
	}

	// Resolver auto-refreshes expired token.
	store := &Store{Dir: t.TempDir(), KeychainAvailable: false}
	_ = store.Save(oauthSrv.URL, Credential{
		AccessToken:  "expired_token",
		RefreshToken: "refresh_1",
		ClientID:     cid,
		ExpiresAt:    time.Now().Add(-5 * time.Minute),
	})
	t.Setenv(EnvAPIKey, "")
	res := &Resolver{BaseURL: oauthSrv.URL, Store: store, OAuth: oc}
	resolved, err := res.Resolve(context.Background())
	if err != nil || resolved.Token != "new_access_token" {
		t.Fatalf("Resolve refresh = (%+v, %v)", resolved, err)
	}
	if err := oc.Revoke(context.Background(), cid, "new_refresh_token", "refresh_token"); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
}
