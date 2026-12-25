package api

// PublicModelsResponse matches GET /api/public/models.
type PublicModelsResponse struct {
	Source        string               `json:"source"`
	Locale        string               `json:"locale"`
	UpdatedAt     string               `json:"updated_at"`
	CreditsPerUSD int                  `json:"credits_per_usd"`
	Counts        PublicModelsCounts   `json:"counts"`
	Products      []PublicModelProduct `json:"products"`
}

// PublicModelsCounts summarizes catalog counts by category.
type PublicModelsCounts struct {
	All    int `json:"all"`
	Image  int `json:"image"`
	Video  int `json:"video"`
	Avatar int `json:"avatar"`
	Audio  int `json:"audio"`
}

// PublicModelProduct represents an assembled Studio product in /api/public/models.
type PublicModelProduct struct {
	ProductID         string                  `json:"product_id"`
	Kind              string                  `json:"kind"`
	Category          string                  `json:"category"`
	Categories        []string                `json:"categories,omitempty"`
	Name              string                  `json:"name"`
	Subtitle          string                  `json:"subtitle,omitempty"`
	Summary           string                  `json:"summary,omitempty"`
	ProviderID        string                  `json:"provider_id"`
	ProviderName      string                  `json:"provider_name"`
	IsNew             bool                    `json:"is_new,omitempty"`
	SupportsDraft     bool                    `json:"supports_draft,omitempty"`
	Supports4K        bool                    `json:"supports_4k,omitempty"`
	DefaultCapability string                  `json:"default_capability"`
	DefaultModelID    string                  `json:"default_model_id"`
	FromCredits       int64                   `json:"from_credits"`
	FromUSD           float64                 `json:"from_usd"`
	UnitLabel         string                  `json:"unit_label"`
	MCPTool           string                  `json:"mcp_tool"`
	SamplePrompt      string                  `json:"sample_prompt,omitempty"`
	Capabilities      []PublicModelCapability `json:"capabilities,omitempty"`
}

// PublicModelCapability groups routes for one capability of a product.
type PublicModelCapability struct {
	Key            string             `json:"key"`
	DefaultVariant string             `json:"default_variant"`
	DefaultModelID string             `json:"default_model_id"`
	MCPTool        string             `json:"mcp_tool"`
	Routes         []PublicModelRoute `json:"routes"`
}

// PublicModelRoute describes a concrete variant route and pricing.
type PublicModelRoute struct {
	VariantKey       string                       `json:"variant_key"`
	SpecType         string                       `json:"spec_type,omitempty"`
	Label            string                       `json:"label"`
	Badge            string                       `json:"badge,omitempty"`
	ModelID          string                       `json:"model_id"`
	DisplayName      string                       `json:"display_name,omitempty"`
	Credits          int64                        `json:"credits"`
	USD              float64                      `json:"usd"`
	UnitLabel        string                       `json:"unit_label"`
	SupportsDraft    bool                         `json:"supports_draft,omitempty"`
	ResolutionRoutes []PublicModelResolutionRoute `json:"resolution_routes,omitempty"`
}

// PublicModelResolutionRoute describes resolution-specific pricing.
type PublicModelResolutionRoute struct {
	VariantKey string  `json:"variant_key"`
	Label      string  `json:"label"`
	Resolution string  `json:"resolution"`
	ModelID    string  `json:"model_id"`
	Credits    int64   `json:"credits"`
	USD        float64 `json:"usd"`
	UnitLabel  string  `json:"unit_label"`
}

// --- MCP Tool Inputs & Outputs (ModelPod MCP tools) ---

type CreateImageInput struct {
	Prompt       string   `json:"prompt"`
	Model        string   `json:"model,omitempty"`
	Variant      string   `json:"variant,omitempty"`
	AspectRatio  string   `json:"aspect_ratio,omitempty"`
	N            int      `json:"n,omitempty"`
	Transparent  bool     `json:"transparent,omitempty"`
	BrandKitID   string   `json:"brand_kit_id,omitempty"`
	CharacterIDs []string `json:"character_ids,omitempty"`
}

type EditImageInput struct {
	AssetID            string   `json:"asset_id,omitempty"`
	ImageURLs          []string `json:"image_urls,omitempty"`
	Prompt             string   `json:"prompt"`
	Model              string   `json:"model,omitempty"`
	Variant            string   `json:"variant,omitempty"`
	LayerDecomposition bool     `json:"layer_decomposition,omitempty"`
	AspectRatio        string   `json:"aspect_ratio,omitempty"`
}

