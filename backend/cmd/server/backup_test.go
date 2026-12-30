package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code, handled := handleCLI(args, &out, &errOut)
	if !handled {
		t.Fatalf("handleCLI(%v) started the server", args)
	}
	return code, out.String(), errOut.String()
}

func TestBackupAndRestoreUsage(t *testing.T) {
	t.Setenv(passphraseEnv, "")
	for _, tt := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"backup"}, 2, "--output is required"},
		{[]string{"backup", "--output", "x.zip", "--config-mode", "open"}, 2, "--config-mode must be"},
		{[]string{"backup", "--output", "x.zip", "--config-mode", "encrypted"}, 2, passphraseEnv},
		{[]string{"backup", "--output", "x.zip", "--config", "does-not-exist.yaml"}, 1, "does-not-exist.yaml does not exist"},
		{[]string{"backup", "--output", "x.zip", "more"}, 2, `unexpected argument "more"`},
		{[]string{"backup", "--unknown"}, 2, "not defined"},
		{[]string{"backup", "--help"}, 0, "include-db-dump"},
		{[]string{"restore"}, 2, "--input is required"},
		{[]string{"restore", "--input", "does-not-exist.zip"}, 1, "does-not-exist.zip"},
		{[]string{"restore", "--help"}, 0, "restore-storage-dir"},
	} {
		if code, _, stderr := runCLI(t, tt.args...); code != tt.code || !strings.Contains(stderr, tt.want) {
			t.Errorf("%v = %d, %q, want %d and %q", tt.args, code, stderr, tt.code, tt.want)
		}
	}
}

// TestBackupAndRestoreCommands runs both commands as an operator does. Not
// parallel: the commands read the environment of the process.
func TestBackupAndRestoreCommands(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	const passphrase, jwtSecret = "a passphrase for the test", "jwt-secret-of-the-test-0123456789-0123456789"
	dir := t.TempDir()
	uploads := filepath.Join(dir, "uploads")
	configFile, archive := filepath.Join(dir, "elgo.yaml"), filepath.Join(dir, "backup.zip")
	content := "app:\n  frontend_origin: http://localhost:8080\ndatabase:\n  url: " + databaseURL + "\nredis:\n  addr: 127.0.0.1:6379\n" +
		"jwt:\n  secret: " + jwtSecret + "\nstorage:\n  local_dir: " + uploads + "\n"
	if err := os.WriteFile(configFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(uploads, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploads, "logo.png"), []byte("logo"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STORAGE_LOCAL_DIR", uploads)
	t.Setenv(passphraseEnv, passphrase)

	code, stdout, stderr := runCLI(t, "backup", "--config", configFile, "--output", archive, "--config-mode", "encrypted", "--include-local-storage")
	if code != 0 || !strings.Contains(stdout, "configuration: encrypted") || !strings.Contains(stdout, "1 in local storage, 4 bytes (content included)") ||
		!strings.Contains(stdout, "STORAGE_LOCAL_DIR") {
		t.Fatalf("backup = %d\n%s\n%s", code, stdout, stderr)
	}
	restoredConfig, restoredFiles := filepath.Join(dir, "restored.yaml"), filepath.Join(dir, "restored")
	target := []string{"restore", "--input", archive, "--config-out", restoredConfig, "--restore-storage-dir", restoredFiles}
	code, stdout, stderr = runCLI(t, append(target, "--dry-run")...)
	if code != 0 || !strings.Contains(stdout, "nothing was changed") || !strings.Contains(stdout, restoredConfig) {
		t.Fatalf("dry run = %d\n%s\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(restoredConfig); err == nil {
		t.Fatal("the dry run wrote the configuration")
	}
	if code, stdout, stderr = runCLI(t, target...); code != 0 || !strings.Contains(stdout, "restored:") {
		t.Fatalf("restore = %d\n%s\n%s", code, stdout, stderr)
	}
	if got, err := os.ReadFile(restoredConfig); err != nil || string(got) != content {
		t.Errorf("restored %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(restoredFiles, "logo.png")); err != nil || string(got) != "logo" {
		t.Errorf("restored %q, %v", got, err)
	}
	// A second time nothing may be replaced.
	if code, stdout, stderr = runCLI(t, target...); code != 1 || !strings.Contains(stderr, "--force") || !strings.Contains(stdout, "[not possible]") {
		t.Errorf("second restore = %d\n%s\n%s", code, stdout, stderr)
	}

	redacted := filepath.Join(dir, "redacted.zip")
	if code, _, stderr = runCLI(t, "backup", "--config", configFile, "--output", redacted); code != 0 {
		t.Fatalf("backup = %d, %s", code, stderr)
	}
	code, stdout, _ = runCLI(t, "restore", "--input", redacted, "--config-out", filepath.Join(dir, "again.yaml"))
	if code != 0 || !strings.Contains(stdout, "WARNING") || strings.Contains(stdout, jwtSecret) {
		t.Errorf("restore of a redacted archive = %d\n%s", code, stdout)
	}
}
