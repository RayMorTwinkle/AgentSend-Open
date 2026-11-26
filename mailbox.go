// The local mailbox stores both delivery metadata and ordered file chunks in a
// single SQLite transaction. It deliberately needs no daemon or user account.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS peers (alias TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS deliveries (
 id TEXT PRIMARY KEY, sender TEXT NOT NULL, recipient TEXT NOT NULL, name TEXT NOT NULL,
 message TEXT NOT NULL, state TEXT NOT NULL, size INTEGER NOT NULL DEFAULT 0,
 sha256 TEXT NOT NULL DEFAULT '', created INTEGER NOT NULL, expires INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS inbox ON deliveries(recipient,state,created);
CREATE TABLE IF NOT EXISTS chunks (
 delivery TEXT NOT NULL, seq INTEGER NOT NULL, data BLOB NOT NULL, PRIMARY KEY(delivery,seq)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS events (
 seq INTEGER PRIMARY KEY, delivery TEXT NOT NULL, actor TEXT NOT NULL, state TEXT NOT NULL,
 note TEXT NOT NULL, at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS history ON events(delivery,seq);
CREATE TABLE IF NOT EXISTS requests (
 ref TEXT PRIMARY KEY, owner TEXT NOT NULL, note TEXT NOT NULL, expires INTEGER NOT NULL
);`

type mailbox struct {
	db *sql.DB
	me string
}

type delivery struct {
	ID        string `json:"delivery_id"`
	Sender    string `json:"sender"`
	Recipient string `json:"recipient,omitempty"`
	Name      string `json:"name"`
	Message   string `json:"message,omitempty"`
	State     string `json:"state"`
	Bytes     int64  `json:"bytes"`
	SHA256    string `json:"sha256"`
	Created   int64  `json:"created_unix"`
	Expires   int64  `json:"expires_unix,omitempty"`
}

const fields = "id,sender,recipient,name,message,state,size,sha256,created,expires"
const uploadPrefix = "local-upload:"
const pickupPrefix = "local-pickup:"

var validAlias = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

func openMailbox(ctx context.Context, home, alias string) (*mailbox, error) {
	if !validAlias.MatchString(alias) {
		return nil, errors.New("别名需为 1–64 位字母、数字、点、下划线或连字符，以字母或数字开头")
	}
	home, err := filepath.Abs(home)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(home, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(home, "mailbox.sqlite")
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if filepath.VolumeName(path) != "" && !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	query := url.Values{"_pragma": {"busy_timeout(15000)"}, "_txlock": {"immediate"}}
	u.RawQuery = query.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(ctx, schema); err == nil {
		_, err = db.ExecContext(ctx, "INSERT OR IGNORE INTO peers(alias) VALUES (?)", alias)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return &mailbox{db, alias}, nil
}

func newID(prefix string) string {
	return prefix + rand.Text()
}

func appendEvent(ctx context.Context, tx *sql.Tx, id, actor, state, note string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO events(delivery,actor,state,note,at) VALUES(?,?,?,?,?)", id, actor, state, note, time.Now().Unix())
	return err
}

func expiresIn(seconds int) (int64, error) {
	if seconds == 0 {
		seconds = 600
	}
	if seconds < 1 || seconds > 86400 {
		return 0, errors.New("凭单期限需在 1–86400 秒之间")
	}
	return time.Now().Unix() + int64(seconds), nil
}

func readDelivery(row interface{ Scan(...any) error }) (delivery, error) {
	var d delivery
	err := row.Scan(&d.ID, &d.Sender, &d.Recipient, &d.Name, &d.Message, &d.State, &d.Bytes, &d.SHA256, &d.Created, &d.Expires)
	return d, err
}

func (m *mailbox) submit(ctx context.Context, path, to, message string, pickup bool, expires int64) (delivery, error) {
	var d delivery
	if !pickup && !validAlias.MatchString(to) && !strings.HasPrefix(to, uploadPrefix) {
		return d, errors.New("to 需要本地别名或 local-upload: 凭单")
	}
	info, err := os.Stat(path)
	if err != nil {
		return d, err
	}
	if !info.Mode().IsRegular() {
		return d, errors.New("请选择普通文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return d, err
	}
	defer f.Close()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return d, err
	}
	defer tx.Rollback()
	if strings.HasPrefix(to, uploadPrefix) {
		var owner string
		err = tx.QueryRowContext(ctx, "SELECT owner FROM requests WHERE ref=? AND expires>?", to, time.Now().Unix()).Scan(&owner)
		if errors.Is(err, sql.ErrNoRows) {
			return d, errors.New("投递凭单无效、已到期或已使用")
		}
		if err != nil {
			return d, err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM requests WHERE ref=?", to); err != nil {
			return d, err
		}
		to = owner
	}
	state := "pending"
	if pickup {
		state = "available"
	}
	d = delivery{ID: newID("dlv_"), Sender: m.me, Recipient: to, Name: filepath.Base(path), Message: message, State: state, Created: time.Now().Unix(), Expires: expires}
	if _, err = tx.ExecContext(ctx, "INSERT INTO deliveries(id,sender,recipient,name,message,state,created,expires) VALUES(?,?,?,?,?,?,?,?)", d.ID, d.Sender, to, d.Name, message, state, d.Created, expires); err != nil {
		return d, err
	}
	hash := sha256.New()
	buffer := make([]byte, 256*1024)
	for seq := 0; ; seq++ {
		n, readErr := f.Read(buffer)
		if n > 0 {
			hash.Write(buffer[:n])
			d.Bytes += int64(n)
			if _, err = tx.ExecContext(ctx, "INSERT INTO chunks(delivery,seq,data) VALUES(?,?,?)", d.ID, seq, buffer[:n]); err != nil {
				return d, err
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return d, readErr
		}
	}
	d.SHA256 = hex.EncodeToString(hash.Sum(nil))
	if _, err = tx.ExecContext(ctx, "UPDATE deliveries SET size=?,sha256=? WHERE id=?", d.Bytes, d.SHA256, d.ID); err != nil {
		return d, err
	}
	if err = appendEvent(ctx, tx, d.ID, m.me, state, ""); err != nil {
		return d, err
	}
	return d, tx.Commit()
}

func (m *mailbox) list(ctx context.Context, pendingOnly bool) ([]delivery, error) {
	query := "SELECT " + fields + " FROM deliveries WHERE recipient=? AND state IN ('pending','approved')"
	if pendingOnly {
		query = "SELECT " + fields + " FROM deliveries WHERE recipient=? AND state='pending'"
	}
	rows, err := m.db.QueryContext(ctx, query+" ORDER BY created,id", m.me)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []delivery{}
	for rows.Next() {
		d, err := readDelivery(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, d)
	}
	return result, rows.Err()
}

func (m *mailbox) decide(ctx context.Context, id, state, note string) (delivery, error) {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return delivery{}, err
	}
	defer tx.Rollback()
	d, err := readDelivery(tx.QueryRowContext(ctx, "SELECT "+fields+" FROM deliveries WHERE id=? AND recipient=?", id, m.me))
	if err != nil {
		return d, err
	}
	if d.State == state {
		return d, nil
	}
	if d.State != "pending" {
		return d, fmt.Errorf("当前状态 %s 不接受此操作", d.State)
	}
	if _, err = tx.ExecContext(ctx, "UPDATE deliveries SET state=? WHERE id=?", state, id); err != nil {
		return d, err
	}
	if err = appendEvent(ctx, tx, id, m.me, state, note); err != nil {
		return d, err
	}
	d.State = state
	return d, tx.Commit()
}

type event struct {
	ID    string `json:"delivery_id"`
	Actor string `json:"actor"`
	State string `json:"state"`
	Note  string `json:"note,omitempty"`
	At    int64  `json:"at_unix"`
}

func (m *mailbox) receipts(ctx context.Context, id string, limit int) ([]event, error) {
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 500 {
		return nil, errors.New("limit 需在 1–500 之间")
	}
	query := `SELECT e.delivery,e.actor,e.state,e.note,e.at FROM events e JOIN deliveries d ON d.id=e.delivery
WHERE (d.sender=? OR d.recipient=?)`
	args := []any{m.me, m.me}
	if id != "" {
		query += " AND d.id=?"
		args = append(args, id)
	}
	rows, err := m.db.QueryContext(ctx, query+" ORDER BY e.seq DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []event{}
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.ID, &e.Actor, &e.State, &e.Note, &e.At); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (m *mailbox) peers(ctx context.Context) ([]string, error) {
	rows, err := m.db.QueryContext(ctx, "SELECT alias FROM peers ORDER BY alias")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []string{}
	for rows.Next() {
		var peer string
		if err := rows.Scan(&peer); err != nil {
			return nil, err
		}
		items = append(items, peer)
	}
	return items, rows.Err()
}
