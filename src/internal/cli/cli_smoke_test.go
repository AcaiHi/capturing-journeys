package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestCLIVersionAndHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Run([]string{"--version"}, "v2.0.0-test", &out, &errOut); code != 0 {
		t.Fatalf("expected exit 0, got %d (%s)", code, errOut.String())
	}
	if !strings.Contains(out.String(), "journey-ctl v2.0.0-test") {
		t.Fatalf("unexpected version output: %q", out.String())
	}

	out.Reset()
	errOut.Reset()
	if code := Run([]string{"--help"}, "v2.0.0-test", &out, &errOut); code != 0 {
		t.Fatalf("expected exit 0 for help, got %d", code)
	}
	if !strings.Contains(out.String(), "journey-ctl sync") {
		t.Fatalf("unexpected help output: %q", out.String())
	}
}
