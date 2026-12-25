package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/modelpod/cli/internal/auth"
	"github.com/modelpod/cli/internal/exitcode"
)

func (a *App) newAuthCmd(flags *globalFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Authenticate with ModelPod",
	}
	cmd.AddCommand(
		a.newAuthLoginCmd(flags),
		a.newAuthStatusCmd(flags),
		a.newAuthLogoutCmd(flags),
	)
	return cmd
}

func (a *App) newAuthLoginCmd(flags *globalFlags) *cobra.Command {
	var withAPIKey bool
	var noBrowser bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Sign in via browser OAuth 2.1 PKCE or store a personal API key",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			base, err := r.baseURL()
			if err != nil {
				return err
			}
			if withAPIKey {
				return r.loginWithAPIKey(cmd.Context(), base)
			}
			return r.loginWithOAuth(cmd.Context(), base, noBrowser)
		},
	}
	cmd.Flags().BoolVar(&withAPIKey, "with-api-key", false, "read a ModelPod API key (mp_key_...) from stdin or hidden prompt")
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "print the sign-in URL instead of opening the browser")
	return cmd
}

func (r *runtime) loginWithAPIKey(ctx context.Context, base string) error {
	var key string
	if f, ok := r.app.In.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(r.app.Err, "Enter ModelPod API key (mp_key_...): ")
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(r.app.Err)
		if err != nil {
			return fmt.Errorf("read API key: %w", err)
		}
		key = strings.TrimSpace(string(b))
	} else {
		line, err := bufio.NewReader(r.app.In).ReadString('\n')
		if err != nil && len(line) == 0 {
			return exitcode.New(exitcode.Validation, "no API key provided on stdin")
		}
		key = strings.TrimSpace(line)
	}
	if key == "" {
		return exitcode.New(exitcode.Validation, "API key cannot be empty")
	}
	if !strings.HasPrefix(key, "mp_key_") {
		r.p.Warnf("ModelPod API keys normally start with \"mp_key_\"; saving anyway")
	}
	if err := r.store.Save(base, auth.Credential{APIKey: key}); err != nil {
		return err
	}
	if !r.store.KeychainAvailable {
		r.p.Warnf("system keychain unavailable; stored credentials with mode 0600 at %s", r.store.Path())
	}

	if r.p.JSON {
		return r.p.WriteJSON(map[string]any{
			"status":  "authenticated",
			"method":  "api_key",
			"host":    base,
			"storage": r.store.Backend(),
			"secret":  auth.MaskToken(key),
		})
	}
	fmt.Fprintf(r.p.Out, "Saved API key (%s) for %s in %s.\n", auth.MaskToken(key), base, r.store.Backend())
	_ = ctx
	return nil
}

func (r *runtime) loginWithOAuth(ctx context.Context, base string, noBrowser bool) error {
	pkce, err := auth.NewPKCE()
	if err != nil {
		return err
	}
	state, err := auth.NewState()
	if err != nil {
		return err
	}
	ln, err := auth.Listen(state)
	if err != nil {
		return err
	}
	defer ln.Close()

	oc := &auth.OAuthClient{BaseURL: base, HTTP: r.app.HTTPClient}
	clientID, err := oc.RegisterPublicClient(ctx, ln.RedirectURI())
	if err != nil {
		return exitcode.Wrap(exitcode.Auth, err)
	}
	authURL := auth.AuthorizeURL(base, clientID, ln.RedirectURI(), state, pkce)

	if noBrowser || r.app.OpenBrowser == nil {
		r.p.Statusf("Open this URL in your browser to sign in:\n  %s", authURL)
	} else if err := r.app.OpenBrowser(authURL); err != nil {
		r.p.Statusf("Could not open browser automatically. Open this URL to sign in:\n  %s", authURL)
	} else {
		r.p.Statusf("Opening browser to sign in to %s...", base)
		r.p.Statusf("If the browser did not open, visit:\n  %s", authURL)
	}

	waitCtx, cancel := context.WithTimeout(ctx, auth.LoginTimeout)
	defer cancel()
	code, err := ln.Wait(waitCtx)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return exitcode.New(exitcode.Timeout, "sign-in timed out after %s", auth.LoginTimeout)
		}
		return exitcode.Wrap(exitcode.Auth, err)
	}

	tok, err := oc.ExchangeCode(ctx, clientID, code, ln.RedirectURI(), pkce.Verifier)
	if err != nil {
		return exitcode.Wrap(exitcode.Auth, err)
	}
	cred := auth.Credential{
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		TokenType:    tok.TokenType,
		ClientID:     clientID,
		Resource:     auth.MCPResource(base),
		Scope:        tok.Scope,
	}
	if tok.ExpiresIn > 0 {
		cred.ExpiresAt = time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	}
	if err := r.store.Save(base, cred); err != nil {
		return err
	}
	if !r.store.KeychainAvailable {
		r.p.Warnf("system keychain unavailable; stored credentials with mode 0600 at %s", r.store.Path())
	}

	if r.p.JSON {
		return r.p.WriteJSON(map[string]any{
			"status":     "authenticated",
			"method":     "oauth",
			"host":       base,
			"storage":    r.store.Backend(),
			"client_id":  clientID,
			"expires_at": cred.ExpiresAt,
		})
	}
	fmt.Fprintf(r.p.Out, "Signed in to %s (stored in %s).\n", base, r.store.Backend())
	return nil
}

