// Package config reads and writes local CLI settings (config.toml).
// Credentials are never stored here.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const (
	// EnvConfigDir overrides the directory holding config.toml and fallback credentials.
	EnvConfigDir = "MODELPOD_CONFIG_DIR"

	// DefaultConfirmAboveCredits is 100 credits ($1.00): runs estimated above
	// this require confirmation in interactive terminals, or --yes / --max-credits
	// / --max-cost in non-interactive runs.
	DefaultConfirmAboveCredits int64 = 100

	// CreditsPerUSD is ModelPod's fixed conversion rate (100 credits = $1.00).
	CreditsPerUSD = 100.0
)

// Config holds non-secret user preferences.
type Config struct {
	Defaults Defaults `toml:"defaults"`
	Spend    Spend    `toml:"spend"`
}

// Defaults supplies implicit flags when omitted on the command line.
type Defaults struct {
	ImageModel  string `toml:"image_model,omitempty"`
	EditModel   string `toml:"edit_model,omitempty"`
	VideoModel  string `toml:"video_model,omitempty"`
	VideoTier   string `toml:"video_tier,omitempty"`
	AvatarModel string `toml:"avatar_model,omitempty"`
	Voice       string `toml:"voice,omitempty"`
	BrandKitID  string `toml:"brand_kit_id,omitempty"`
	Output      string `toml:"output,omitempty"` // "human" (default) or "json"
}

// Spend configures the spending guard.
type Spend struct {
	ConfirmAboveCredits *int64 `toml:"confirm_above_credits,omitempty"`
}

// ConfirmAboveCredits returns the active spending threshold in credits.
func (c Config) ConfirmAboveCredits() int64 {
	if c.Spend.ConfirmAboveCredits == nil {
		return DefaultConfirmAboveCredits
	}
	return *c.Spend.ConfirmAboveCredits
}

// Dir resolves the configuration directory (MODELPOD_CONFIG_DIR or OS config dir).
func Dir() (string, error) {
	if env := strings.TrimSpace(os.Getenv(EnvConfigDir)); env != "" {
		return env, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config directory: %w", err)
	}
	return filepath.Join(base, "modelpod"), nil
}

// Path returns the path to config.toml inside dir.
func Path(dir string) string {
	return filepath.Join(dir, "config.toml")
}

// Load reads config.toml from dir; a missing file returns zero defaults.
func Load(dir string) (Config, error) {
	data, err := os.ReadFile(Path(dir))
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", Path(dir), err)
	}
	if cfg.Defaults.Output != "" && cfg.Defaults.Output != "human" && cfg.Defaults.Output != "json" {
		return Config{}, fmt.Errorf("invalid defaults.output %q in %s (want human or json)", cfg.Defaults.Output, Path(dir))
	}
	if cfg.Spend.ConfirmAboveCredits != nil && *cfg.Spend.ConfirmAboveCredits < 0 {
		return Config{}, fmt.Errorf("invalid spend.confirm_above_credits %d in %s (must be >= 0)", *cfg.Spend.ConfirmAboveCredits, Path(dir))
	}
	return cfg, nil
}

// Save writes cfg to config.toml atomically.
func Save(dir string, cfg Config) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := toml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.toml")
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
	return os.Rename(name, Path(dir))
}

// Keys lists all supported configuration keys in display order.
func Keys() []string {
	return []string{
		"defaults.image_model",
		"defaults.edit_model",
		"defaults.video_model",
		"defaults.video_tier",
		"defaults.avatar_model",
		"defaults.voice",
		"defaults.brand_kit_id",
		"defaults.output",
		"spend.confirm_above_credits",
	}
}

// Get returns the string value of a known configuration key.
func (c Config) Get(key string) (string, error) {
	switch key {
	case "defaults.image_model":
		return c.Defaults.ImageModel, nil
	case "defaults.edit_model":
		return c.Defaults.EditModel, nil
	case "defaults.video_model":
		return c.Defaults.VideoModel, nil
	case "defaults.video_tier":
		return c.Defaults.VideoTier, nil
	case "defaults.avatar_model":
		return c.Defaults.AvatarModel, nil
	case "defaults.voice":
		return c.Defaults.Voice, nil
	case "defaults.brand_kit_id":
		return c.Defaults.BrandKitID, nil
	case "defaults.output":
		if c.Defaults.Output == "" {
			return "human", nil
		}
		return c.Defaults.Output, nil
	case "spend.confirm_above_credits":
		return strconv.FormatInt(c.ConfirmAboveCredits(), 10), nil
	default:
		return "", fmt.Errorf("unknown config key %q (valid: %s)", key, strings.Join(Keys(), ", "))
	}
}

// Set updates a known configuration key with validation.
func (c *Config) Set(key, value string) error {
	value = strings.TrimSpace(value)
	switch key {
	case "defaults.image_model":
		c.Defaults.ImageModel = value
	case "defaults.edit_model":
		c.Defaults.EditModel = value
	case "defaults.video_model":
		c.Defaults.VideoModel = value
	case "defaults.video_tier":
		if value != "" && value != "fast" && value != "cinema" && value != "long" && value != "draft" {
			return fmt.Errorf("defaults.video_tier must be one of fast, cinema, long, draft (or empty)")
		}
		c.Defaults.VideoTier = value
	case "defaults.avatar_model":
		c.Defaults.AvatarModel = value
	case "defaults.voice":
		c.Defaults.Voice = value
	case "defaults.brand_kit_id":
		c.Defaults.BrandKitID = value
	case "defaults.output":
		if value != "human" && value != "json" {
			return fmt.Errorf("defaults.output must be \"human\" or \"json\"")
		}
		c.Defaults.Output = value
	case "spend.confirm_above_credits":
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n < 0 {
			return fmt.Errorf("spend.confirm_above_credits must be a non-negative integer")
		}
		c.Spend.ConfirmAboveCredits = &n
	default:
		return fmt.Errorf("unknown config key %q (valid: %s)", key, strings.Join(Keys(), ", "))
	}
	return nil
}
