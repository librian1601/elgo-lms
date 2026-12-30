package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogFileRotates(t *testing.T) {
	t.Parallel()
	name := filepath.Join(t.TempDir(), "server.log")
	write := func(l *logFile, line string) {
		t.Helper()
		if n, err := l.Write([]byte(line)); n != len(line) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", line, n, err)
		}
	}
	want := func(suffix, content string) {
		t.Helper()
		got, err := os.ReadFile(name + suffix)
		if err != nil || string(got) != content {
			t.Errorf("%s = %q, %v, want %q", suffix, got, err, content)
		}
	}
	log, err := openLogFile(name, 10)
	if err != nil {
		t.Fatal(err)
	}
	write(log, "12345\n")
	if err = log.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = log.Write([]byte("late")); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("Write after Close: %v", err)
	}

	// A restart goes on with the file and knows how full it is.
	if log, err = openLogFile(name, 10); err != nil {
		t.Fatal(err)
	}
	write(log, "abc\n")
	want("", "12345\nabc\n")
	write(log, "second\n")
	want(".1", "12345\nabc\n")
	write(log, strings.Repeat("x", 30))
	want(".1", "second\n")
	want("", strings.Repeat("x", 30))

	// A log that cannot be renamed goes on growing.
	if err = os.Remove(name + ".1"); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(name+".1", "in the way"), 0o750); err != nil {
		t.Fatal(err)
	}
	write(log, "more")
	want("", strings.Repeat("x", 30)+"more")
	if err = log.Close(); err != nil {
		t.Fatal(err)
	}
}
