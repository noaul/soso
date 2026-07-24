package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/noaul/soso/internal/model"
	"github.com/noaul/soso/internal/service"
	"github.com/noaul/soso/internal/store"
)

func TestAPIRequiresAuthAndReturnsCompleteState(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "soso.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	upstream, err := db.CreateUpstream(ctx, model.Upstream{Name: "primary", Type: "socks5", Host: "192.0.2.10", Port: 1080, Enabled: true, Healthy: true, LatencyMS: 42})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.CreateGroup(ctx, model.Group{Name: "house", ListenHost: "0.0.0.0", ListenPort: 31888, AdvertisedHost: "proxy.example.com", Username: "client", Password: "secret", Mode: "failover", Enabled: true, UpstreamIDs: []int64{upstream.ID}})
	if err != nil {
		t.Fatal(err)
	}
	server := Server{Store: db, Manager: service.Manager{Store: db, ConfigPath: filepath.Join(t.TempDir(), "config.json"), DryRun: true}, Checker: service.Checker{Store: db}, AdminUser: "admin", AdminPassword: "test-pass"}

	unauthorized := httptest.NewRecorder()
	server.Handler().ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/api/state", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauthorized.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	request.SetBasicAuth("admin", "test-pass")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
	}
	var state StateResponse
	if err := json.Unmarshal(response.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Groups) != 1 || state.Groups[0].Link != "socks5://client:secret@proxy.example.com:31888" {
		t.Fatalf("unexpected group state: %#v", state.Groups)
	}
	if state.Summary.HealthyUpstreams != 1 || state.Summary.P50LatencyMS != 42 {
		t.Fatalf("unexpected summary: %#v", state.Summary)
	}
}

func TestAPICreatesUpstreamAndValidatesGeneratedConfig(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "soso.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	server := Server{Store: db, Manager: service.Manager{Store: db, ConfigPath: filepath.Join(t.TempDir(), "config.json"), DryRun: true}, Checker: service.Checker{Store: db}}
	handler := server.Handler()

	payload := []byte(`{"name":"primary","type":"socks5","host":"192.0.2.10","port":1080,"enabled":true}`)
	request := httptest.NewRequest(http.MethodPost, "/api/upstreams", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("create upstream failed: %d %s", response.Code, response.Body.String())
	}

	var created model.Upstream
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	groupPayload, _ := json.Marshal(model.Group{Name: "house", ListenHost: "0.0.0.0", ListenPort: 31888, Username: "client", Password: "secret", Mode: "failover", Enabled: true, UpstreamIDs: []int64{created.ID}})
	request = httptest.NewRequest(http.MethodPost, "/api/groups", bytes.NewReader(groupPayload))
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("create group failed: %d %s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/config/validate", bytes.NewReader([]byte(`{}`)))
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"valid":true`)) {
		t.Fatalf("validation failed: %d %s", response.Code, response.Body.String())
	}
}

func TestAPIAccessRejectsInvalidCIDR(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "soso.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	server := Server{Store: db, Manager: service.Manager{Store: db, ConfigPath: filepath.Join(t.TempDir(), "config.json"), DryRun: true}}
	request := httptest.NewRequest(http.MethodPut, "/api/access", bytes.NewReader([]byte(`{"rules":[{"kind":"allow","cidr":"not-an-ip"}],"direct_domains":[]}`)))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid CIDR rejection, got %d: %s", response.Code, response.Body.String())
	}
}
