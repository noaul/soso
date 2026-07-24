package configgen

import (
	"encoding/json"
	"testing"
)

func TestBuildCreatesAuthenticatedSocksWithFailoverAndAccessRules(t *testing.T) {
	snapshot := Snapshot{
		Upstreams: []Upstream{
			{ID: 1, Name: "primary", Type: "shadowsocks", Host: "192.0.2.10", Port: 30003, Method: "aes-128-gcm", Password: "upstream-secret", Enabled: true},
			{ID: 2, Name: "backup", Type: "socks5", Host: "192.0.2.11", Port: 30002, Username: "backup-user", Password: "backup-secret", Enabled: true},
		},
		Groups: []Group{
			{ID: 7, Name: "house-primary", ListenHost: "0.0.0.0", ListenPort: 31888, Username: "client", Password: "client-secret", Mode: "failover", HealthURL: "https://www.gstatic.com/generate_204", IntervalSeconds: 30, ToleranceMS: 80, Enabled: true, UpstreamIDs: []int64{1, 2}},
		},
		AccessRules: []AccessRule{
			{Kind: "allow", CIDR: "198.51.100.7/32"},
			{Kind: "deny", CIDR: "203.0.113.0/24"},
		},
	}

	data, err := Build(snapshot)
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatalf("generated config is not JSON: %v", err)
	}
	inbounds := config["inbounds"].([]any)
	if len(inbounds) != 1 {
		t.Fatalf("expected one inbound, got %d", len(inbounds))
	}
	inbound := inbounds[0].(map[string]any)
	if inbound["type"] != "socks" || inbound["listen_port"] != float64(31888) {
		t.Fatalf("unexpected inbound: %#v", inbound)
	}
	users := inbound["users"].([]any)
	if users[0].(map[string]any)["username"] != "client" {
		t.Fatalf("expected authenticated inbound, got %#v", users)
	}
	outbounds := config["outbounds"].([]any)
	if got := findTagged(outbounds, "group-7"); got == nil || got["type"] != "selector" {
		t.Fatalf("expected failover selector outbound, got %#v", got)
	}
	route := config["route"].(map[string]any)
	rules := route["rules"].([]any)
	if !hasRuleAction(rules, "reject") {
		t.Fatalf("expected deny/default reject rules, got %#v", rules)
	}
}

func TestBuildRejectsGroupWithoutEnabledUpstream(t *testing.T) {
	_, err := Build(Snapshot{
		Upstreams: []Upstream{{ID: 1, Name: "off", Type: "socks5", Host: "127.0.0.1", Port: 1080, Enabled: false}},
		Groups:    []Group{{ID: 1, Name: "empty", ListenPort: 1081, Username: "u", Password: "p", Enabled: true, UpstreamIDs: []int64{1}}},
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestBuildKeepsDirectDomainsBehindSourceAccessRules(t *testing.T) {
	data, err := Build(Snapshot{
		Upstreams:     []Upstream{{ID: 1, Name: "primary", Type: "socks5", Host: "192.0.2.10", Port: 1080, Enabled: true}},
		Groups:        []Group{{ID: 7, Name: "house", ListenPort: 31888, Username: "u", Password: "p", Mode: "failover", Enabled: true, UpstreamIDs: []int64{1}}},
		AccessRules:   []AccessRule{{Kind: "allow", CIDR: "198.51.100.7/32"}, {Kind: "deny", CIDR: "203.0.113.0/24"}},
		DirectDomains: []string{"cli.reastral.com"},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}
	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	rules := config["route"].(map[string]any)["rules"].([]any)
	if rules[0].(map[string]any)["action"] != "reject" {
		t.Fatalf("deny rule must be evaluated first: %#v", rules)
	}
	direct := rules[1].(map[string]any)
	if direct["outbound"] != "direct" || direct["source_ip_cidr"] == nil || direct["inbound"] == nil {
		t.Fatalf("direct-domain rule must remain scoped by inbound and allowlist: %#v", direct)
	}
}

func findTagged(items []any, tag string) map[string]any {
	for _, item := range items {
		value := item.(map[string]any)
		if value["tag"] == tag {
			return value
		}
	}
	return nil
}

func hasRuleAction(items []any, action string) bool {
	for _, item := range items {
		if item.(map[string]any)["action"] == action {
			return true
		}
	}
	return false
}
