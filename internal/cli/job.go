package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/modelpod/cli/internal/api"
	"github.com/modelpod/cli/internal/exitcode"
	"github.com/modelpod/cli/internal/media"
	"github.com/modelpod/cli/internal/output"
)

func (a *App) newJobCmd(flags *globalFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "job",
		Short: "Inspect or wait for asynchronous generation jobs",
	}

	getCmd := &cobra.Command{
		Use:   "get <job-id>",
		Short: "Check the current status of a job",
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
			res, err := c.CheckJob(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return r.renderJobResult(cmd.Context(), res, false)
		},
	}

	waitCmd := &cobra.Command{
		Use:   "wait <job-id>",
		Short: "Poll a job until completion and optionally download assets (-o)",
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
			res, err := r.waitJob(cmd.Context(), c, args[0], 5*time.Second)
			if err != nil {
				return err
			}
			return r.renderJobResult(cmd.Context(), res, true)
		},
	}

	cmd.AddCommand(getCmd, waitCmd)
	return cmd
}

func (r *runtime) waitJob(ctx context.Context, c *api.Client, jobID string, defaultInterval time.Duration) (api.CheckJobOutput, error) {
	waitCtx := ctx
	var cancel context.CancelFunc
	if r.flags.timeout > 0 {
		waitCtx, cancel = context.WithTimeout(ctx, r.flags.timeout)
		defer cancel()
	}
	interval := defaultInterval
	if r.app.PollInterval > 0 {
		interval = r.app.PollInterval
	}

	for {
		res, err := c.CheckJob(waitCtx, jobID)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return api.CheckJobOutput{}, exitcode.New(exitcode.Timeout, "timed out waiting for job %s (the job is still running; resume with `modelpod job wait %s`)", jobID, jobID)
			}
			return api.CheckJobOutput{}, err
		}
		status := strings.ToLower(res.Status)
		switch status {
		case "completed", "succeeded":
			return res, nil
		case "failed", "canceled", "cancelled":
			msg := res.ErrorMessage
			if msg == "" {
				msg = res.Message
			}
			if msg == "" {
				msg = fmt.Sprintf("job %s failed", jobID)
			}
			if res.Refunded {
				msg += " (credits refunded automatically)"
			}
			return res, &api.Error{
				Code:    "job_failed",
				Message: msg,
				JobID:   jobID,
			}
		default:
			if res.Progress > 0 {
				r.p.Statusf("Job %s: %s (%d%%)...", jobID, status, res.Progress)
			} else {
				r.p.Statusf("Job %s: %s...", jobID, status)
			}
		}

		timer := time.NewTimer(interval)
		select {
		case <-waitCtx.Done():
			timer.Stop()
			if errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
				return api.CheckJobOutput{}, exitcode.New(exitcode.Timeout, "timed out waiting for job %s (the job is still running; resume with `modelpod job wait %s`)", jobID, jobID)
			}
			return api.CheckJobOutput{}, waitCtx.Err()
		case <-timer.C:
		}
	}
}

func (r *runtime) renderJobResult(ctx context.Context, res api.CheckJobOutput, downloadIfRequested bool) error {
	if downloadIfRequested && r.flags.output != "" && len(res.Assets) > 0 {
		dl := r.downloader()
		dlCtx, cancel := context.WithTimeout(ctx, media.DownloadTimeout)
		defer cancel()
		for i := range res.Assets {
			if res.Assets[i].URL == "" {
				continue
			}
			saved, err := dl.Save(dlCtx, res.Assets[i].URL, r.flags.output, res.JobID, i+1)
			if err != nil {
				return err
			}
			res.Assets[i].Path = saved
		}
	}

	if r.p.JSON {
		return r.p.WriteJSON(res)
	}
	fmt.Fprintf(r.p.Out, "Job:     %s\n", output.SanitizeLine(res.JobID))
	fmt.Fprintf(r.p.Out, "Status:  %s\n", output.SanitizeLine(res.Status))
	if res.Model != "" {
		fmt.Fprintf(r.p.Out, "Model:   %s\n", output.SanitizeLine(res.Model))
	}
	if res.CreditsCharged > 0 {
		fmt.Fprintf(r.p.Out, "Charged: %s\n", formatCreditsAndUSD(res.CreditsCharged, 0))
	}
	if res.Refunded {
		fmt.Fprintf(r.p.Out, "Refund:  credits refunded automatically\n")
	}
	if len(res.Assets) > 0 {
		fmt.Fprintln(r.p.Out)
		rows := make([][]string, 0, len(res.Assets))
		for _, a := range res.Assets {
			loc := a.URL
			if a.Path != "" {
				loc = a.Path
			}
			kind := a.Type
			if a.Layer != "" {
				kind = fmt.Sprintf("%s (%s)", a.Type, a.Layer)
			}
			rows = append(rows, []string{a.AssetID, kind, loc})
		}
		r.p.Table([]string{"ASSET ID", "TYPE", "OUTPUT"}, rows)
	}
	return nil
}
