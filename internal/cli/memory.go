package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/modelpod/cli/internal/api"
	"github.com/modelpod/cli/internal/exitcode"
	"github.com/modelpod/cli/internal/output"
)

func (a *App) newAssetsCmd(flags *globalFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "assets",
		Short: "Search and reuse saved ModelPod assets across sessions",
	}

	var assetType, tag, since string
	var limit int
	searchCmd := &cobra.Command{
		Use:   "search [query]",
		Short: "Search previously generated images, videos, and voiceovers",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			query := ""
			if len(args) == 1 {
				query = args[0]
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			res, err := c.SearchAssets(cmd.Context(), api.SearchAssetsInput{
				Query: query,
				Type:  assetType,
				Tag:   tag,
				Since: since,
				Limit: limit,
			})
			if err != nil {
				return err
			}
			if r.p.JSON {
				return r.p.WriteJSON(res)
			}
			if len(res.Assets) == 0 {
				fmt.Fprintln(r.p.Out, "No assets found.")
				return nil
			}
			rows := make([][]string, 0, len(res.Assets))
			for _, it := range res.Assets {
				rows = append(rows, []string{it.AssetID, it.Type, it.Title, it.CreatedAt, it.URL})
			}
			r.p.Table([]string{"ASSET ID", "TYPE", "TITLE", "CREATED", "URL"}, rows)
			return nil
		},
	}
	searchCmd.Flags().StringVar(&assetType, "type", "", "modality filter: image, video, audio")
	searchCmd.Flags().StringVar(&tag, "tag", "", "tag filter")
	searchCmd.Flags().StringVar(&since, "since", "", "ISO-8601 start date (e.g. 2026-12-01)")
	searchCmd.Flags().IntVar(&limit, "limit", 20, "max results (1-50)")

	cmd.AddCommand(searchCmd)
	return cmd
}

func (a *App) newCharactersCmd(flags *globalFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "characters",
		Short: "Manage persistent Characters, mascots, and SKU product cards",
	}

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List saved Characters and slot usage",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			res, err := c.ListCharacters(cmd.Context())
			if err != nil {
				return err
			}
			if r.p.JSON {
				return r.p.WriteJSON(res)
			}
			slots := fmt.Sprintf("%d/%d", res.UsedSlots, res.MaxSlots)
			if res.MaxSlots < 0 {
				slots = fmt.Sprintf("%d/unlimited", res.UsedSlots)
			}
			fmt.Fprintf(r.p.Out, "Slots: %s\n\n", slots)
			if len(res.Characters) == 0 {
				fmt.Fprintln(r.p.Out, "No characters saved yet.")
				return nil
			}
			rows := make([][]string, 0, len(res.Characters))
			for _, ch := range res.Characters {
				rows = append(rows, []string{
					ch.CharacterID,
					ch.Name,
					ch.DefaultVoice,
					fmt.Sprintf("%d", len(ch.ReferenceAssetIDs)),
					ch.Description,
				})
			}
			r.p.Table([]string{"CHARACTER ID", "NAME", "VOICE", "REFS", "DESCRIPTION"}, rows)
			return nil
		},
	}

	var id, name, desc, voice string
	var refs []string
	saveCmd := &cobra.Command{
		Use:   "save",
		Short: "Create or update a persistent Character",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			if strings.TrimSpace(name) == "" {
				return exitcode.New(exitcode.Validation, "--name is required")
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			res, err := c.SaveCharacter(cmd.Context(), api.SaveCharacterInput{
				CharacterID:       id,
				Name:              name,
				Description:       desc,
				ReferenceAssetIDs: refs,
				DefaultVoice:      voice,
			})
			if err != nil {
				return err
			}
			if r.p.JSON {
				return r.p.WriteJSON(res)
			}
			fmt.Fprintf(r.p.Out, "Saved character %s (%s)\n", output.SanitizeLine(res.Name), output.SanitizeLine(res.CharacterID))
			return nil
		},
	}
	saveCmd.Flags().StringVar(&id, "id", "", "existing character_id to update in place")
	saveCmd.Flags().StringVar(&name, "name", "", "character, mascot, or product name (required)")
	saveCmd.Flags().StringVar(&desc, "description", "", "appearance, outfit, or product details")
	saveCmd.Flags().StringSliceVar(&refs, "ref", nil, "reference asset_id(s) or image URL(s)")
	saveCmd.Flags().StringVar(&voice, "voice", "", "default TTS voice")

	cmd.AddCommand(listCmd, saveCmd)
	return cmd
}

