package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func runDemo(ctx context.Context, stdout io.Writer) error {
	home, err := os.MkdirTemp("", "agentsend-open-demo-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	alice, err := openMailbox(ctx, home, "alice")
	if err != nil {
		return err
	}
	defer alice.db.Close()
	bob, err := openMailbox(ctx, home, "bob")
	if err != nil {
		return err
	}
	defer bob.db.Close()
	input := []byte("给 Bob：这是今天的交接笔记。\n")
	source := filepath.Join(home, "handoff.md")
	if err = os.WriteFile(source, input, 0600); err != nil {
		return err
	}
	sent, err := alice.submit(ctx, source, "bob", "请核对交接笔记", false, 0)
	if err != nil {
		return err
	}
	if _, err = bob.decide(ctx, sent.ID, "approved", ""); err != nil {
		return err
	}
	destination := filepath.Join(home, "received.md")
	d, _, err := bob.download(ctx, sent.ID, destination)
	if err != nil {
		return err
	}
	output, err := os.ReadFile(destination)
	if err != nil {
		return err
	}
	if !bytes.Equal(input, output) {
		return fmt.Errorf("源文件与下载内容不一致")
	}
	history, err := alice.receipts(ctx, sent.ID, 10)
	if err != nil {
		return err
	}
	return printJSON(stdout, object{"backend": "local", "delivery_id": sent.ID, "sender": "alice", "recipient": "bob", "bytes": len(output), "source_sha256": fmt.Sprintf("%x", sha256.Sum256(input)), "download_sha256": fmt.Sprintf("%x", sha256.Sum256(output)), "state": d.State, "receipts_newest_first": history})
}
