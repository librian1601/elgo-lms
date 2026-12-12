package installer

import (
	"fmt"
	"io"
	"strings"
)

// PrintBanner tells the operator where the installer is and which token it
// wants. A token from ELGO_SETUP_TOKEN is not repeated: the operator chose it.
func PrintBanner(w io.Writer, installURL, token string, fromEnv bool) error {
	shown := token
	if fromEnv {
		shown = "the value of ELGO_SETUP_TOKEN"
	}
	rule := strings.Repeat("=", 72)
	_, err := fmt.Fprintf(w, "\n%s\n"+
		"  elgo-lms is not installed yet: the server runs in Setup Mode.\n\n"+
		"  Open the web installer:  %s\n"+
		"  Setup token:             %s\n\n"+
		"  Every API route but the installer answers 503 until the\n"+
		"  installation completes. A restart generates a new token.\n"+
		"%s\n\n", rule, installURL, shown, rule)
	if err != nil {
		return fmt.Errorf("installer.PrintBanner: %w", err)
	}
	return nil
}
