package config

import (
	"testing"
)

func TestNormalizeBaseURL(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", DefaultBaseURL, false},
		{"https://APP.ModelPod.AI/", "https://app.modelpod.ai", false},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080", false},
		{"http://localhost:8080/", "http://localhost:8080", false},
		{"http://[::1]:8080", "http://[::1]:8080", false},
		{"http://example.com", "", true},
		{"https://user:pass@app.modelpod.ai", "", true},
		{"https://app.modelpod.ai/mcp", "", true},
		{"https://app.modelpod.ai?foo=1", "", true},
		{"ftp://app.modelpod.ai", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeBaseURL(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeBaseURL(%q) = %q, want error", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("NormalizeBaseURL(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
}

func TestConfigLoadSaveSetGet(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if cfg.ConfirmAboveCredits() != DefaultConfirmAboveCredits {
		t.Fatalf("default threshold = %d, want %d", cfg.ConfirmAboveCredits(), DefaultConfirmAboveCredits)
	}

	if err := cfg.Set("defaults.image_model", "nano-banana-3"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Set("defaults.video_tier", "draft"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Set("defaults.output", "json"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Set("spend.confirm_above_credits", "250"); err != nil {
		t.Fatal(err)
	}
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := loaded.Get("defaults.image_model"); got != "nano-banana-3" {
		t.Fatalf("image_model = %q", got)
	}
	if loaded.ConfirmAboveCredits() != 250 {
		t.Fatalf("threshold = %d", loaded.ConfirmAboveCredits())
	}
	if err := loaded.Set("spend.confirm_above_credits", "-5"); err == nil {
		t.Fatal("expected error for negative credits")
	}
	if err := loaded.Set("defaults.output", "xml"); err == nil {
		t.Fatal("expected error for invalid output")
	}
}
