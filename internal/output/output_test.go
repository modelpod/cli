package output

import (
	"bytes"
	"strings"
	"testing"
)

func TestSanitize(t *testing.T) {
	in := "\x1b[31mred\x1b[0m \x1b]8;;https://evil.test\x07link\x1b]8;;\x07 \u202eevil.exe\nline2"
	got := Sanitize(in)
	if strings.Contains(got, "\x1b") || strings.Contains(got, "\u202e") {
		t.Fatalf("Sanitize left control chars: %q", got)
	}
	if !strings.Contains(got, "red") || !strings.Contains(got, "line2") {
		t.Fatalf("Sanitize stripped normal text: %q", got)
	}
	line := SanitizeLine("a\nb\tc")
	if line != "a b c" {
		t.Fatalf("SanitizeLine = %q, want %q", line, "a b c")
	}
}

func TestPrinterJSONAndTable(t *testing.T) {
	var out, errBuf bytes.Buffer
	f := false
	p := NewPrinter(&out, &errBuf, true, false, true, &f)
	if err := p.WriteJSON(map[string]string{"ok": "yes"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"ok": "yes"`) {
		t.Fatalf("unexpected json: %s", out.String())
	}

	out.Reset()
	p.Table([]string{"COL1", "COL2"}, [][]string{{"a\x1b[31m", "b\nc"}})
	if strings.Contains(out.String(), "\x1b") || !strings.Contains(out.String(), "b c") {
		t.Fatalf("unexpected table: %q", out.String())
	}
}
