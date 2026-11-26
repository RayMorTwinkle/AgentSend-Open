package logview

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLastLines(t *testing.T) {
	tests := []struct {
		name string
		in   string
		n    int
		want string
	}{
		{"fewer lines than asked", "a\nb\n", 5, "a\nb\n"},
		{"tail", "a\nb\nc\nd\n", 2, "c\nd\n"},
		{"no trailing newline", "a\nb", 2, "a\nb"},
		{"zero lines", "a\n", 0, ""},
		{"empty", "", 3, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(lastLines([]byte(tc.in), tc.n)); got != tc.want {
				t.Errorf("lastLines(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
			}
		})
	}
}

func TestLastErrorLine(t *testing.T) {
	log := strings.Join([]string{
		"serve: starting",
		"info: LAN announce ready",
		"error: rendezvous dial failed",
		"info: recovered",
		"✗ mailbox inbox wait returned 401",
		"info: backoff 2s",
	}, "\n")
	if got, want := lastErrorLine([]byte(log)), "✗ mailbox inbox wait returned 401"; got != want {
		t.Errorf("lastErrorLine = %q, want %q", got, want)
	}
	if got := lastErrorLine([]byte("all good\nstill good\n")); got != "" {
		t.Errorf("lastErrorLine = %q, want empty", got)
	}
	if got := lastErrorLine(nil); got != "" {
		t.Errorf("lastErrorLine(empty) = %q", got)
	}
}

func TestWriteTailCapsReadSize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.log")
	// 400 KB of lines, larger than maxTailBytes: only the tail is read.
	var b strings.Builder
	for b.Len() < 400<<10 {
		b.WriteString(strings.Repeat("x", 100) + "\n")
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := Logs(context.Background(), &out, path, 2, false, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Errorf("got %d lines, want 2", len(lines))
	}
	for _, l := range lines {
		if l != strings.Repeat("x", 100) {
			t.Errorf("line %q is not a whole line (partial first line leaked)", l)
		}
	}
}

func TestPollFileChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample")
	var c cursor
	var out bytes.Buffer
	check := func(want string) {
		t.Helper()
		if err := c.poll(&out, path); err != nil {
			t.Fatal(err)
		}
		if got := out.String(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		out.Reset()
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check("") // Missing, then created.
	write(path, "first\n")
	check("first\n")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("second\n"); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	check("second\n")
	check("") // Unchanged.
	write(path, "cut\n")
	check("cut\n") // Same inode, smaller.
	for _, next := range []string{"new\n", "again\nextra\n"} {
		replacement := filepath.Join(t.TempDir(), "next")
		write(replacement, next)
		if err := os.Rename(replacement, path); err != nil {
			t.Fatal(err)
		}
		check(next)
		check("")
	}
}

func TestSnapshotHandlesConcurrentShrink(t *testing.T) {
	data, offset, err := readWindow(strings.NewReader("x"), 6)
	if err != nil || string(data) != "x" || offset != 1 {
		t.Fatalf("snapshot=%q offset=%d err=%v", data, offset, err)
	}
}

func TestSharedWindowBoundary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample")
	row := "error first\n" + strings.Repeat("x", maxTailBytes-len("error first\n\n")) + "\n"
	for _, tc := range []struct{ name, text, tail, lastError string }{
		{"aligned", "old\n" + row, row, "error first"},
		{"partial line", strings.Repeat("x", maxTailBytes) + "error partial\nend", "end\n", ""},
		{"only partial", strings.Repeat("x", maxTailBytes+1), "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.text), 0600); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := Logs(context.Background(), &out, path, 3, false, 0); err != nil {
				t.Fatal(err)
			}
			if out.String() != tc.tail {
				t.Fatalf("got %d bytes, want %d", out.Len(), len(tc.tail))
			}
			if got, err := LastError(path); err != nil || got != tc.lastError {
				t.Fatalf("got %d error bytes, err=%v", len(got), err)
			}
		})
	}
}

type missingWriter struct{}

func (missingWriter) Write([]byte) (int, error) { return 0, fs.ErrNotExist }

func TestPollPropagatesOutputFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample")
	if err := os.WriteFile(path, []byte("first\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var c cursor
	if err := c.poll(missingWriter{}, path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want writer failure", err)
	}
}
