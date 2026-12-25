// Package api talks to ModelPod's Stateless Streamable HTTP MCP server (/mcp)
// and public catalog endpoints (/api/public/*).
package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/modelpod/cli/internal/auth"
	"github.com/modelpod/cli/internal/exitcode"
)

// Version is stamped into the User-Agent header by the CLI entrypoint.
var Version = "dev"

// Client invokes ModelPod's MCP tools and public endpoints.
type Client struct {
	BaseURL   string
	Resolver  *auth.Resolver
	HTTP      *http.Client
	Debug     *DebugLogger
	RetryWait time.Duration

	rpcID atomic.Int64
}

// NewClient constructs a Client for a normalized BaseURL.
// Redirects are disabled so bearer tokens are never forwarded to another host.
func NewClient(baseURL string, resolver *auth.Resolver, debug *DebugLogger) *Client {
	return &Client{
		BaseURL:  strings.TrimRight(baseURL, "/"),
		Resolver: resolver,
		Debug:    debug,
		HTTP: &http.Client{
			Timeout: 90 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{
		Timeout: 90 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (c *Client) retryBackoff(attempt int) time.Duration {
	if c.RetryWait > 0 {
		return c.RetryWait
	}
	return time.Duration(attempt+1) * time.Second
}

// PublicModels calls GET /api/public/models without requiring authentication.
func (c *Client) PublicModels(ctx context.Context, locale string) (PublicModelsResponse, error) {
	u := c.BaseURL + "/api/public/models"
	if locale != "" {
		u += "?locale=" + url.QueryEscape(locale)
	}
	var out PublicModelsResponse
	if err := c.getPublicJSON(ctx, u, &out); err != nil {
		return PublicModelsResponse{}, err
	}
	return out, nil
}

// PublicModelDetail calls GET /api/public/models/:product_id without authentication.
func (c *Client) PublicModelDetail(ctx context.Context, productID, locale string) (PublicModelProduct, error) {
	u := c.BaseURL + "/api/public/models/" + url.PathEscape(productID)
	if locale != "" {
		u += "?locale=" + url.QueryEscape(locale)
	}
	var raw struct {
		Product *PublicModelProduct `json:"product"`
		// Support flat product payload as well.
		PublicModelProduct
	}
	if err := c.getPublicJSON(ctx, u, &raw); err != nil {
		return PublicModelProduct{}, err
	}
	if raw.Product != nil {
		return *raw.Product, nil
	}
	return raw.PublicModelProduct, nil
}

func (c *Client) getPublicJSON(ctx context.Context, targetURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "modelpod-cli/"+Version)
	c.Debug.LogRequest(req)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	c.Debug.Logf("<-- %d (%d bytes)", resp.StatusCode, len(body))
	if resp.StatusCode >= 400 {
		return parseHTTPError(resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// --- Typed wrappers for all 14 MCP tools ---

func (c *Client) CreateImage(ctx context.Context, in CreateImageInput) (AsyncJobCreatedOutput, error) {
	var out AsyncJobCreatedOutput
	err := c.CallTool(ctx, "create_image", in, &out, true)
	return out, err
}

func (c *Client) EditImage(ctx context.Context, in EditImageInput) (AsyncJobCreatedOutput, error) {
	var out AsyncJobCreatedOutput
	err := c.CallTool(ctx, "edit_image", in, &out, true)
	return out, err
}

func (c *Client) CreateVideo(ctx context.Context, in CreateVideoInput) (AsyncJobCreatedOutput, error) {
	var out AsyncJobCreatedOutput
	err := c.CallTool(ctx, "create_video", in, &out, true)
	return out, err
}

func (c *Client) PromoteVideoDraft(ctx context.Context, in PromoteVideoDraftInput) (AsyncJobCreatedOutput, error) {
	var out AsyncJobCreatedOutput
	err := c.CallTool(ctx, "promote_video_draft", in, &out, true)
	return out, err
}

func (c *Client) GenerateVoiceover(ctx context.Context, in GenerateVoiceoverInput) (VoiceoverOutput, error) {
	var out VoiceoverOutput
	err := c.CallTool(ctx, "generate_voiceover", in, &out, true)
	return out, err
}

func (c *Client) CreateAudio(ctx context.Context, in CreateAudioInput) (AsyncJobCreatedOutput, error) {
	var out AsyncJobCreatedOutput
	err := c.CallTool(ctx, "create_audio", in, &out, true)
	return out, err
}

func (c *Client) CreateTalkingAvatar(ctx context.Context, in CreateTalkingAvatarInput) (AsyncJobCreatedOutput, error) {
	var out AsyncJobCreatedOutput
	err := c.CallTool(ctx, "create_talking_avatar", in, &out, true)
	return out, err
}

func (c *Client) EstimateCredits(ctx context.Context, in EstimateCreditsInput) (EstimateCreditsOutput, error) {
	var out EstimateCreditsOutput
	err := c.CallTool(ctx, "estimate_credits", in, &out, false)
	return out, err
}

func (c *Client) CheckJob(ctx context.Context, jobID string) (CheckJobOutput, error) {
	var out CheckJobOutput
	err := c.CallTool(ctx, "check_job", map[string]string{"job_id": jobID}, &out, false)
	return out, err
}

func (c *Client) ListCapabilities(ctx context.Context, category string) (ListCapabilitiesOutput, error) {
	args := map[string]any{}
	if category != "" {
		args["category"] = category
	}
	var out ListCapabilitiesOutput
	err := c.CallTool(ctx, "list_capabilities", args, &out, false)
	return out, err
}

func (c *Client) SearchAssets(ctx context.Context, in SearchAssetsInput) (SearchAssetsOutput, error) {
	var out SearchAssetsOutput
	err := c.CallTool(ctx, "search_assets", in, &out, false)
	return out, err
}

func (c *Client) SaveCharacter(ctx context.Context, in SaveCharacterInput) (CharacterOutput, error) {
	var out CharacterOutput
	err := c.CallTool(ctx, "save_character", in, &out, true)
	return out, err
}

func (c *Client) ListCharacters(ctx context.Context) (ListCharactersOutput, error) {
	var out ListCharactersOutput
	err := c.CallTool(ctx, "list_characters", map[string]any{}, &out, false)
	return out, err
}

func (c *Client) SaveBrandKit(ctx context.Context, in SaveBrandKitInput) (BrandKitOutput, error) {
	var out BrandKitOutput
	err := c.CallTool(ctx, "save_brand_kit", in, &out, true)
	return out, err
}

func (c *Client) GetBrandKit(ctx context.Context, brandKitID string) (BrandKitOutput, error) {
	args := map[string]any{}
	if brandKitID != "" {
		args["brand_kit_id"] = brandKitID
	}
	var out BrandKitOutput
	err := c.CallTool(ctx, "get_brand_kit", args, &out, false)
	return out, err
}

// CallTool invokes a tool on ModelPod's Stateless Streamable HTTP MCP server (/mcp).
// If withIdempotency is true, an Idempotency-Key header is generated once and
// reused across transient retries.
func (c *Client) CallTool(ctx context.Context, toolName string, arguments any, out any, withIdempotency bool) error {
	if c.Resolver == nil {
		return exitcode.New(exitcode.Auth, "not signed in; run `modelpod auth login` or set MODELPOD_API_KEY")
	}
	resolved, err := c.Resolver.Resolve(ctx)
	if err != nil {
		return exitcode.Wrap(exitcode.Auth, fmt.Errorf("not signed in: %w (run `modelpod auth login` or set MODELPOD_API_KEY)", err))
	}
	c.Debug.AddSecret(resolved.Token)

	if arguments == nil {
		arguments = map[string]any{}
	}
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      c.rpcID.Add(1),
		"method":  "tools/call",
		"params": map[string]any{
			"name":      toolName,
			"arguments": arguments,
		},
	}
	reqBody, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	var idempotencyKey string
	if withIdempotency {
		idempotencyKey = uuid.NewString()
	}

	token := resolved.Token
	refreshed := false
	const maxAttempts = 3

	for attempt := 0; attempt < maxAttempts; attempt++ {
		status, contentType, respBody, reqErr := c.postMCP(ctx, reqBody, token, idempotencyKey)
		if reqErr != nil {
			if attempt+1 < maxAttempts && !errors.Is(reqErr, context.Canceled) && !errors.Is(reqErr, context.DeadlineExceeded) {
				if err := sleepCtx(ctx, c.retryBackoff(attempt)); err != nil {
					return err
				}
				continue
			}
			return fmt.Errorf("MCP request failed: %w", reqErr)
		}

		// On HTTP 401, attempt one OAuth token refresh and retry.
		if status == http.StatusUnauthorized && !refreshed {
			refreshed = true
			next, refErr := c.Resolver.ForceRefresh(ctx)
			if refErr == nil {
				token = next.Token
				c.Debug.AddSecret(token)
				continue
			}
			return &Error{
				HTTPStatus: http.StatusUnauthorized,
				Code:       "unauthorized",
				Message:    fmt.Sprintf("authentication rejected: %v", refErr),
				exitCode:   exitcode.Auth,
			}
		}

		// Retry transient 429/502/503 responses.
		if (status == http.StatusTooManyRequests || status == http.StatusBadGateway || status == http.StatusServiceUnavailable) && attempt+1 < maxAttempts {
			if err := sleepCtx(ctx, c.retryBackoff(attempt)); err != nil {
				return err
			}
			continue
		}

		if status >= 400 {
			return parseHTTPError(status, respBody)
		}

		return decodeToolResponse(contentType, respBody, out)
	}
	return exitcode.New(exitcode.General, "MCP request failed after retries")
}

func (c *Client) postMCP(ctx context.Context, reqBody []byte, token, idempotencyKey string) (int, string, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/mcp", bytes.NewReader(reqBody))
	if err != nil {
		return 0, "", nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "modelpod-cli/"+Version)
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	c.Debug.LogRequest(req)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return 0, "", nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return resp.StatusCode, resp.Header.Get("Content-Type"), nil, err
	}
	c.Debug.Logf("<-- %d %s (%d bytes)", resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
	return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  *toolCallResult `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolCallResult struct {
	Content           []toolContent   `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError,omitempty"`
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

func decodeToolResponse(contentType string, body []byte, out any) error {
	jsonPayload, err := extractJSONRPC(contentType, body)
	if err != nil {
		return err
	}
	var env rpcEnvelope
	if err := json.Unmarshal(jsonPayload, &env); err != nil {
		return fmt.Errorf("decode MCP JSON-RPC response: %w", err)
	}
	if env.Error != nil {
		return classifyToolError(env.Error.Message)
	}
	if env.Result == nil {
		return errors.New("MCP response missing result")
	}
	if env.Result.IsError {
		return classifyToolError(joinTextContent(env.Result.Content))
	}
	if out == nil {
		return nil
	}
	if len(env.Result.StructuredContent) > 0 && string(env.Result.StructuredContent) != "null" {
		if err := json.Unmarshal(env.Result.StructuredContent, out); err != nil {
			return fmt.Errorf("decode MCP structuredContent: %w", err)
		}
		return nil
	}
	// Fallback: parse first JSON text content block if structuredContent was omitted.
	if txt := strings.TrimSpace(joinTextContent(env.Result.Content)); txt != "" && (strings.HasPrefix(txt, "{") || strings.HasPrefix(txt, "[")) {
		if err := json.Unmarshal([]byte(txt), out); err == nil {
			return nil
		}
	}
	return errors.New("MCP tool succeeded but returned no structured payload")
}

// extractJSONRPC supports both direct application/json and text/event-stream
// (Streamable HTTP SSE) frames returned by MCP servers.
func extractJSONRPC(contentType string, body []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(body)
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") || bytes.HasPrefix(trimmed, []byte("event:")) || bytes.HasPrefix(trimmed, []byte("data:")) {
		scanner := bufio.NewScanner(bytes.NewReader(body))
		scanner.Buffer(make([]byte, 0, 64*1024), 16<<20)
		var lastData []byte
		var cur []string
		flush := func() {
			if len(cur) > 0 {
				joined := strings.TrimSpace(strings.Join(cur, "\n"))
				if strings.HasPrefix(joined, "{") {
					lastData = []byte(joined)
				}
				cur = nil
			}
		}
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				flush()
				continue
			}
			if strings.HasPrefix(line, "data:") {
				cur = append(cur, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
		flush()
		if len(lastData) == 0 {
			return nil, errors.New("empty SSE stream from MCP server")
		}
		return lastData, nil
	}
	if len(trimmed) == 0 {
		return nil, errors.New("empty response from MCP server")
	}
	return trimmed, nil
}

func joinTextContent(items []toolContent) string {
	var parts []string
	for _, it := range items {
		if it.Text != "" {
			parts = append(parts, it.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func parseHTTPError(status int, body []byte) error {
	var payload struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
		Message          string `json:"message"`
	}
	msg := ""
	if json.Unmarshal(body, &payload) == nil {
		switch {
		case payload.Message != "":
			msg = payload.Message
		case payload.ErrorDescription != "":
			msg = payload.ErrorDescription
		case payload.Error != "":
			msg = payload.Error
		}
	}
	if msg == "" {
		msg = fmt.Sprintf("HTTP %d %s", status, http.StatusText(status))
	}
	return &Error{
		HTTPStatus: status,
		Code:       payload.Error,
		Message:    msg,
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
