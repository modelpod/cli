package exitcode

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

type stubCoder int

func (s stubCoder) Error() string { return "coded" }
func (s stubCoder) ExitCode() int { return int(s) }

func TestFrom(t *testing.T) {
	if got := From(nil); got != OK {
		t.Fatalf("From(nil) = %d, want %d", got, OK)
	}
	if got := From(New(Billing, "over cap")); got != Billing {
		t.Fatalf("From(Billing) = %d, want %d", got, Billing)
	}
	if got := From(fmt.Errorf("wrap: %w", stubCoder(RateLimit))); got != RateLimit {
		t.Fatalf("From(Coder) = %d, want %d", got, RateLimit)
	}
	if got := From(fmt.Errorf("wait: %w", context.DeadlineExceeded)); got != Timeout {
		t.Fatalf("From(DeadlineExceeded) = %d, want %d", got, Timeout)
	}
	if got := From(errors.New("boom")); got != General {
		t.Fatalf("From(plain) = %d, want %d", got, General)
	}
	if Wrap(Auth, nil) != nil {
		t.Fatal("Wrap(Auth, nil) != nil")
	}
}
