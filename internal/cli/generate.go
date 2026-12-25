package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/modelpod/cli/internal/api"
	"github.com/modelpod/cli/internal/exitcode"
	"github.com/modelpod/cli/internal/media"
	"github.com/modelpod/cli/internal/output"
)

func (r *runtime) runSpendGuard(ctx context.Context, c *api.Client, estIn api.EstimateCreditsInput) error {
	maxCredits, err := r.maxCreditsCap()
	if err != nil {
		return err
	}
	var (
		estCredits   *int64
		availCredits *int64
		canAfford    *bool
	)
	est, estErr := c.EstimateCredits(ctx, estIn)
	if estErr == nil {
		e := est.EstimatedCredits
		a := est.AvailableCredits
		aff := est.CanAfford
		estCredits = &e
		availCredits = &a
		canAfford = &aff
		r.p.Statusf("Estimate: %s (available: %d credits)", formatCreditsAndUSD(est.EstimatedCredits, est.EstimatedUSD), est.AvailableCredits)
	} else {
		// Propagate auth/rate-limit errors immediately instead of masking them.
		if code := exitcode.From(estErr); code == exitcode.Auth || code == exitcode.RateLimit {
			return estErr
		}
	}
	return guardSpend(ctx, r.p, r.app.In, spendCheck{
		estimateCredits:  estCredits,
		availableCredits: availCredits,
		canAfford:        canAfford,
		threshold:        r.cfg.ConfirmAboveCredits(),
		maxCredits:       maxCredits,
		yes:              r.flags.yes,
	})
}

func (r *runtime) finishAsyncJob(ctx context.Context, c *api.Client, created api.AsyncJobCreatedOutput, pollInterval time.Duration) error {
	if r.flags.noWait {
		if r.p.JSON {
			return r.p.WriteJSON(created)
		}
		fmt.Fprintf(r.p.Out, "Job submitted: %s (%s, %s)\n", output.SanitizeLine(created.JobID), output.SanitizeLine(created.Model), formatCreditsAndUSD(created.CreditsCharged, 0))
		fmt.Fprintf(r.p.Out, "Resume with:   modelpod job wait %s\n", output.SanitizeLine(created.JobID))
		return nil
	}
	r.p.Statusf("Submitted job %s (%s)...", created.JobID, created.Model)
	res, err := r.waitJob(ctx, c, created.JobID, pollInterval)
	if err != nil {
		return err
	}
	return r.renderJobResult(ctx, res, true)
}

func (a *App) newImageCmd(flags *globalFlags) *cobra.Command {
	var model, variant, aspect, brandKit string
	var n int
	var transparent bool
	var characters []string

	cmd := &cobra.Command{
		Use:   "image <prompt>",
		Short: "Generate photoreal images, posters, or transparent RGBA PNGs",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			if model == "" {
				model = r.cfg.Defaults.ImageModel
			}
			if brandKit == "" {
				brandKit = r.cfg.Defaults.BrandKitID
			}
			if n < 0 || n > 4 {
				return exitcode.New(exitcode.Validation, "-n must be between 1 and 4")
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			if err := r.runSpendGuard(cmd.Context(), c, api.EstimateCreditsInput{
				Tool:    "create_image",
				Model:   model,
				Variant: variant,
				N:       n,
			}); err != nil {
				return err
			}
			created, err := c.CreateImage(cmd.Context(), api.CreateImageInput{
				Prompt:       args[0],
				Model:        model,
				Variant:      variant,
				AspectRatio:  aspect,
				N:            n,
				Transparent:  transparent,
				BrandKitID:   brandKit,
				CharacterIDs: characters,
			})
			if err != nil {
				return err
			}
			return r.finishAsyncJob(cmd.Context(), c, created, 4*time.Second)
		},
	}
	cmd.Flags().StringVarP(&model, "model", "m", "", "image product_id (e.g. nano-banana-3, seedream-5.5, gpt-image-2.6-flare)")
	cmd.Flags().StringVar(&variant, "variant", "", "model variant (standard, lite, hd)")
	cmd.Flags().StringVar(&aspect, "aspect", "", "aspect ratio (1:1, 16:9, 9:16, 4:5)")
	cmd.Flags().IntVarP(&n, "n", "n", 1, "number of images (1-4)")
	cmd.Flags().BoolVar(&transparent, "transparent", false, "generate native transparent RGBA PNG")
	cmd.Flags().StringVar(&brandKit, "brand-kit", "", "saved brand_kit_id to apply colors and style rules")
	cmd.Flags().StringSliceVar(&characters, "character", nil, "saved character_id(s) for visual consistency")
	return cmd
}

