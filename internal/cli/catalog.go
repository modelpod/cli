package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/modelpod/cli/internal/api"
	"github.com/modelpod/cli/internal/config"
	"github.com/modelpod/cli/internal/exitcode"
	"github.com/modelpod/cli/internal/output"
)

func (a *App) newModelsCmd(flags *globalFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "models",
		Short: "Browse the public ModelPod Studio model catalog",
	}

	var category, locale string
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List available ModelPod Studio products (no sign-in required)",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			res, err := c.PublicModels(cmd.Context(), locale)
			if err != nil {
				return err
			}
			filtered := make([]api.PublicModelProduct, 0, len(res.Products))
			cat := strings.ToLower(strings.TrimSpace(category))
			for _, prod := range res.Products {
				if cat == "" || strings.EqualFold(prod.Category, cat) || containsIgnoreCase(prod.Categories, cat) {
					filtered = append(filtered, prod)
				}
			}
			if r.p.JSON {
				res.Products = filtered
				return r.p.WriteJSON(res)
			}
			rows := make([][]string, 0, len(filtered))
			for _, p := range filtered {
				flagsStr := []string{}
				if p.SupportsDraft {
					flagsStr = append(flagsStr, "draft")
				}
				if p.Supports4K {
					flagsStr = append(flagsStr, "4k")
				}
				rows = append(rows, []string{
					p.ProductID,
					p.Category,
					p.Name,
					fmt.Sprintf("%d cr", p.FromCredits),
					p.MCPTool,
					strings.Join(flagsStr, ","),
				})
			}
			r.p.Table([]string{"PRODUCT", "CATEGORY", "NAME", "FROM", "TOOL", "FEATURES"}, rows)
			return nil
		},
	}
	listCmd.Flags().StringVar(&category, "category", "", "filter by category: image, video, avatar, audio")
	listCmd.Flags().StringVar(&locale, "locale", "en", "catalog locale")

	var showLocale string
	showCmd := &cobra.Command{
		Use:   "show <product-id>",
		Short: "Inspect routes, variants, and credit rates for one Studio product",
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
			prod, err := c.PublicModelDetail(cmd.Context(), args[0], showLocale)
			if err != nil {
				return err
			}
			if r.p.JSON {
				return r.p.WriteJSON(prod)
			}
			fmt.Fprintf(r.p.Out, "%s (%s) — %s\n", output.SanitizeLine(prod.Name), output.SanitizeLine(prod.ProductID), output.SanitizeLine(prod.Category))
			if prod.Summary != "" {
				fmt.Fprintf(r.p.Out, "%s\n", output.Sanitize(prod.Summary))
			}
			fmt.Fprintf(r.p.Out, "From: %s (%s) | Tool: %s\n\n", formatCreditsAndUSD(prod.FromCredits, prod.FromUSD), output.SanitizeLine(prod.UnitLabel), output.SanitizeLine(prod.MCPTool))
			rows := [][]string{}
			for _, capItem := range prod.Capabilities {
				for _, rt := range capItem.Routes {
					rows = append(rows, []string{
						capItem.Key,
						rt.VariantKey,
						rt.ModelID,
						fmt.Sprintf("%d cr ($%.2f)", rt.Credits, rt.USD),
						rt.UnitLabel,
					})
				}
			}
			if len(rows) > 0 {
				r.p.Table([]string{"CAPABILITY", "VARIANT", "MODEL ID", "PRICE", "UNIT"}, rows)
			}
			return nil
		},
	}
	showCmd.Flags().StringVar(&showLocale, "locale", "en", "catalog locale")

	cmd.AddCommand(listCmd, showCmd)
	return cmd
}

func (a *App) newCapabilitiesCmd(flags *globalFlags) *cobra.Command {
	var category string
	cmd := &cobra.Command{
		Use:   "capabilities",
		Short: "Inspect live authenticated MCP capabilities, credit rates, and plan summary",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			res, err := c.ListCapabilities(cmd.Context(), category)
			if err != nil {
				return err
			}
			if r.p.JSON {
				return r.p.WriteJSON(res)
			}
			if res.PlanSummary != "" {
				fmt.Fprintf(r.p.Out, "Plan: %s\n\n", output.Sanitize(res.PlanSummary))
			}
			rows := make([][]string, 0, len(res.Capabilities))
			for _, item := range res.Capabilities {
				id := item.ProductID
				if id == "" {
					id = item.ModelID
				}
				rows = append(rows, []string{
					id,
					item.Variant,
					item.Category,
					fmt.Sprintf("%d cr ($%.2f)", item.Credits, item.USD),
					strings.Join(item.ResolutionOptions, ","),
				})
			}
			r.p.Table([]string{"MODEL", "VARIANT", "CATEGORY", "CREDITS", "RESOLUTIONS"}, rows)
			return nil
		},
	}
	cmd.Flags().StringVar(&category, "category", "", "filter: image, image_edit, video, avatar, audio, audio_tts, audio_stt, audio_generation")
	return cmd
}