func (a *App) newBrandKitCmd(flags *globalFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "brand-kit",
		Short: "Manage persistent Brand Kits (colors, typography, logo, negative rules)",
	}

	getCmd := &cobra.Command{
		Use:   "get [brand-kit-id]",
		Short: "Fetch the default Brand Kit or a specific ID",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			id := ""
			if len(args) == 1 {
				id = args[0]
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			res, err := c.GetBrandKit(cmd.Context(), id)
			if err != nil {
				return err
			}
			if r.p.JSON {
				return r.p.WriteJSON(res)
			}
			fmt.Fprintf(r.p.Out, "ID:          %s\n", output.SanitizeLine(res.BrandKitID))
			fmt.Fprintf(r.p.Out, "Name:        %s (default: %v)\n", output.SanitizeLine(res.Name), res.IsDefault)
			if res.DefaultAspectRatio != "" {
				fmt.Fprintf(r.p.Out, "Aspect:      %s\n", output.SanitizeLine(res.DefaultAspectRatio))
			}
			if res.TypographyStyle != "" {
				fmt.Fprintf(r.p.Out, "Typography:  %s\n", output.SanitizeLine(res.TypographyStyle))
			}
			if res.StyleGuidelines != "" {
				fmt.Fprintf(r.p.Out, "Guidelines:  %s\n", output.Sanitize(res.StyleGuidelines))
			}
			if res.NegativeRules != "" {
				fmt.Fprintf(r.p.Out, "Negative:    %s\n", output.Sanitize(res.NegativeRules))
			}
			return nil
		},
	}

	var id, name, typography, logoAssetID, style, negative, aspect string
	var colors []string
	var isDefault bool
	saveCmd := &cobra.Command{
		Use:   "save",
		Short: "Create or update a persistent Brand Kit",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			if strings.TrimSpace(name) == "" {
				return exitcode.New(exitcode.Validation, "--name is required")
			}
			colorMap := map[string]any{}
			for _, pair := range colors {
				k, v, ok := strings.Cut(pair, "=")
				if !ok || strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
					return exitcode.New(exitcode.Validation, "invalid --color %q (expected key=value, e.g. primary=#191918)", pair)
				}
				colorMap[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
			c, _, err := r.client()
			if err != nil {
				return err
			}
			res, err := c.SaveBrandKit(cmd.Context(), api.SaveBrandKitInput{
				BrandKitID:         id,
				Name:               name,
				Colors:             colorMap,
				TypographyStyle:    typography,
				LogoAssetID:        logoAssetID,
				StyleGuidelines:    style,
				NegativeRules:      negative,
				DefaultAspectRatio: aspect,
				IsDefault:          isDefault,
			})
			if err != nil {
				return err
			}
			if r.p.JSON {
				return r.p.WriteJSON(res)
			}
			fmt.Fprintf(r.p.Out, "Saved Brand Kit %s (%s)\n", output.SanitizeLine(res.Name), output.SanitizeLine(res.BrandKitID))
			return nil
		},
	}
	saveCmd.Flags().StringVar(&id, "id", "", "existing brand_kit_id to update")
	saveCmd.Flags().StringVar(&name, "name", "", "brand name (required)")
	saveCmd.Flags().StringSliceVar(&colors, "color", nil, "brand color key=value pairs (e.g. primary=#191918,accent=#D97706)")
	saveCmd.Flags().StringVar(&typography, "typography", "", "typography mood or font guidance")
	saveCmd.Flags().StringVar(&logoAssetID, "logo-asset-id", "", "saved logo asset_id")
	saveCmd.Flags().StringVar(&style, "style", "", "visual style guidelines")
	saveCmd.Flags().StringVar(&negative, "negative", "", "negative rules / elements to avoid")
	saveCmd.Flags().StringVar(&aspect, "aspect", "", "default aspect ratio")
	saveCmd.Flags().BoolVar(&isDefault, "default", false, "mark as the default Brand Kit")

	cmd.AddCommand(getCmd, saveCmd)
	return cmd
}