func (a *App) newEditCmd(flags *globalFlags) *cobra.Command {
	var assetID, model, variant, aspect string
	var imageURLs []string
	var layerDecomp bool

	cmd := &cobra.Command{
		Use:   "edit <prompt>",
		Short: "Edit an existing asset or image URL (retouch, background swap, layer split)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			if assetID == "" && len(imageURLs) == 0 {
				return exitcode.New(exitcode.Validation, "provide --asset-id or at least one --image URL")
			}
			if model == "" {
				model = r.cfg.Defaults.EditModel
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			if err := r.runSpendGuard(cmd.Context(), c, api.EstimateCreditsInput{
				Tool:    "edit_image",
				Model:   model,
				Variant: variant,
			}); err != nil {
				return err
			}
			created, err := c.EditImage(cmd.Context(), api.EditImageInput{
				AssetID:            assetID,
				ImageURLs:          imageURLs,
				Prompt:             args[0],
				Model:              model,
				Variant:            variant,
				LayerDecomposition: layerDecomp,
				AspectRatio:        aspect,
			})
			if err != nil {
				return err
			}
			return r.finishAsyncJob(cmd.Context(), c, created, 4*time.Second)
		},
	}
	cmd.Flags().StringVar(&assetID, "asset-id", "", "saved ModelPod asset_id to edit")
	cmd.Flags().StringSliceVar(&imageURLs, "image", nil, "external https:// image URL(s) to edit")
	cmd.Flags().StringVarP(&model, "model", "m", "", "edit product_id (default seedream-5.5)")
	cmd.Flags().StringVar(&variant, "variant", "", "model variant")
	cmd.Flags().BoolVar(&layerDecomp, "layer-decomposition", false, "split image into editable layers")
	cmd.Flags().StringVar(&aspect, "aspect", "", "output aspect ratio")
	return cmd
}

func (a *App) newVideoCmd(flags *globalFlags) *cobra.Command {
	var model, tier, variant, aspect, resolution, brandKit string
	var duration int
	var assetIDs, characters []string

	cmd := &cobra.Command{
		Use:   "video <prompt>",
		Short: "Generate video (text, image, multi-reference, or 480p draft)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			if model == "" {
				model = r.cfg.Defaults.VideoModel
			}
			if tier == "" && model == "" {
				tier = r.cfg.Defaults.VideoTier
			}
			if brandKit == "" {
				brandKit = r.cfg.Defaults.BrandKitID
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			if err := r.runSpendGuard(cmd.Context(), c, api.EstimateCreditsInput{
				Tool:       "create_video",
				Model:      model,
				Variant:    variant,
				Tier:       tier,
				Duration:   duration,
				Resolution: resolution,
			}); err != nil {
				return err
			}
			created, err := c.CreateVideo(cmd.Context(), api.CreateVideoInput{
				Prompt:       args[0],
				Tier:         tier,
				Model:        model,
				Variant:      variant,
				Duration:     duration,
				AspectRatio:  aspect,
				Resolution:   resolution,
				AssetIDs:     assetIDs,
				CharacterIDs: characters,
				BrandKitID:   brandKit,
			})
			if err != nil {
				return err
			}
			return r.finishAsyncJob(cmd.Context(), c, created, 8*time.Second)
		},
	}
	cmd.Flags().StringVarP(&model, "model", "m", "", "video product_id (e.g. seedance-2.6, kling-4.5-preview, veo3-1-lite)")
	cmd.Flags().StringVar(&tier, "tier", "", "semantic tier: fast, cinema, long, draft")
	cmd.Flags().StringVar(&variant, "variant", "", "variant: standard, saver, lite, upscale")
	cmd.Flags().IntVar(&duration, "duration", 5, "duration in seconds")
	cmd.Flags().StringVar(&aspect, "aspect", "", "aspect ratio (16:9, 9:16, 21:9)")
	cmd.Flags().StringVar(&resolution, "resolution", "", "resolution (480p, 720p, 1080p, 4k)")
	cmd.Flags().StringSliceVar(&assetIDs, "asset-id", nil, "reference image asset_id(s)")
	cmd.Flags().StringSliceVar(&characters, "character", nil, "saved character_id(s)")
	cmd.Flags().StringVar(&brandKit, "brand-kit", "", "saved brand_kit_id")

	var targetRes string
	promoteCmd := &cobra.Command{
		Use:   "promote <draft-job-id>",
		Short: "Upgrade an approved 480p draft video to final 1080p",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			if err := r.runSpendGuard(cmd.Context(), c, api.EstimateCreditsInput{
				Tool:       "promote_video_draft",
				Resolution: targetRes,
			}); err != nil {
				return err
			}
			created, err := c.PromoteVideoDraft(cmd.Context(), api.PromoteVideoDraftInput{
				DraftJobID: args[0],
				Resolution: targetRes,
			})
			if err != nil {
				return err
			}
			return r.finishAsyncJob(cmd.Context(), c, created, 8*time.Second)
		},
	}
	promoteCmd.Flags().StringVar(&targetRes, "resolution", "1080p", "target resolution")
	cmd.AddCommand(promoteCmd)

	return cmd
}