func (a *App) newAuthStatusCmd(flags *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show active authentication state",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			base, err := r.baseURL()
			if err != nil {
				return err
			}
			if envKey := strings.TrimSpace(os.Getenv(auth.EnvAPIKey)); envKey != "" {
				out := map[string]any{
					"authenticated": true,
					"source":        string(auth.SourceEnv),
					"host":          base,
					"secret":        auth.MaskToken(envKey),
				}
				if r.p.JSON {
					return r.p.WriteJSON(out)
				}
				fmt.Fprintf(r.p.Out, "Authenticated via %s (%s) for %s\n", auth.EnvAPIKey, auth.MaskToken(envKey), base)
				return nil
			}
			cred, err := r.store.Get(base)
			if errors.Is(err, auth.ErrNoCredential) {
				if r.p.JSON {
					return r.p.WriteJSON(map[string]any{
						"authenticated": false,
						"source":        string(auth.SourceNone),
						"host":          base,
						"storage":       r.store.Backend(),
					})
				}
				fmt.Fprintf(r.p.Out, "Not signed in to %s. Run `modelpod auth login` or set %s.\n", base, auth.EnvAPIKey)
				return nil
			}
			if err != nil {
				return err
			}
			method := "oauth"
			if cred.IsAPIKey() {
				method = "api_key"
			}
			out := map[string]any{
				"authenticated": true,
				"source":        method,
				"host":          base,
				"storage":       r.store.Backend(),
				"secret":        cred.Mask(),
			}
			if !cred.ExpiresAt.IsZero() {
				out["expires_at"] = cred.ExpiresAt
			}
			if r.p.JSON {
				return r.p.WriteJSON(out)
			}
			fmt.Fprintf(r.p.Out, "Authenticated (%s, %s) for %s [storage: %s]\n", method, cred.Mask(), base, r.store.Backend())
			return nil
		},
	}
}

func (a *App) newAuthLogoutCmd(flags *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Revoke tokens on the server and remove stored credentials",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			base, err := r.baseURL()
			if err != nil {
				return err
			}
			cred, getErr := r.store.Get(base)
			var revokeWarn string
			if getErr == nil && !cred.IsAPIKey() {
				oc := &auth.OAuthClient{BaseURL: base, HTTP: r.app.HTTPClient}
				if err := oc.Revoke(cmd.Context(), cred.ClientID, cred.RefreshToken, "refresh_token"); err != nil {
					revokeWarn = err.Error()
				}
				if err := oc.Revoke(cmd.Context(), cred.ClientID, cred.AccessToken, "access_token"); err != nil && revokeWarn == "" {
					revokeWarn = err.Error()
				}
			}
			if err := r.store.Delete(base); err != nil {
				return err
			}
			if revokeWarn != "" {
				web, _ := r.webURL(base)
				r.p.Warnf("removed local credentials, but server revocation failed (%s); revoke the session in %s/app", revokeWarn, web)
			}
			if r.p.JSON {
				return r.p.WriteJSON(map[string]any{
					"status":  "logged_out",
					"host":    base,
					"warning": revokeWarn,
				})
			}
			fmt.Fprintf(r.p.Out, "Signed out of %s.\n", base)
			return nil
		},
	}
}
