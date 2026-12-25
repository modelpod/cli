package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelpod/cli/internal/api"
	"github.com/modelpod/cli/internal/auth"
	"github.com/modelpod/cli/internal/config"
	"github.com/modelpod/cli/internal/exitcode"
)

var testPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89,
}

func newTestHarness(t *testing.T, mcpHandler func(tool string, args map[string]any) (any, bool)) (*App, *bytes.Buffer, *bytes.Buffer, string) {
	t.Helper()
	var dlSrv *httptest.Server
	dlSrv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("download leaked Authorization header")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(testPNG)
	}))
	t.Cleanup(dlSrv.Close)

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/public/models":
			_ = json.NewEncoder(w).Encode(api.PublicModelsResponse{
				Source:        "live",
				CreditsPerUSD: 100,
				Products: []api.PublicModelProduct{
					{ProductID: "nano-banana-3", Category: "image", Name: "Nano Banana 3", FromCredits: 10, MCPTool: "create_image"},
					{ProductID: "kling-4.5-preview", Category: "video", Name: "Kling 4.5", FromCredits: 40, SupportsDraft: true, MCPTool: "create_video"},
				},
			})
		case "/mcp":
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			var req struct {
				ID     any `json:"id"`
				Params struct {
					Name      string         `json:"name"`
					Arguments map[string]any `json:"arguments"`
				} `json:"params"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			payload, isErr := mcpHandler(req.Params.Name, req.Params.Arguments)
			w.Header().Set("Content-Type", "application/json")
			if isErr {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"isError": true,
						"content": []map[string]any{{"type": "text", "text": payload}},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"structuredContent": payload,
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(apiSrv.Close)

	cfgDir := t.TempDir()
	t.Setenv(config.EnvConfigDir, cfgDir)
	t.Setenv(EnvBaseURL, apiSrv.URL)
	t.Setenv(auth.EnvAPIKey, "mp_key_test_1234567890abcdef")

	var outBuf, errBuf bytes.Buffer
	nonInteractive := false
	app := &App{
		In:             strings.NewReader(""),
		Out:            &outBuf,
		Err:            &errBuf,
		Build:          BuildInfo{Version: "0.1.0-test", Commit: "abc", Date: "2026-12-25"},
		HTTPClient:     apiSrv.Client(),
		DownloadClient: dlSrv.Client(),
		PollInterval:   time.Millisecond,
		RetryWait:      time.Millisecond,
		Interactive:    &nonInteractive,
		NewStore: func(dir string) *auth.Store {
			return &auth.Store{Dir: dir, KeychainAvailable: false}
		},
	}
	return app, &outBuf, &errBuf, dlSrv.URL + "/asset.png"
}

func TestEndToEndImageAndSpendGuard(t *testing.T) {
	var createdCalls atomic.Int32
	var assetURL string
	app, out, errBuf, dlURL := newTestHarness(t, func(tool string, args map[string]any) (any, bool) {
		switch tool {
		case "estimate_credits":
			if args["tool"] == "create_video" {
				return api.EstimateCreditsOutput{
					Model:            "seedance-2.6",
					Category:         "video",
					EstimatedCredits: 250,
					EstimatedUSD:     2.50,
					AvailableCredits: 500,
					CanAfford:        true,
				}, false
			}
			return api.EstimateCreditsOutput{
				Model:            "nano-banana-3",
				Category:         "image",
				EstimatedCredits: 15,
				EstimatedUSD:     0.15,
				AvailableCredits: 500,
				CanAfford:        true,
			}, false
		case "create_image":
			createdCalls.Add(1)
			return api.AsyncJobCreatedOutput{JobID: "job_img_1", Status: "queued", Model: "nano-banana-3", CreditsCharged: 15}, false
		case "create_video":
			createdCalls.Add(1)
			return api.AsyncJobCreatedOutput{JobID: "job_vid_1", Status: "queued", Model: "seedance-2.6", CreditsCharged: 250}, false
		case "check_job":
			return api.CheckJobOutput{
				JobID:          args["job_id"].(string),
				Status:         "completed",
				Model:          "nano-banana-3",
				CreditsCharged: 15,
				Assets:         []api.AssetSummary{{AssetID: "ast_1", Type: "image", URL: assetURL}},
			}, false
		default:
			return "unknown tool", true
		}
	})
	assetURL = dlURL

	// 1. Image under threshold (15 <= 100) proceeds and downloads PNG.
	outDir := t.TempDir()
	code := app.Run(context.Background(), []string{"image", "matte espresso icon", "--transparent", "-o", outDir, "--json"})
	if code != exitcode.OK {
		t.Fatalf("image exit=%d, stderr=%s", code, errBuf.String())
	}
	var imgRes api.CheckJobOutput
	if err := json.Unmarshal(out.Bytes(), &imgRes); err != nil {
		t.Fatalf("decode json: %v (%s)", err, out.String())
	}
	if len(imgRes.Assets) != 1 || filepath.Dir(imgRes.Assets[0].Path) != outDir {
		t.Fatalf("expected downloaded file in %s, got %+v", outDir, imgRes.Assets)
	}
	if _, err := os.Stat(imgRes.Assets[0].Path); err != nil {
		t.Fatalf("downloaded file missing: %v", err)
	}

	// 2. Non-interactive video above threshold (250 > 100) MUST refuse with exit 6 and NOT call create_video.
	out.Reset()
	errBuf.Reset()
	before := createdCalls.Load()
	code = app.Run(context.Background(), []string{"video", "ocean waves at sunset", "--json"})
	if code != exitcode.Billing {
		t.Fatalf("expected Billing (6) for unapproved spend, got %d (stderr=%s)", code, errBuf.String())
	}
	if createdCalls.Load() != before {
		t.Fatal("spending guard failed: create_video was called despite refusal")
	}
	if out.Len() != 0 {
		t.Fatalf("stdout must stay empty on error, got %q", out.String())
	}

	// 3. --max-credits 200 refuses 250-credit estimate even with --yes.
	out.Reset()
	errBuf.Reset()
	code = app.Run(context.Background(), []string{"video", "ocean waves", "--max-credits", "200", "--yes"})
	if code != exitcode.Billing {
		t.Fatalf("expected Billing (6) over --max-credits, got %d", code)
	}

	// 4. --max-cost 3.00 (=300 credits) allows 250-credit video with --no-wait.
	out.Reset()
	errBuf.Reset()
	code = app.Run(context.Background(), []string{"video", "ocean waves", "--max-cost", "3.00", "--no-wait", "--json"})
	if code != exitcode.OK {
		t.Fatalf("expected OK under --max-cost, got %d (stderr=%s)", code, errBuf.String())
	}
}

func TestMemoryCatalogAuthAndConfigCommands(t *testing.T) {
	app, out, errBuf, _ := newTestHarness(t, func(tool string, args map[string]any) (any, bool) {
		switch tool {
		case "list_characters":
			return api.ListCharactersOutput{
				UsedSlots: 1, MaxSlots: 5,
				Characters: []api.CharacterOutput{{CharacterID: "chr_1", Name: "Milo", DefaultVoice: "nova"}},
			}, false
		case "get_brand_kit":
			return api.BrandKitOutput{BrandKitID: "bk_1", Name: "ModelPod", IsDefault: true}, false
		case "search_assets":
			return api.SearchAssetsOutput{Total: 1, Assets: []api.AssetRecordOutput{{AssetID: "ast_9", Type: "image", Title: "Coffee"}}}, false
		default:
			return "unexpected tool " + tool, true
		}
	})

	for _, args := range [][]string{
		{"models", "list", "--category", "video", "--json"},
		{"characters", "list", "--json"},
		{"brand-kit", "get", "--json"},
		{"assets", "search", "coffee", "--json"},
		{"config", "set", "spend.confirm_above_credits", "200"},
		{"config", "get", "spend.confirm_above_credits"},
		{"auth", "status", "--json"},
		{"version", "--json"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := app.Run(context.Background(), args); code != exitcode.OK {
			t.Fatalf("args %v failed: exit=%d stderr=%s", args, code, errBuf.String())
		}
	}

	// Secret must not be echoed on unknown command.
	out.Reset()
	errBuf.Reset()
	secret := "mp_key_supersecret_do_not_echo"
	if code := app.Run(context.Background(), []string{secret}); code != exitcode.Usage {
		t.Fatalf("expected Usage (2), got %d", code)
	}
	if strings.Contains(errBuf.String(), secret) {
		t.Fatalf("error echoed secret: %s", errBuf.String())
	}
}

func TestStudioAudioCommandAndLayeredOutput(t *testing.T) {
	var capturedCreateArgs map[string]any
	var assetURL string
	app, out, errBuf, dlURL := newTestHarness(t, func(tool string, args map[string]any) (any, bool) {
		switch tool {
		case "estimate_credits":
			return api.EstimateCreditsOutput{
				Model:            "seed-audio-1.5-separation",
				Category:         "audio_generation",
				EstimatedCredits: 15,
				EstimatedUSD:     0.15,
				AvailableCredits: 500,
				CanAfford:        true,
			}, false
		case "create_audio":
			capturedCreateArgs = args
			return api.AsyncJobCreatedOutput{
				JobID:          "job_aud_cli_1",
				Status:         "processing",
				Model:          "seed-audio-1.5-separation",
				CreditsCharged: 15,
			}, false
		case "check_job":
			return api.CheckJobOutput{
				JobID:          "job_aud_cli_1",
				ToolName:       "create_audio",
				Model:          "seed-audio-1.5-separation",
				Status:         "completed",
				CreditsCharged: 15,
				Assets: []api.AssetSummary{
					{AssetID: "ast_s1", Type: "audio", Layer: "speaker", URL: assetURL},
					{AssetID: "ast_s2", Type: "audio", Layer: "sfx", URL: assetURL},
					{AssetID: "ast_s3", Type: "audio", Layer: "bgm", URL: assetURL},
				},
			}, false
		default:
			return "unexpected tool " + tool, true
		}
	})
	assetURL = dlURL

	// 1. separation 自动推断与三轨输出展示
	code := app.Run(context.Background(), []string{
		"audio", "--audio-asset-id", "ast_mix_1", "--format", "wav",
	})
	if code != exitcode.OK {
		t.Fatalf("expected OK, got %d: %s", code, errBuf.String())
	}
	if capturedCreateArgs["capability"] != "separation" || capturedCreateArgs["output_format"] != "wav" {
		t.Fatalf("unexpected create_audio args: %#v", capturedCreateArgs)
	}
	if !strings.Contains(out.String(), "audio (speaker)") || !strings.Contains(out.String(), "audio (bgm)") {
		t.Fatalf("expected layered stem labels in table output, got:\n%s", out.String())
	}

	// 2. dubbing 缺少 --target-language 返回 Validation 退出码
	out.Reset()
	errBuf.Reset()
	code = app.Run(context.Background(), []string{
		"audio", "--capability", "dubbing", "--video-asset-id", "ast_vid_1",
	})
	if code != exitcode.Validation {
		t.Fatalf("expected Validation (8), got %d: %s", code, errBuf.String())
	}
}