func (a *App) newCostCmd(flags *globalFlags) *cobra.Command {
	var tool, model, capability, variant, tier, resolution, videoAssetID, audioAssetID string
	var duration, n int
	cmd := &cobra.Command{
		Use:   "cost",
		Short: "Estimate credits and check account affordability before running a job",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			if tool == "" && model == "" && tier == "" {
				return exitcode.New(exitcode.Usage, "specify at least one of --tool, -m/--model, or --tier")
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			res, err := c.EstimateCredits(cmd.Context(), api.EstimateCreditsInput{
				Tool:         tool,
				Model:        model,
				Capability:   capability,
				Variant:      variant,
				Tier:         tier,
				Duration:     duration,
				Resolution:   resolution,
				VideoAssetID: videoAssetID,
				AudioAssetID: audioAssetID,
				N:            n,
			})
			if err != nil {
				return err
			}
			if r.p.JSON {
				return r.p.WriteJSON(res)
			}
			fmt.Fprintf(r.p.Out, "Model:      %s (%s)\n", output.SanitizeLine(res.Model), output.SanitizeLine(res.Category))
			fmt.Fprintf(r.p.Out, "Estimate:   %s\n", formatCreditsAndUSD(res.EstimatedCredits, res.EstimatedUSD))
			fmt.Fprintf(r.p.Out, "Available:  %s\n", formatCreditsAndUSD(res.AvailableCredits, float64(res.AvailableCredits)/config.CreditsPerUSD))
			fmt.Fprintf(r.p.Out, "Can afford: %v\n", res.CanAfford)
			if res.Message != "" {
				fmt.Fprintf(r.p.Out, "\n%s\n", output.Sanitize(res.Message))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&tool, "tool", "", "tool: create_image, edit_image, create_video, promote_video_draft, generate_voiceover, create_audio, create_talking_avatar")
	cmd.Flags().StringVarP(&model, "model", "m", "", "Studio product_id or concrete model_id")
	cmd.Flags().StringVar(&capability, "capability", "", "capability for multi-capability models (e.g. t2a, v2a, dubbing, separation)")
	cmd.Flags().StringVar(&variant, "variant", "", "model variant (standard, lite, hd, saver)")
	cmd.Flags().StringVar(&tier, "tier", "", "video tier (fast, cinema, long, draft)")
	cmd.Flags().IntVar(&duration, "duration", 0, "video, audio, or avatar duration in seconds")
	cmd.Flags().StringVar(&resolution, "resolution", "", "resolution (480p, 720p, 1080p, 4k)")
	cmd.Flags().StringVar(&videoAssetID, "video-asset-id", "", "saved video asset_id for create_audio v2a/dubbing quote")
	cmd.Flags().StringVar(&audioAssetID, "audio-asset-id", "", "saved audio asset_id for create_audio separation quote")
	cmd.Flags().IntVarP(&n, "n", "n", 0, "number of images")
	return cmd
}

func (a *App) newBalanceCmd(flags *globalFlags) *cobra.Command {
	var openBilling bool
	cmd := &cobra.Command{
		Use:   "balance",
		Short: "Show available credits and current ModelPod plan",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			c, base, err := r.client()
			if err != nil {
				return err
			}
			if openBilling {
				web, err := r.webURL(base)
				if err != nil {
					return err
				}
				billingURL := web + "/app?tab=billing"
				if r.app.OpenBrowser != nil {
					if err := r.app.OpenBrowser(billingURL); err != nil {
						r.p.Statusf("Open %s in your browser to manage billing.", billingURL)
					} else {
						r.p.Statusf("Opening %s...", billingURL)
					}
				}
				if r.p.JSON {
					return r.p.WriteJSON(map[string]string{"billing_url": billingURL})
				}
				return nil
			}

			est, err := c.EstimateCredits(cmd.Context(), api.EstimateCreditsInput{Tool: "create_image"})
			if err != nil {
				return err
			}
			caps, _ := c.ListCapabilities(cmd.Context(), "image")
			usd := float64(est.AvailableCredits) / config.CreditsPerUSD
			if r.p.JSON {
				return r.p.WriteJSON(map[string]any{
					"available_credits": est.AvailableCredits,
					"available_usd":     usd,
					"plan_summary":      caps.PlanSummary,
				})
			}
			fmt.Fprintf(r.p.Out, "Available: %s\n", formatCreditsAndUSD(est.AvailableCredits, usd))
			if caps.PlanSummary != "" {
				fmt.Fprintf(r.p.Out, "Plan:      %s\n", output.Sanitize(caps.PlanSummary))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&openBilling, "open", false, "open the ModelPod billing console in your browser")
	return cmd
}

func containsIgnoreCase(items []string, needle string) bool {
	for _, s := range items {
		if strings.EqualFold(s, needle) {
			return true
		}
	}
	return false
}
