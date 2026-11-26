// Package logview reads snapshots and follows a local, newline-delimited file.
package logview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"
)

const (
	maxTailBytes = 256 << 10
	// DefaultFollowInterval is the poll interval when Logs receives no interval.
	DefaultFollowInterval = 200 * time.Millisecond
)

// A cursor pairs an offset with the identity obtained from the descriptor
// that supplied those bytes. No descriptor stays open between polls.
type cursor struct {
	info   os.FileInfo
	offset int64
}

func readSnapshot(path string) ([]byte, cursor, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, cursor{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, cursor{}, err
	}
	data, offset, err := readWindow(f, info.Size())
	return data, cursor{info: info, offset: offset}, err
}

// readWindow reads at most one window plus its preceding byte. A line
// starting exactly on the boundary is complete. A left fragment is discarded.
func readWindow(f io.ReaderAt, size int64) ([]byte, int64, error) {
	start := max(int64(0), size-maxTailBytes-1)
	buf := make([]byte, size-start)
	n, err := f.ReadAt(buf, start)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, 0, err
	}
	buf = buf[:n] // A concurrent truncate can shorten the snapshot.
	if size > maxTailBytes && len(buf) > 0 {
		preceding := buf[0]
		buf = buf[1:]
		if preceding != '\n' {
			_, buf, _ = bytes.Cut(buf, []byte{'\n'})
		}
	}
	return buf, start + int64(n), nil
}

// lastLines returns a view of the final n lines, including a final newline
// when present. Scanning backward avoids an index entry for every short line.
func lastLines(data []byte, n int) []byte {
	if n <= 0 || len(data) == 0 {
		return nil
	}
	start := len(bytes.TrimSuffix(data, []byte{'\n'}))
	for i := 0; i < n && start >= 0; i++ {
		start = bytes.LastIndexByte(data[:start], '\n')
	}
	return data[start+1:]
}

// Logs prints the last lines of path, adding a final newline for display.
// When follow is set, it then streams raw appended bytes until cancellation.
func Logs(ctx context.Context, w io.Writer, path string, lines int, follow bool, interval time.Duration) error {
	data, c, err := readSnapshot(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %s（daemon 尚未产生日志，serve 可能没跑过）", fs.ErrNotExist, path)
	}
	if err != nil {
		return err
	}
	tail := lastLines(data, lines)
	if len(tail) > 0 {
		if tail[len(tail)-1] != '\n' {
			tail = append(tail, '\n')
		}
		n, err := w.Write(tail)
		if err != nil {
			return err
		}
		if n != len(tail) {
			return io.ErrShortWrite
		}
	}
	if !follow {
		return nil
	}
	return c.followFile(ctx, w, path, interval)
}

func (c *cursor) followFile(ctx context.Context, w io.Writer, path string, interval time.Duration) error {
	if interval <= 0 {
		interval = DefaultFollowInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		if err := c.poll(w, path); err != nil {
			return err
		}
	}
}

func (c *cursor) poll(w io.Writer, path string) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	if c.info == nil || !os.SameFile(c.info, info) || size < c.offset {
		c.offset = 0
	}
	c.info = info
	if size > c.offset {
		n, err := io.Copy(w, io.NewSectionReader(f, c.offset, size-c.offset))
		c.offset += n
		return err
	}
	return nil
}

// LastError returns the latest complete error-like line in the bounded tail
// window. A missing file or a window without a match returns an empty string.
func LastError(path string) (string, error) {
	data, _, err := readSnapshot(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return lastErrorLine(data), nil
}

var errorMarkers = []string{"error", "fatal", "panic", "failed", "failure", "✗", "level=err"}

func lastErrorLine(data []byte) string {
	for len(data) > 0 {
		start := bytes.LastIndexByte(data, '\n') + 1
		line := strings.TrimRight(string(data[start:]), "\r")
		lower := strings.ToLower(line)
		for _, marker := range errorMarkers {
			if strings.Contains(lower, marker) {
				return line
			}
		}
		if start == 0 {
			break
		}
		data = data[:start-1]
	}
	return ""
}
