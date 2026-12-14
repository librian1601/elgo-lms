package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestHandleCLIVersion(t *testing.T) {
	t.Parallel()

	for _, arg := range []string{"--version", "-version"} {
		t.Run(arg, func(t *testing.T) {
			t.Parallel()
			var out, errOut bytes.Buffer
			code, handled := handleCLI([]string{arg}, &out, &errOut)
			if !handled || code != 0 {
				t.Fatalf("handleCLI(%q) = (%d, %v), want (0, true)", arg, code, handled)
			}
			got := strings.TrimSpace(out.String())
			if got != versionLine() {
				t.Errorf("output = %q, want %q", got, versionLine())
			}
		})
	}

	var out, errOut bytes.Buffer
	if code, handled := handleCLI(nil, &out, &errOut); handled || code != 0 {
		t.Errorf("handleCLI(nil) = (%d, %v), want (0, false)", code, handled)
	}
}

func TestHandleCLIMigrateUsage(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"migrate"}, {"migrate", "down"}, {"migrate", "up", "extra"}} {
		var out, errOut bytes.Buffer
		code, handled := handleCLI(args, &out, &errOut)
		if !handled || code != 2 || !strings.Contains(errOut.String(), "usage: elgo-lms migrate <up|status>") {
			t.Errorf("handleCLI(%v) = (%d, %v, stderr=%q), want (2, true, usage)", args, code, handled, errOut.String())
		}
	}
}
