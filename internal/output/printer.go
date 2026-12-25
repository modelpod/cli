package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"golang.org/x/term"
)

// Printer writes structured JSON or sanitized human output.
type Printer struct {
	Out         io.Writer
	Err         io.Writer
	JSON        bool
	Quiet       bool
	NoColor     bool
	interactive *bool
}

// NewPrinter creates a Printer bound to out and err.
func NewPrinter(out, err io.Writer, jsonMode, quiet, noColor bool, interactive *bool) *Printer {
	if os.Getenv("NO_COLOR") != "" {
		noColor = true
	}
	return &Printer{
		Out:         out,
		Err:         err,
		JSON:        jsonMode,
		Quiet:       quiet,
		NoColor:     noColor,
		interactive: interactive,
	}
}

// Interactive reports whether stdout/stderr are attached to a terminal.
func (p *Printer) Interactive() bool {
	if p.interactive != nil {
		return *p.interactive
	}
	f, ok := p.Err.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

// WriteJSON emits exactly one JSON document to stdout.
func (p *Printer) WriteJSON(v any) error {
	enc := json.NewEncoder(p.Out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// Statusf writes progress messages to stderr unless --quiet is set.
func (p *Printer) Statusf(format string, args ...any) {
	if p.Quiet {
		return
	}
	fmt.Fprintf(p.Err, Sanitize(format)+"\n", args...)
}

// Warnf writes a warning to stderr.
func (p *Printer) Warnf(format string, args ...any) {
	msg := Sanitize(fmt.Sprintf(format, args...))
	fmt.Fprintf(p.Err, "warning: %s\n", msg)
}

// Table writes a tab-aligned table with sanitized single-line cells.
func (p *Printer) Table(headers []string, rows [][]string) {
	tw := tabwriter.NewWriter(p.Out, 0, 2, 2, ' ', 0)
	if len(headers) > 0 {
		h := make([]string, len(headers))
		for i, cell := range headers {
			h[i] = SanitizeLine(cell)
		}
		fmt.Fprintln(tw, strings.Join(h, "\t"))
	}
	for _, row := range rows {
		r := make([]string, len(row))
		for i, cell := range row {
			r[i] = SanitizeLine(cell)
		}
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	_ = tw.Flush()
}
