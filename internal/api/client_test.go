package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelpod/cli/internal/auth"
	"github.com/modelpod/cli/internal/exitcode"
)

func TestMCPClientJSONAndSSEAndAutoRefresh(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			_ = json.NewEncoder(w).Encode(auth.TokenResponse{
				AccessToken:  "fresh_tok",
				RefreshToken: "fresh_ref",
				ExpiresIn:    3600,
			})
		case "/api/public/models":
			_ = json.NewEncoder(w).Encode(PublicModelsResponse{
				Source:        "live",
				CreditsPerUSD: 100,
				Products: []PublicModelProduct{
					{ProductID: "nano-banana-3", Category: "image", Name: "Nano Banana 3", FromCredits: 10},
				},
			})
		case "/mcp":
			n := calls.Add(1)
			if n == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.Header.Get("Authorization") != "Bearer fresh_tok" {
				t.Errorf("expected refreshed token, got %q", r.Header.Get("Authorization"))
			}
			if n == 2 {
				// Return Streamable HTTP SSE format.
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = w.Write([]byte("event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"structuredContent\":{\"model\":\"nano-banana-3\",\"estimated_credits\":15,\"estimated_usd\":0.15,\"available_credits\":100,\"can_afford\":true}}}\n\n"))
				return
			}
			// Return tool error (insufficient credits).
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"isError":true,"content":[{"type":"text","text":"Insufficient credits: this task requires 500 credits, and you have 10 credits available."}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	store := &auth.Store{Dir: t.TempDir(), KeychainAvailable: false}
	_ = store.Save(srv.URL, auth.Credential{
		AccessToken:  "stale_tok",
		RefreshToken: "ref_1",
		ClientID:     "mp_cli_1",
		ExpiresAt:    time.Now().Add(10 * time.Minute),
	})
	t.Setenv(auth.EnvAPIKey, "")

	var dbgBuf bytes.Buffer
	dbg := NewDebugLogger(&dbgBuf)
	resolver := &auth.Resolver{
		BaseURL: srv.URL,
		Store:   store,
		OAuth:   &auth.OAuthClient{BaseURL: srv.URL, HTTP: srv.Client()},
	}
	client := NewClient(srv.URL, resolver, dbg)
	client.HTTP = srv.Client()
	client.RetryWait = time.Millisecond

	// 1. Public models (unauthenticated)
	pub, err := client.PublicModels(context.Background(), "en")
	if err != nil || len(pub.Products) != 1 || pub.Products[0].ProductID != "nano-banana-3" {
		t.Fatalf("PublicModels = (%+v, %v)", pub, err)
	}

	// 2. MCP tool call with 401 -> auto refresh -> SSE decode
	est, err := client.EstimateCredits(context.Background(), EstimateCreditsInput{Tool: "create_image", Model: "nano-banana-3"})
	if err != nil || est.EstimatedCredits != 15 || !est.CanAfford {
		t.Fatalf("EstimateCredits = (%+v, %v)", est, err)
	}

	// 3. MCP tool error maps to exitcode.Billing
	_, err = client.CreateVideo(context.Background(), CreateVideoInput{Prompt: "waves"})
	if exitcode.From(err) != exitcode.Billing {
		t.Fatalf("expected Billing exit code, got %d (%v)", exitcode.From(err), err)
	}

	// 4. Debug log must never contain raw tokens.
	if strings.Contains(dbgBuf.String(), "stale_tok") || strings.Contains(dbgBuf.String(), "fresh_tok") {
		t.Fatalf("debug log leaked token: %s", dbgBuf.String())
	}
}