func (a *App) newVoiceoverCmd(flags *globalFlags) *cobra.Command {
	var mode, voice, characterID, audioAssetID, audioURL, language, format, model string
	var speed float64

	cmd := &cobra.Command{
		Use:   "voiceover [text]",
		Short: "Generate multilingual TTS voiceover or transcribe audio subtitles (STT)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			mode = strings.ToLower(strings.TrimSpace(mode))
			if mode == "" {
				mode = "tts"
			}
			text := ""
			if len(args) == 1 {
				text = args[0]
			}
			if mode == "tts" && strings.TrimSpace(text) == "" {
				return exitcode.New(exitcode.Validation, "TTS mode requires script text argument")
			}
			if mode == "stt" && audioAssetID == "" && audioURL == "" {
				return exitcode.New(exitcode.Validation, "STT mode requires --audio-asset-id or --audio-url")
			}
			if mode == "tts" && voice == "" && characterID == "" {
				voice = r.cfg.Defaults.Voice
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			if err := r.runSpendGuard(cmd.Context(), c, api.EstimateCreditsInput{
				Tool:  "generate_voiceover",
				Model: model,
			}); err != nil {
				return err
			}
			out, err := c.GenerateVoiceover(cmd.Context(), api.GenerateVoiceoverInput{
				Mode:           mode,
				Text:           text,
				Voice:          voice,
				CharacterID:    characterID,
				AudioAssetID:   audioAssetID,
				AudioURL:       audioURL,
				Language:       language,
				ResponseFormat: format,
				Speed:          speed,
				Model:          model,
			})
			if err != nil {
				return err
			}
			if r.flags.output != "" && out.URL != "" {
				dl := r.downloader()
				dlCtx, cancel := context.WithTimeout(cmd.Context(), media.DownloadTimeout)
				defer cancel()
				prefix := out.AssetID
				if prefix == "" {
					prefix = out.JobID
				}
				saved, err := dl.Save(dlCtx, out.URL, r.flags.output, prefix, 1)
				if err != nil {
					return err
				}
				out.LocalPath = saved
			}
			if r.p.JSON {
				return r.p.WriteJSON(out)
			}
			fmt.Fprintf(r.p.Out, "Mode:    %s (%s)\n", output.SanitizeLine(out.Mode), output.SanitizeLine(out.Model))
			fmt.Fprintf(r.p.Out, "Charged: %s\n", formatCreditsAndUSD(out.CreditsCharged, 0))
			if out.AssetID != "" {
				fmt.Fprintf(r.p.Out, "Asset:   %s\n", output.SanitizeLine(out.AssetID))
			}
			if out.LocalPath != "" {
				fmt.Fprintf(r.p.Out, "File:    %s\n", out.LocalPath)
			} else if out.URL != "" {
				fmt.Fprintf(r.p.Out, "URL:     %s\n", output.SanitizeLine(out.URL))
			}
			if out.Transcript != "" {
				fmt.Fprintf(r.p.Out, "\nTranscript:\n%s\n", output.Sanitize(out.Transcript))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "tts", "mode: tts (text-to-speech) or stt (speech-to-text)")
	cmd.Flags().StringVar(&voice, "voice", "", "TTS voice (e.g. alloy, nova, shimmer)")
	cmd.Flags().StringVar(&characterID, "character", "", "character_id to reuse its default_voice")
	cmd.Flags().StringVar(&audioAssetID, "audio-asset-id", "", "audio asset_id for STT mode")
	cmd.Flags().StringVar(&audioURL, "audio-url", "", "audio https:// URL for STT mode")
	cmd.Flags().StringVar(&language, "language", "", "optional language hint for STT")
	cmd.Flags().StringVar(&format, "format", "mp3", "audio output format for TTS: mp3, wav")
	cmd.Flags().Float64Var(&speed, "speed", 0, "TTS speech speed (0.25-4.0)")
	cmd.Flags().StringVarP(&model, "model", "m", "", "speech model override")
	return cmd
}

func (a *App) newAudioCmd(flags *globalFlags) *cobra.Command {
	var capability, model, variant, videoAssetID, videoURL, audioAssetID, audioURL, targetLang, format string
	var audioAssetIDs, audioURLs, imageAssetIDs, imageURLs, characters []string
	var duration int

	cmd := &cobra.Command{
		Use:   "audio [prompt]",
		Short: "Generate studio audio, video scoring, 30-lang dubbing, or 3-stem separation",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			prompt := ""
			if len(args) == 1 {
				prompt = strings.TrimSpace(args[0])
			}

			capKey := strings.ToLower(strings.TrimSpace(capability))
			if capKey == "" {
				switch {
				case strings.TrimSpace(targetLang) != "":
					capKey = "dubbing"
				case strings.TrimSpace(videoAssetID) != "" || strings.TrimSpace(videoURL) != "":
					capKey = "v2a"
				case strings.TrimSpace(audioAssetID) != "" || strings.TrimSpace(audioURL) != "":
					capKey = "separation"
				default:
					capKey = "t2a"
				}
			}

			switch capKey {
			case "t2a":
				if prompt == "" {
					return exitcode.New(exitcode.Validation, "t2a mode requires a prompt argument with spoken dialogue in quotes")
				}
				if (len(audioAssetIDs) > 0 || len(audioURLs) > 0) && (len(imageAssetIDs) > 0 || len(imageURLs) > 0) {
					return exitcode.New(exitcode.Validation, "t2a cannot combine reference audio (--ref-audio-*) and reference image (--ref-image-*)")
				}
			case "v2a":
				if videoAssetID == "" && videoURL == "" {
					return exitcode.New(exitcode.Validation, "v2a mode requires --video-asset-id or --video-url")
				}
				if prompt == "" {
					return exitcode.New(exitcode.Validation, "v2a mode requires a prompt argument")
				}
			case "dubbing":
				if videoAssetID == "" && videoURL == "" {
					return exitcode.New(exitcode.Validation, "dubbing mode requires --video-asset-id or --video-url")
				}
				if strings.TrimSpace(targetLang) == "" {
					return exitcode.New(exitcode.Validation, "dubbing mode requires --target-language (e.g. en, zh, ja, es-ES)")
				}
			case "separation":
				if audioAssetID == "" && audioURL == "" {
					return exitcode.New(exitcode.Validation, "separation mode requires --audio-asset-id or --audio-url")
				}
			default:
				return exitcode.New(exitcode.Validation, "unknown --capability %q (allowed: t2a, v2a, dubbing, separation)", capKey)
			}

			format = strings.ToLower(strings.TrimSpace(format))
			if format != "" && format != "mp3" && format != "wav" {
				return exitcode.New(exitcode.Validation, "--format must be mp3 or wav")
			}

			c, _, err := r.client()
			if err != nil {
				return err
			}
			if err := r.runSpendGuard(cmd.Context(), c, api.EstimateCreditsInput{
				Tool:         "create_audio",
				Model:        model,
				Capability:   capKey,
				Variant:      variant,
				Duration:     duration,
				VideoAssetID: videoAssetID,
				AudioAssetID: audioAssetID,
			}); err != nil {
				return err
			}
			created, err := c.CreateAudio(cmd.Context(), api.CreateAudioInput{
				Capability:     capKey,
				Prompt:         prompt,
				Model:          model,
				Variant:        variant,
				VideoAssetID:   videoAssetID,
				VideoURL:       videoURL,
				AudioAssetID:   audioAssetID,
				AudioURL:       audioURL,
				AudioAssetIDs:  audioAssetIDs,
				AudioURLs:      audioURLs,
				ImageAssetIDs:  imageAssetIDs,
				ImageURLs:      imageURLs,
				CharacterIDs:   characters,
				TargetLanguage: targetLang,
				OutputFormat:   format,
				Duration:       duration,
			})
			if err != nil {
				return err
			}
			return r.finishAsyncJob(cmd.Context(), c, created, 6*time.Second)
		},
	}
	cmd.Flags().StringVar(&capability, "capability", "", "audio capability: t2a, v2a, dubbing, separation (inferred if omitted)")
	cmd.Flags().StringVarP(&model, "model", "m", "", "audio product_id (default seed-audio-1.5) or concrete model_id")
	cmd.Flags().StringVar(&variant, "variant", "", "model variant (default standard)")
	cmd.Flags().StringVar(&videoAssetID, "video-asset-id", "", "saved video asset_id for v2a or dubbing")
	cmd.Flags().StringVar(&videoURL, "video-url", "", "public https:// MP4/MOV video URL for v2a or dubbing")
	cmd.Flags().StringVar(&audioAssetID, "audio-asset-id", "", "saved audio asset_id for separation")
	cmd.Flags().StringVar(&audioURL, "audio-url", "", "public https:// MP3/WAV audio URL for separation")
	cmd.Flags().StringSliceVar(&audioAssetIDs, "ref-audio-asset-id", nil, "reference voice audio asset_id(s) for voice cloning (up to 6)")
	cmd.Flags().StringSliceVar(&audioURLs, "ref-audio-url", nil, "reference voice https:// audio URL(s) (up to 6)")
	cmd.Flags().StringSliceVar(&imageAssetIDs, "ref-image-asset-id", nil, "scene reference image asset_id for t2a (max 1)")
	cmd.Flags().StringSliceVar(&imageURLs, "ref-image-url", nil, "scene reference https:// image URL for t2a (max 1)")
	cmd.Flags().StringSliceVar(&characters, "character", nil, "saved character_id(s) for t2a scene reference")
	cmd.Flags().StringVar(&targetLang, "target-language", "", "target language code for dubbing (e.g. zh, en, ja, ko, es-ES)")
	cmd.Flags().StringVar(&format, "format", "mp3", "output audio format: mp3 or wav")
	cmd.Flags().IntVar(&duration, "duration", 0, "optional expected duration in seconds for credit estimation")
	return cmd
}

func (a *App) newAvatarCmd(flags *globalFlags) *cobra.Command {
	var portraitAssetID, portraitURL, characterID, script, voice, audioAssetID, audioURL, model, variant string

	cmd := &cobra.Command{
		Use:   "avatar",
		Short: "Create a 1080p/2K lip-synced UGC talking-avatar video",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			if portraitAssetID == "" && portraitURL == "" && characterID == "" {
				return exitcode.New(exitcode.Validation, "provide --character, --portrait-asset-id, or --portrait-url")
			}
			if script == "" && audioAssetID == "" && audioURL == "" {
				return exitcode.New(exitcode.Validation, "provide --script, --audio-asset-id, or --audio-url")
			}
			if model == "" {
				model = r.cfg.Defaults.AvatarModel
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			if err := r.runSpendGuard(cmd.Context(), c, api.EstimateCreditsInput{
				Tool:    "create_talking_avatar",
				Model:   model,
				Variant: variant,
			}); err != nil {
				return err
			}
			created, err := c.CreateTalkingAvatar(cmd.Context(), api.CreateTalkingAvatarInput{
				PortraitAssetID: portraitAssetID,
				PortraitURL:     portraitURL,
				CharacterID:     characterID,
				Script:          script,
				Voice:           voice,
				AudioAssetID:    audioAssetID,
				AudioURL:        audioURL,
				Model:           model,
				Variant:         variant,
			})
			if err != nil {
				return err
			}
			return r.finishAsyncJob(cmd.Context(), c, created, 10*time.Second)
		},
	}
	cmd.Flags().StringVar(&portraitAssetID, "portrait-asset-id", "", "saved portrait asset_id")
	cmd.Flags().StringVar(&portraitURL, "portrait-url", "", "portrait https:// image URL")
	cmd.Flags().StringVar(&characterID, "character", "", "saved character_id (supplies portrait + default voice)")
	cmd.Flags().StringVar(&script, "script", "", "spoken script text (auto-generates TTS voiceover)")
	cmd.Flags().StringVar(&voice, "voice", "", "TTS voice override")
	cmd.Flags().StringVar(&audioAssetID, "audio-asset-id", "", "pre-recorded voiceover asset_id")
	cmd.Flags().StringVar(&audioURL, "audio-url", "", "pre-recorded voiceover https:// URL")
	cmd.Flags().StringVarP(&model, "model", "m", "", "avatar product_id (heygen-avatar-6, heygen-avatar-6-turbo, minimax-h3-max)")
	cmd.Flags().StringVar(&variant, "variant", "", "model variant")
	return cmd
}
