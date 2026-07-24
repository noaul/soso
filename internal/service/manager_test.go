package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/noaul/soso/internal/model"
	"github.com/noaul/soso/internal/store"
)

type recordingRunner struct {
	calls       []string
	failRestart bool
}

func (r *recordingRunner) Run(_ context.Context, name string, args ...string) error {
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	if r.failRestart && name == "systemctl" && len(args) > 0 && args[0] == "restart" {
		return errors.New("restart failed")
	}
	return nil
}

func TestApplyValidatesAndAtomicallyReplacesConfig(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "soso.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	seedManagerStore(t, ctx, db)

	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(configPath, []byte(`{"old":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &recordingRunner{}
	manager := Manager{Store: db, Binary: "sing-box", ConfigPath: configPath, ServiceName: "sing-box", Runner: runner}
	revision, err := manager.Apply(ctx)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if revision.Status != "applied" {
		t.Fatalf("unexpected revision status: %s", revision.Status)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"inbounds"`) {
		t.Fatalf("active config was not replaced: %s", data)
	}
	if len(runner.calls) != 2 || !strings.Contains(runner.calls[0], "check -c") || runner.calls[1] != "systemctl restart sing-box" {
		t.Fatalf("unexpected command sequence: %#v", runner.calls)
	}
}

func TestApplyRestoresPreviousConfigWhenRestartFails(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "soso.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	seedManagerStore(t, ctx, db)

	configPath := filepath.Join(t.TempDir(), "config.json")
	old := []byte(`{"old":true}`)
	if err := os.WriteFile(configPath, old, 0o600); err != nil {
		t.Fatal(err)
	}
	manager := Manager{Store: db, Binary: "sing-box", ConfigPath: configPath, ServiceName: "sing-box", Runner: &recordingRunner{failRestart: true}}
	if _, err := manager.Apply(ctx); err == nil {
		t.Fatal("expected restart failure")
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(old) {
		t.Fatalf("previous config was not restored: %s", data)
	}
	revisions, err := db.ListRevisions(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if revisions[0].Status != "failed" {
		t.Fatalf("expected failed revision, got %#v", revisions[0])
	}
}

func TestRollbackRestoresActiveConfigWhenRestartFails(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "soso.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	target, err := db.CreateRevision(ctx, "applied", `{"target":true}`, "")
	if err != nil {
		t.Fatal(err)
	}

	configPath := filepath.Join(t.TempDir(), "config.json")
	active := []byte(`{"active":true}`)
	if err := os.WriteFile(configPath, active, 0o600); err != nil {
		t.Fatal(err)
	}
	manager := Manager{Store: db, Binary: "sing-box", ConfigPath: configPath, ServiceName: "sing-box", Runner: &recordingRunner{failRestart: true}}
	if _, err := manager.Rollback(ctx, target.ID); err == nil {
		t.Fatal("expected restart failure")
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(active) {
		t.Fatalf("active config was not restored: %s", data)
	}
}

func seedManagerStore(t *testing.T, ctx context.Context, db *store.Store) {
	t.Helper()
	upstream, err := db.CreateUpstream(ctx, model.Upstream{Name: "primary", Type: "socks5", Host: "192.0.2.10", Port: 1080, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.CreateGroup(ctx, model.Group{Name: "group", ListenHost: "0.0.0.0", ListenPort: 31888, Username: "user", Password: "pass", Mode: "failover", Enabled: true, UpstreamIDs: []int64{upstream.ID}})
	if err != nil {
		t.Fatal(err)
	}
}
