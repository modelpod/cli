package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/modelpod/cli/internal/config"
	"github.com/modelpod/cli/internal/exitcode"
	"github.com/modelpod/cli/internal/output"
)

type spendCheck struct {
	// estimateCredits is the estimated credits; nil when unavailable.
	estimateCredits *int64
	// availableCredits is the user's balance when known; nil otherwise.
	availableCredits *int64
	// canAfford reports whether the server said balance covers the estimate.
	canAfford *bool
	// threshold is spend.confirm_above_credits.
	threshold int64
	// maxCredits is the resolved --max-credits / --max-cost cap.
	maxCredits *int64
	// yes is --yes.
	yes bool
}

// guardSpend enforces ModelPod's credits-first spending guard so automated
// agents or scripts cannot run expensive video/avatar jobs unattended.
func guardSpend(ctx context.Context, p *output.Printer, in io.Reader, c spendCheck) error {
	if c.canAfford != nil && !*c.canAfford && c.estimateCredits != nil {
		avail := int64(0)
		if c.availableCredits != nil {
			avail = *c.availableCredits
		}
		return exitcode.New(exitcode.Billing,
			"insufficient credits: estimated %s, available %d credits",
			formatCreditsAndUSD(*c.estimateCredits, float64(*c.estimateCredits)/config.CreditsPerUSD), avail)
	}

	if c.maxCredits != nil {
		if c.estimateCredits == nil {
			return exitcode.New(exitcode.Billing, "cannot verify spending cap: the credit cost of this request could not be estimated")
		}
		if *c.estimateCredits > *c.maxCredits {
			return exitcode.New(exitcode.Billing,
				"estimated cost %s exceeds cap %s",
				formatCreditsAndUSD(*c.estimateCredits, 0),
				formatCreditsAndUSD(*c.maxCredits, 0))
		}
		return nil
	}

	if c.estimateCredits != nil && *c.estimateCredits <= c.threshold {
		return nil
	}
	if c.yes {
		if c.estimateCredits == nil {
			p.Warnf("the credit cost of this request could not be estimated; continuing because of --yes")
		}
		return nil
	}

	what := "This request has no credit estimate."
	if c.estimateCredits != nil {
		what = fmt.Sprintf("Estimated cost %s is above the confirmation threshold %s.",
			formatCreditsAndUSD(*c.estimateCredits, 0),
			formatCreditsAndUSD(c.threshold, 0))
	}
	if !p.Interactive() {
		return exitcode.New(exitcode.Billing,
			"%s Refusing to spend without confirmation: pass --yes to approve, or --max-credits <n> / --max-cost <usd> to set a cap", what)
	}
	ok, err := confirm(ctx, p, in, what+" Continue?")
	if err != nil {
		return err
	}
	if !ok {
		return exitcode.New(exitcode.Billing, "cancelled: spending was not confirmed")
	}
	return nil
}

func confirm(ctx context.Context, p *output.Printer, in io.Reader, question string) (bool, error) {
	fmt.Fprintf(p.Err, "%s [y/N] ", question)
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(in).ReadString('\n')
		answer <- line
	}()
	select {
	case <-ctx.Done():
		fmt.Fprintln(p.Err)
		return false, ctx.Err()
	case line := <-answer:
		if !strings.HasSuffix(line, "\n") {
			fmt.Fprintln(p.Err)
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
			return true, nil
		}
		return false, nil
	}
}
