// Package cli wires the modelpod CLI commands.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/modelpod/cli/internal/api"
	"github.com/modelpod/cli/internal/auth"
	"github.com/modelpod/cli/internal/config"
	"github.com/modelpod/cli/internal/exitcode"
	"github.com/modelpod/cli/internal/media"
	"github.com/modelpod/cli/internal/output"
)

// Environment variables read by the CLI.
const (
	EnvBaseURL = "MODELPOD_BASE_URL"
	EnvWebURL  = "MODELPOD_WEB_URL"
)

// BuildInfo is stamped into the binary by GoReleaser ldflags.
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

// App represents one CLI invocation and exposes side-effect hooks for tests.
type App struct {
	In    io.Reader
	Out   io.Writer
	Err   io.Writer
	Build BuildInfo

	OpenBrowser    func(url string) error
	NewStore       func(dir string) *auth.Store
	HTTPClient     *http.Client
	DownloadClient *http.Client
	PollInterval   time.Duration
	RetryWait      time.Duration
	Interactive    *bool
}

// NewApp creates an App bound to standard process streams.
func NewApp(build BuildInfo) *App {
	return &App{
		In:          os.Stdin,
		Out:         os.Stdout,
		Err:         os.Stderr,
		Build:       build,
		OpenBrowser: openBrowser,
		NewStore:    auth.NewStore,
	}
}

type globalFlags struct {
	json       bool
	quiet      bool
	noColor    bool
	debug      bool
	noWait     bool
	yes        bool
	force      bool
	output     string
	maxCredits int64
	maxCost    float64
	timeout    time.Duration
}

type runtime struct {
	app    *App
	flags  *globalFlags
	cmd    *cobra.Command
	p      *output.Printer
	cfgDir string
	cfg    config.Config
	debug  *api.DebugLogger
	store  *auth.Store
}

// Run executes the CLI and returns the semantic exit code.
func (a *App) Run(ctx context.Context, args []string) int {
	api.Version = a.Build.Version
	flags := &globalFlags{maxCredits: -1, maxCost: -1}
	root := a.newRoot(flags)
	root.SetArgs(args)
	root.SetIn(a.In)
	root.SetOut(a.Out)
	root.SetErr(a.Err)

	err := root.ExecuteContext(ctx)
	if err == nil {
		return exitcode.OK
	}
	if isUnknownCommand(err) {
		// Never echo the unknown argument back (a user might have pasted a key).
		err = exitcode.New(exitcode.Usage, "unknown command. Run `modelpod --help` for the list of commands")
	}
	code := exitcode.From(err)
	a.printError(flags, args, err, code)
	return code
}

func (a *App) newRoot(flags *globalFlags) *cobra.Command {
	root := &cobra.Command{
		Use:           "modelpod",
		Short:         "AI creative studio CLI for ModelPod",
		Long:          "Generate photoreal images, transparent RGBA assets, 4K videos, 480p Draft-to-1080p renders, talking avatars, and voiceovers with persistent Characters and Brand Kits from the terminal.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	pf := root.PersistentFlags()
	pf.BoolVar(&flags.json, "json", false, "output a single JSON document to stdout")
	pf.BoolVar(&flags.quiet, "quiet", false, "suppress progress output on stderr")
	pf.BoolVar(&flags.noColor, "no-color", false, "disable colored output")
	pf.BoolVar(&flags.debug, "debug", false, "print redacted HTTP diagnostics to stderr")
	pf.BoolVar(&flags.noWait, "no-wait", false, "return job ID immediately without polling")
	pf.StringVarP(&flags.output, "output", "o", "", "directory to download generated assets into")
	pf.BoolVar(&flags.force, "force", false, "overwrite existing files when downloading")
	pf.Int64Var(&flags.maxCredits, "max-credits", -1, "hard spending cap in credits (refuses if estimate exceeds cap)")
	pf.Float64Var(&flags.maxCost, "max-cost", -1, "hard spending cap in USD (alias for --max-credits; 100 credits = $1.00)")
	pf.BoolVar(&flags.yes, "yes", false, "approve spending above threshold without prompting")
	pf.DurationVar(&flags.timeout, "timeout", 15*time.Minute, "maximum time to wait for async jobs")

	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return exitcode.New(exitcode.Usage, "invalid flag usage: %s", sanitizeFlagError(err))
	})

	root.AddCommand(
		a.newAuthCmd(flags),
		a.newConfigCmd(flags),
		a.newModelsCmd(flags),
		a.newCapabilitiesCmd(flags),
		a.newCostCmd(flags),
		a.newBalanceCmd(flags),
		a.newImageCmd(flags),
		a.newEditCmd(flags),
		a.newVideoCmd(flags),
		a.newVoiceoverCmd(flags),
		a.newAudioCmd(flags),
		a.newAvatarCmd(flags),
		a.newJobCmd(flags),
		a.newAssetsCmd(flags),
		a.newCharactersCmd(flags),
		a.newBrandKitCmd(flags),
		a.newVersionCmd(flags),
		a.newCompletionCmd(),
	)

	return root
}

