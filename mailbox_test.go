package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

func cli(t *testing.T, home, alias, action string, args ...string) object {
	t.Helper()
	cmd := append([]string{"--home", home, "--as", alias, action}, args...)
	var buf bytes.Buffer
	if err := run(t.Context(), cmd, &buf); err != nil {
		t.Fatal(err)
	}
	var out object
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func call(t *testing.T, home, alias, name string, input object) object {
	t.Helper()
	args, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return cli(t, home, alias, "call", name, string(args))
}

func expectCallError(t *testing.T, home, alias, name string, input object) {
	t.Helper()
	args, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	if err := run(t.Context(), []string{"--home", home, "--as", alias, "call", name, string(args)}, &stdout); err == nil {
		t.Fatalf("expected error for %s", name)
	}
}

func TestToolContractAndDelivery(t *testing.T) {
	home := t.TempDir()
	list := cli(t, home, "alice", "tools")
	names := []string{}
	for _, v := range list["tools"].([]any) {
		names = append(names, v.(object)["name"].(string))
	}
	if !slices.Equal(names, []string{"approve_transfer", "check_inbox", "check_receipts", "create_link", "create_upload_request", "download_file", "get_status", "list_peers", "list_pending", "reject_transfer", "send_file", "whoami"}) {
		t.Fatal(names)
	}
	input := bytes.Repeat([]byte("有序交付"), 100000)
	path := filepath.Join(home, "notes.md")
	if err := os.WriteFile(path, input, 0600); err != nil {
		t.Fatal(err)
	}
	send := call(t, home, "alice", "send_file", object{"path": path, "to": "bob"})
	id := send["delivery_id"].(string)
	if send["state"] != "pending" {
		t.Fatal(send)
	}
	if got := call(t, home, "bob", "whoami", object{})["pending"]; got != float64(1) {
		t.Fatal(got)
	}
	if len(call(t, home, "bob", "list_pending", object{})["deliveries"].([]any)) != 1 {
		t.Fatal("pending queue")
	}
	out := filepath.Join(home, "out.md")
	expectCallError(t, home, "bob", "download_file", object{"ref": id, "out_path": out})
	expectCallError(t, home, "alice", "approve_transfer", object{"id": id})
	if s := call(t, home, "bob", "approve_transfer", object{"id": id})["state"]; s != "approved" {
		t.Fatal(s)
	}
	if len(call(t, home, "bob", "check_inbox", object{})["deliveries"].([]any)) != 1 {
		t.Fatal("approved delivery missing")
	}
	// A conflicting target leaves the file and the approved state intact.
	if err := os.WriteFile(out, []byte("先前内容"), 0600); err != nil {
		t.Fatal(err)
	}
	expectCallError(t, home, "bob", "download_file", object{"ref": id, "out_path": out})
	original, err := os.ReadFile(out)
	if err != nil || string(original) != "先前内容" {
		t.Fatal(err)
	}
	if s := call(t, home, "alice", "get_status", object{"delivery_id": id})["state"]; s != "approved" {
		t.Fatal(s)
	}
	out = filepath.Join(home, "received.md")
	call(t, home, "bob", "download_file", object{"ref": id, "out_path": out})
	call(t, home, "bob", "download_file", object{"ref": id, "out_path": out})
	got, err := os.ReadFile(out)
	if err != nil || !bytes.Equal(got, input) {
		t.Fatal("contents diverged", err)
	}
	history := call(t, home, "alice", "check_receipts", object{"delivery_id": id})["receipts"].([]any)
	if len(history) != 3 || history[0].(object)["state"] != "downloaded" {
		t.Fatal(history)
	}
	if len(call(t, home, "bob", "list_peers", object{})["peers"].([]any)) != 2 {
		t.Fatal("peer list")
	}
}

func TestLocalTickets(t *testing.T) {
	home := t.TempDir()
	req := call(t, home, "bob", "create_upload_request", object{"note": "交接文件"})
	file := filepath.Join(home, "empty")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	// An input error cannot consume the upload request.
	expectCallError(t, home, "alice", "send_file", object{"path": file + "x", "to": req["ref"]})
	send := call(t, home, "alice", "send_file", object{"path": file, "to": req["ref"]})
	expectCallError(t, home, "alice", "send_file", object{"path": file, "to": req["ref"]})
	if send["recipient"] != "bob" {
		t.Fatal(send)
	}
	decision := call(t, home, "bob", "reject_transfer", object{"id": send["delivery_id"], "reason": "此次无需接收"})
	if decision["state"] != "rejected" {
		t.Fatal(decision)
	}
	expectCallError(t, home, "bob", "approve_transfer", object{"id": send["delivery_id"]})
	link := call(t, home, "alice", "create_link", object{"path": file})
	dest := filepath.Join(home, "pickup")
	call(t, home, "guest", "download_file", object{"ref": link["ref"], "out_path": dest})
	expectCallError(t, home, "another", "download_file", object{"ref": link["ref"], "out_path": dest + "2"})
}

func TestOneShotPickupAcrossIndependentConnections(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	open := func(alias string) *mailbox {
		box, err := openMailbox(ctx, home, alias)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { box.db.Close() })
		return box
	}
	alice, bob, carol := open("alice"), open("bob"), open("carol")
	file := filepath.Join(home, "source")
	if err := os.WriteFile(file, []byte("only once"), 0600); err != nil {
		t.Fatal(err)
	}
	exp, _ := expiresIn(300)
	d, err := alice.submit(ctx, file, "", "", true, exp)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	result := make(chan error, 2)
	for _, box := range []*mailbox{bob, carol} {
		wg.Go(func() { _, _, err := box.download(ctx, pickupPrefix+d.ID, filepath.Join(home, box.me)); result <- err })
	}
	wg.Wait()
	close(result)
	success := 0
	for err := range result {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("completed pickups: %d", success)
	}
	n := 0
	for _, alias := range []string{"bob", "carol"} {
		if _, err := os.Stat(filepath.Join(home, alias)); err == nil {
			n++
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Fatalf("published files: %d", n)
	}
}

func TestExpiryAndFileVerification(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	box, err := openMailbox(ctx, home, "owner")
	if err != nil {
		t.Fatal(err)
	}
	defer box.db.Close()
	file := filepath.Join(home, "example")
	if err := os.WriteFile(file, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := box.submit(ctx, file, "", "", true, 1)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(home, "saved")
	if _, _, err = box.download(ctx, pickupPrefix+d.ID, out); err == nil {
		t.Fatal("expired pickup")
	}
	d, err = box.submit(ctx, file, "owner", "", false, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = box.decide(ctx, d.ID, "approved", ""); err != nil {
		t.Fatal(err)
	}
	if _, err = box.db.Exec("UPDATE chunks SET data=? WHERE delivery=?", []byte("modified"), d.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = box.download(ctx, d.ID, out); err == nil {
		t.Fatal("modified content accepted")
	}
	if _, err = os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("published invalid content", err)
	}
}
