package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/noaul/soso/internal/model"
)

func TestStorePersistsTopologyAndAccessRules(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "soso.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	primary, err := db.CreateUpstream(ctx, model.Upstream{Name: "primary", Type: "shadowsocks", Host: "192.0.2.10", Port: 30003, Method: "aes-128-gcm", Password: "secret", Enabled: true})
	if err != nil {
		t.Fatalf("CreateUpstream: %v", err)
	}
	backup, err := db.CreateUpstream(ctx, model.Upstream{Name: "backup", Type: "socks5", Host: "192.0.2.11", Port: 30002, Username: "u", Password: "p", Enabled: true})
	if err != nil {
		t.Fatalf("CreateUpstream: %v", err)
	}
	group, err := db.CreateGroup(ctx, model.Group{Name: "house", ListenHost: "0.0.0.0", ListenPort: 31888, AdvertisedHost: "proxy.example.com", Username: "client", Password: "client-pass", Mode: "failover", Enabled: true, UpstreamIDs: []int64{primary.ID, backup.ID}})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	if group.ID == 0 {
		t.Fatal("expected persisted group id")
	}

	rules, err := db.ReplaceAccessRules(ctx, []model.AccessRule{{Kind: "allow", CIDR: "198.51.100.7/32", Note: "DMIT"}, {Kind: "deny", CIDR: "203.0.113.0/24", Note: "blocked"}})
	if err != nil {
		t.Fatalf("ReplaceAccessRules: %v", err)
	}
	if len(rules) != 2 || rules[0].ID == 0 {
		t.Fatalf("unexpected rules: %#v", rules)
	}

	snapshot, err := db.Snapshot(ctx)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snapshot.Upstreams) != 2 || len(snapshot.Groups) != 1 || len(snapshot.AccessRules) != 2 {
		t.Fatalf("unexpected snapshot: %#v", snapshot)
	}
	if len(snapshot.Groups[0].UpstreamIDs) != 2 || snapshot.Groups[0].UpstreamIDs[1] != backup.ID {
		t.Fatalf("group memberships not preserved: %#v", snapshot.Groups[0].UpstreamIDs)
	}
}

func TestStoreUpdatesHealthAndKeepsRecentEvents(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "soso.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	upstream, err := db.CreateUpstream(ctx, model.Upstream{Name: "test", Type: "socks5", Host: "127.0.0.1", Port: 1080, Enabled: true})
	if err != nil {
		t.Fatalf("CreateUpstream: %v", err)
	}
	if err := db.UpdateHealth(ctx, upstream.ID, true, 27, 0); err != nil {
		t.Fatalf("UpdateHealth: %v", err)
	}
	items, err := db.ListUpstreams(ctx)
	if err != nil {
		t.Fatalf("ListUpstreams: %v", err)
	}
	if !items[0].Healthy || items[0].LatencyMS != 27 {
		t.Fatalf("health was not persisted: %#v", items[0])
	}
	if err := db.AddEvent(ctx, model.Event{Level: "info", Type: "health", Message: "recovered"}); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	events, err := db.ListEvents(ctx, 10)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 1 || events[0].Message != "recovered" {
		t.Fatalf("unexpected events: %#v", events)
	}
}