func (a *App) initRuntime(cmd *cobra.Command, flags *globalFlags) (*runtime, error) {
	dir, err := config.Dir()
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(dir)
	if err != nil {
		return nil, exitcode.Wrap(exitcode.Validation, err)
	}
	jsonMode := flags.json
	if !cmd.Flags().Changed("json") && cfg.Defaults.Output == "json" {
		jsonMode = true
	}
	p := output.NewPrinter(a.Out, a.Err, jsonMode, flags.quiet, flags.noColor, a.Interactive)

	var dbg *api.DebugLogger
	if flags.debug {
		dbg = api.NewDebugLogger(a.Err)
	}
	newStore := a.NewStore
	if newStore == nil {
		newStore = auth.NewStore
	}
	return &runtime{
		app:    a,
		flags:  flags,
		cmd:    cmd,
		p:      p,
		cfgDir: dir,
		cfg:    cfg,
		debug:  dbg,
		store:  newStore(dir),
	}, nil
}

func (r *runtime) baseURL() (string, error) {
	u, err := config.NormalizeBaseURL(os.Getenv(EnvBaseURL))
	if err != nil {
		return "", exitcode.Wrap(exitcode.Validation, err)
	}
	return u, nil
}

func (r *runtime) webURL(base string) (string, error) {
	u, err := config.WebURL(base, os.Getenv(EnvWebURL))
	if err != nil {
		return "", exitcode.Wrap(exitcode.Validation, err)
	}
	return u, nil
}

func (r *runtime) client() (*api.Client, string, error) {
	base, err := r.baseURL()
	if err != nil {
		return nil, "", err
	}
	oc := &auth.OAuthClient{BaseURL: base, HTTP: r.app.HTTPClient}
	resolver := &auth.Resolver{BaseURL: base, Store: r.store, OAuth: oc}
	c := api.NewClient(base, resolver, r.debug)
	if r.app.HTTPClient != nil {
		c.HTTP = r.app.HTTPClient
	}
	if r.app.RetryWait > 0 {
		c.RetryWait = r.app.RetryWait
	}
	return c, base, nil
}

func (r *runtime) downloader() *media.Downloader {
	var d *media.Downloader
	if r.app.DownloadClient != nil {
		d = media.NewDownloaderWithClient(r.app.DownloadClient)
	} else {
		d = media.NewDownloader()
	}
	d.Force = r.flags.force
	return d
}

// maxCreditsCap resolves --max-credits and --max-cost into a single credit cap.
func (r *runtime) maxCreditsCap() (*int64, error) {
	hasCredits := r.cmd.Flags().Changed("max-credits")
	hasCost := r.cmd.Flags().Changed("max-cost")

	var capVal *int64
	if hasCredits {
		if r.flags.maxCredits < 0 {
			return nil, exitcode.New(exitcode.Validation, "--max-credits must be a non-negative integer")
		}
		v := r.flags.maxCredits
		capVal = &v
	}
	if hasCost {
		if math.IsNaN(r.flags.maxCost) || math.IsInf(r.flags.maxCost, 0) || r.flags.maxCost < 0 {
			return nil, exitcode.New(exitcode.Validation, "--max-cost must be a finite, non-negative number")
		}
		v := int64(math.Floor(r.flags.maxCost*config.CreditsPerUSD + 1e-9))
		if capVal == nil || v < *capVal {
			capVal = &v
		}
	}
	return capVal, nil
}

func (a *App) printError(flags *globalFlags, args []string, err error, code int) {
	jsonMode := flags.json || containsFlag(args, "--json")
	msg := output.Sanitize(err.Error())

	var apiErr *api.Error
	hasAPIErr := errors.As(err, &apiErr)

	if jsonMode {
		payload := map[string]any{
			"message":   msg,
			"exit_code": code,
		}
		if hasAPIErr {
			if apiErr.Code != "" {
				payload["code"] = apiErr.Code
			}
			if apiErr.HTTPStatus > 0 {
				payload["http_status"] = apiErr.HTTPStatus
			}
			if apiErr.JobID != "" {
				payload["job_id"] = apiErr.JobID
			}
		}
		enc := json.NewEncoder(a.Err)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(map[string]any{"error": payload})
		return
	}
	fmt.Fprintf(a.Err, "error: %s\n", msg)
}

func isUnknownCommand(err error) bool {
	return err != nil && strings.Contains(err.Error(), "unknown command")
}

func containsFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag || strings.HasPrefix(a, flag+"=") {
			return true
		}
	}
	return false
}

// sanitizeFlagError avoids repeating arbitrary flag values (which could be secrets).
func sanitizeFlagError(err error) string {
	msg := err.Error()
	if idx := strings.Index(msg, "invalid argument "); idx >= 0 {
		return "invalid argument for flag (run with --help for usage)"
	}
	return output.Sanitize(msg)
}

func formatCreditsAndUSD(credits int64, usd float64) string {
	if usd <= 0 && credits > 0 {
		usd = float64(credits) / config.CreditsPerUSD
	}
	return fmt.Sprintf("%d credits ($%.2f)", credits, usd)
}
