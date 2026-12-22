package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// standardError runs fn and returns what it wrote to standard error.
func standardError(t *testing.T, fn func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = writer
	defer func() { os.Stderr = previous }()
	fn()
	writer.Close()
	out, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestACommandNamesWhyTheDatabaseIsUnavailable(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "database")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	database := filepath.Join(directory, "kano.sqlite")
	if err := os.WriteFile(database, []byte(strings.Repeat("synthetic, not a database\n", 400)), 0o600); err != nil {
		t.Fatal(err)
	}
	code := 0
	out := standardError(t, func() { code = runSeed(database, false) })
	if code != 1 || !strings.HasPrefix(out, "kano-go: database unavailable: ") || !strings.Contains(out, "file is not a database") {
		t.Fatalf("exit=%d output=%q", code, out)
	}
	if strings.Contains(out, filepath.Dir(directory)) || strings.Count(out, "\n") != 1 {
		t.Fatalf("output=%q", out)
	}
}
