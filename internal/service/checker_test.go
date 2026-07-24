package service

import (
	"context"
	"net"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/noaul/soso/internal/model"
	"github.com/noaul/soso/internal/store"
)

func TestCheckerRecordsRecoveryAndFailure(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, portText, _ := net.SplitHostPort(listener.Addr().String())
	port, _ := strconv.Atoi(portText)

	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "soso.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	upstream, err := db.CreateUpstream(ctx, model.Upstream{Name: "probe", Type: "socks5", Host: host, Port: port, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	checker := Checker{Store: db, Timeout: 250 * time.Millisecond}
	checked, err := checker.CheckOne(ctx, upstream.ID)
	if err != nil {
		t.Fatalf("healthy check returned error: %v", err)
	}
	if !checked.Healthy || checked.LatencyMS < 0 {
		t.Fatalf("expected healthy upstream: %#v", checked)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	checked, err = checker.CheckOne(ctx, upstream.ID)
	if err == nil {
		t.Fatal("expected failed check error")
	}
	if checked.Healthy || checked.FailureCount != 1 {
		t.Fatalf("expected failure count: %#v", checked)
	}
}
