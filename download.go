package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func (m *mailbox) download(ctx context.Context, ref, path string) (delivery, string, error) {
	if path == "" {
		return delivery{}, "", errors.New("需要明确指定 out_path")
	}
	pickup := strings.HasPrefix(ref, pickupPrefix)
	id := strings.TrimPrefix(ref, pickupPrefix)
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return delivery{}, "", err
	}
	defer tx.Rollback()
	d, err := readDelivery(tx.QueryRowContext(ctx, "SELECT "+fields+" FROM deliveries WHERE id=?", id))
	if err != nil {
		return d, "", err
	}
	if pickup {
		var valid bool
		if err := tx.QueryRowContext(ctx, "SELECT expires > unixepoch() FROM deliveries WHERE id=?", id).Scan(&valid); err != nil {
			return d, "", err
		}
		if d.State != "available" || !valid {
			return d, "", errors.New("取件凭单无效、已到期或已使用")
		}
	} else if d.Recipient != m.me || d.Expires != 0 || (d.State != "approved" && d.State != "downloaded") {
		return d, "", errors.New("当前别名没有已批准的交付")
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return d, "", err
	}
	if info, statErr := os.Stat(path); statErr == nil && info.IsDir() {
		path = filepath.Join(path, d.Name)
	}
	if err = writeChunks(ctx, tx, d, path); err != nil {
		return d, "", err
	}
	if d.State != "downloaded" {
		d.State = "downloaded"
		d.Recipient = m.me
		if _, err = tx.ExecContext(ctx, "UPDATE deliveries SET state=?,recipient=? WHERE id=?", d.State, m.me, id); err != nil {
			return d, "", err
		}
		if err = appendEvent(ctx, tx, id, m.me, d.State, ""); err != nil {
			return d, "", err
		}
	}
	return d, path, tx.Commit()
}

func writeChunks(ctx context.Context, tx *sql.Tx, d delivery, path string) error {
	rows, err := tx.QueryContext(ctx, "SELECT data FROM chunks WHERE delivery=? ORDER BY seq", d.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	f, err := os.CreateTemp(filepath.Dir(path), ".agentsend-receive-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	hash := sha256.New()
	w := io.MultiWriter(f, hash)
	var total int64
	for rows.Next() {
		var chunk []byte
		if err := rows.Scan(&chunk); err != nil {
			return err
		}
		n, err := w.Write(chunk)
		if err != nil {
			return err
		}
		total += int64(n)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if total != d.Bytes || hex.EncodeToString(hash.Sum(nil)) != d.SHA256 {
		return errors.New("文件内容与交付摘要不一致")
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// The hard link publishes a complete file without replacing any existing name.
	// A process can stop after linking but before committing the SQLite receipt.
	if err := os.Link(f.Name(), path); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		return verifyExisting(ctx, path, d)
	}
	return nil
}

func verifyExisting(ctx context.Context, path string, d delivery) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != d.Bytes {
		return fmt.Errorf("目标已存在且内容不同：%s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	actual := sha256.New()
	buf := make([]byte, 256*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := f.Read(buf)
		actual.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if hex.EncodeToString(actual.Sum(nil)) != d.SHA256 {
		return fmt.Errorf("目标已存在且摘要不同：%s", path)
	}
	return nil
}