type CreateVideoInput struct {
	Prompt       string   `json:"prompt"`
	Tier         string   `json:"tier,omitempty"`
	Model        string   `json:"model,omitempty"`
	Variant      string   `json:"variant,omitempty"`
	Duration     int      `json:"duration,omitempty"`
	AspectRatio  string   `json:"aspect_ratio,omitempty"`
	Resolution   string   `json:"resolution,omitempty"`
	AssetIDs     []string `json:"asset_ids,omitempty"`
	CharacterIDs []string `json:"character_ids,omitempty"`
	BrandKitID   string   `json:"brand_kit_id,omitempty"`
}

type PromoteVideoDraftInput struct {
	DraftJobID string `json:"draft_job_id"`
	Resolution string `json:"resolution,omitempty"`
}

type GenerateVoiceoverInput struct {
	Mode           string  `json:"mode,omitempty"`
	Text           string  `json:"text,omitempty"`
	Voice          string  `json:"voice,omitempty"`
	CharacterID    string  `json:"character_id,omitempty"`
	AudioAssetID   string  `json:"audio_asset_id,omitempty"`
	AudioURL       string  `json:"audio_url,omitempty"`
	Language       string  `json:"language,omitempty"`
	ResponseFormat string  `json:"response_format,omitempty"`
	Speed          float64 `json:"speed,omitempty"`
	Model          string  `json:"model,omitempty"`
}

type CreateAudioInput struct {
	Capability     string   `json:"capability,omitempty"`
	Prompt         string   `json:"prompt,omitempty"`
	Model          string   `json:"model,omitempty"`
	Variant        string   `json:"variant,omitempty"`
	VideoAssetID   string   `json:"video_asset_id,omitempty"`
	VideoURL       string   `json:"video_url,omitempty"`
	AudioAssetID   string   `json:"audio_asset_id,omitempty"`
	AudioURL       string   `json:"audio_url,omitempty"`
	AudioAssetIDs  []string `json:"audio_asset_ids,omitempty"`
	AudioURLs      []string `json:"audio_urls,omitempty"`
	ImageAssetIDs  []string `json:"image_asset_ids,omitempty"`
	ImageURLs      []string `json:"image_urls,omitempty"`
	CharacterIDs   []string `json:"character_ids,omitempty"`
	TargetLanguage string   `json:"target_language,omitempty"`
	OutputFormat   string   `json:"output_format,omitempty"`
	Duration       int      `json:"duration,omitempty"`
}

type CreateTalkingAvatarInput struct {
	PortraitAssetID string `json:"portrait_asset_id,omitempty"`
	PortraitURL     string `json:"portrait_url,omitempty"`
	CharacterID     string `json:"character_id,omitempty"`
	Script          string `json:"script,omitempty"`
	Voice           string `json:"voice,omitempty"`
	AudioAssetID    string `json:"audio_asset_id,omitempty"`
	AudioURL        string `json:"audio_url,omitempty"`
	Model           string `json:"model,omitempty"`
	Variant         string `json:"variant,omitempty"`
}

type AsyncJobCreatedOutput struct {
	JobID            string `json:"job_id"`
	Status           string `json:"status"`
	Model            string `json:"model"`
	EstimatedSeconds int    `json:"estimated_seconds"`
	CreditsCharged   int64  `json:"credits_charged"`
	VoiceoverAssetID string `json:"voiceover_asset_id,omitempty"`
	Message          string `json:"message"`
}

type VoiceoverOutput struct {
	JobID          string  `json:"job_id"`
	Mode           string  `json:"mode"`
	Model          string  `json:"model"`
	CreditsCharged int64   `json:"credits_charged"`
	AssetID        string  `json:"asset_id,omitempty"`
	URL            string  `json:"url,omitempty"`
	Format         string  `json:"format,omitempty"`
	DurationSec    float64 `json:"duration_sec,omitempty"`
	Transcript     string  `json:"transcript,omitempty"`
	Language       string  `json:"language,omitempty"`
	Message        string  `json:"message"`
	LocalPath      string  `json:"path,omitempty"`
}

type EstimateCreditsInput struct {
	Tool         string `json:"tool,omitempty"`
	Model        string `json:"model,omitempty"`
	Capability   string `json:"capability,omitempty"`
	Variant      string `json:"variant,omitempty"`
	Tier         string `json:"tier,omitempty"`
	Duration     int    `json:"duration,omitempty"`
	Resolution   string `json:"resolution,omitempty"`
	VideoAssetID string `json:"video_asset_id,omitempty"`
	AudioAssetID string `json:"audio_asset_id,omitempty"`
	N            int    `json:"n,omitempty"`
}

type EstimateCreditsOutput struct {
	Model            string  `json:"model"`
	Category         string  `json:"category"`
	EstimatedCredits int64   `json:"estimated_credits"`
	EstimatedUSD     float64 `json:"estimated_usd"`
	AvailableCredits int64   `json:"available_credits"`
	CanAfford        bool    `json:"can_afford"`
	Message          string  `json:"message"`
}

type AssetSummary struct {
	AssetID      string `json:"asset_id"`
	Type         string `json:"type"`
	URL          string `json:"url,omitempty"`
	ThumbnailURL string `json:"thumbnail_url,omitempty"`
	Title        string `json:"title,omitempty"`
	Layer        string `json:"layer,omitempty"`
	Path         string `json:"path,omitempty"`
}

type CheckJobOutput struct {
	JobID          string         `json:"job_id"`
	ToolName       string         `json:"tool_name"`
	Model          string         `json:"model"`
	Status         string         `json:"status"`
	Progress       int            `json:"progress,omitempty"`
	CreditsCharged int64          `json:"credits_charged"`
	Refunded       bool           `json:"refunded"`
	Assets         []AssetSummary `json:"assets,omitempty"`
	ErrorMessage   string         `json:"error_message,omitempty"`
	Message        string         `json:"message"`
}

type CapabilityItem struct {
	ProductID         string   `json:"product_id,omitempty"`
	Provider          string   `json:"provider,omitempty"`
	Capability        string   `json:"capability,omitempty"`
	Variant           string   `json:"variant,omitempty"`
	ModelID           string   `json:"model_id"`
	Category          string   `json:"category"`
	Tier              string   `json:"tier,omitempty"`
	DisplayName       string   `json:"display_name"`
	Description       string   `json:"description"`
	Credits           int64    `json:"credits"`
	USD               float64  `json:"usd"`
	EstimatedSeconds  int      `json:"estimated_seconds"`
	SupportsDraft     bool     `json:"supports_draft,omitempty"`
	ResolutionOptions []string `json:"resolution_options,omitempty"`
}

type ListCapabilitiesOutput struct {
	Tools        []string         `json:"tools"`
	Capabilities []CapabilityItem `json:"capabilities"`
	PlanSummary  string           `json:"plan_summary"`
}

type SearchAssetsInput struct {
	Query string `json:"query,omitempty"`
	Type  string `json:"type,omitempty"`
	Tag   string `json:"tag,omitempty"`
	Since string `json:"since,omitempty"`
	Limit int    `json:"limit,omitempty"`
}

type AssetRecordOutput struct {
	AssetID      string   `json:"asset_id"`
	Type         string   `json:"type"`
	URL          string   `json:"url,omitempty"`
	ThumbnailURL string   `json:"thumbnail_url,omitempty"`
	Title        string   `json:"title"`
	Prompt       string   `json:"prompt,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	CreatedAt    string   `json:"created_at"`
}

type SearchAssetsOutput struct {
	Assets []AssetRecordOutput `json:"assets"`
	Total  int                 `json:"total"`
}

type SaveCharacterInput struct {
	CharacterID       string   `json:"character_id,omitempty"`
	Name              string   `json:"name"`
	Description       string   `json:"description,omitempty"`
	ReferenceAssetIDs []string `json:"reference_asset_ids,omitempty"`
	DefaultVoice      string   `json:"default_voice,omitempty"`
}

type CharacterOutput struct {
	CharacterID       string   `json:"character_id"`
	Name              string   `json:"name"`
	Description       string   `json:"description,omitempty"`
	ReferenceAssetIDs []string `json:"reference_asset_ids"`
	DefaultVoice      string   `json:"default_voice,omitempty"`
	Message           string   `json:"message,omitempty"`
}

type ListCharactersOutput struct {
	Characters []CharacterOutput `json:"characters"`
	UsedSlots  int               `json:"used_slots"`
	MaxSlots   int               `json:"max_slots"`
}

type SaveBrandKitInput struct {
	BrandKitID         string         `json:"brand_kit_id,omitempty"`
	Name               string         `json:"name"`
	Colors             map[string]any `json:"colors,omitempty"`
	TypographyStyle    string         `json:"typography_style,omitempty"`
	LogoAssetID        string         `json:"logo_asset_id,omitempty"`
	StyleGuidelines    string         `json:"style_guidelines,omitempty"`
	NegativeRules      string         `json:"negative_rules,omitempty"`
	DefaultAspectRatio string         `json:"default_aspect_ratio,omitempty"`
	IsDefault          bool           `json:"is_default,omitempty"`
}

type BrandKitOutput struct {
	BrandKitID         string         `json:"brand_kit_id"`
	Name               string         `json:"name"`
	Colors             map[string]any `json:"colors,omitempty"`
	TypographyStyle    string         `json:"typography_style,omitempty"`
	LogoAssetID        string         `json:"logo_asset_id,omitempty"`
	StyleGuidelines    string         `json:"style_guidelines,omitempty"`
	NegativeRules      string         `json:"negative_rules,omitempty"`
	DefaultAspectRatio string         `json:"default_aspect_ratio"`
	IsDefault          bool           `json:"is_default"`
	Message            string         `json:"message,omitempty"`
}
