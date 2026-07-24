package configgen

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"

	"github.com/noaul/soso/internal/model"
)

type Snapshot = model.Snapshot
type Upstream = model.Upstream
type Group = model.Group
type AccessRule = model.AccessRule

func Build(snapshot Snapshot) ([]byte, error) {
	if err := validate(snapshot); err != nil {
		return nil, err
	}

	upstreams := make(map[int64]Upstream, len(snapshot.Upstreams))
	outbounds := make([]any, 0, len(snapshot.Upstreams)+(len(snapshot.Groups)*2)+1)
	for _, upstream := range snapshot.Upstreams {
		upstreams[upstream.ID] = upstream
		if !upstream.Enabled {
			continue
		}
		outbounds = append(outbounds, buildUpstream(upstream))
	}
	outbounds = append(outbounds, map[string]any{"type": "direct", "tag": "direct"})

	inbounds := make([]any, 0, len(snapshot.Groups))
	groupTags := make(map[int64]string, len(snapshot.Groups))
	for _, group := range snapshot.Groups {
		if !group.Enabled {
			continue
		}
		inboundTag := fmt.Sprintf("inbound-%d", group.ID)
		groupTag := fmt.Sprintf("group-%d", group.ID)
		autoTag := groupTag + "-auto"
		candidateTags := make([]string, 0, len(group.UpstreamIDs))
		for _, id := range group.UpstreamIDs {
			upstream, ok := upstreams[id]
			if ok && upstream.Enabled {
				candidateTags = append(candidateTags, fmt.Sprintf("upstream-%d", id))
			}
		}
		if len(candidateTags) == 0 {
			return nil, fmt.Errorf("group %q has no enabled upstream", group.Name)
		}
		interval := group.IntervalSeconds
		if interval <= 0 {
			interval = 30
		}
		tolerance := group.ToleranceMS
		if tolerance <= 0 {
			tolerance = 50
		}
		healthURL := strings.TrimSpace(group.HealthURL)
		if healthURL == "" {
			healthURL = "https://www.gstatic.com/generate_204"
		}
		outbounds = append(outbounds,
			map[string]any{
				"type": "urltest", "tag": autoTag, "outbounds": candidateTags,
				"url": healthURL, "interval": fmt.Sprintf("%ds", interval), "tolerance": tolerance,
			},
			map[string]any{
				"type": "selector", "tag": groupTag, "outbounds": []string{autoTag}, "default": autoTag,
				"interrupt_exist_connections": false,
			},
		)
		listenHost := strings.TrimSpace(group.ListenHost)
		if listenHost == "" {
			listenHost = "0.0.0.0"
		}
		inbounds = append(inbounds, map[string]any{
			"type": "socks", "tag": inboundTag, "listen": listenHost, "listen_port": group.ListenPort,
			"users": []any{map[string]any{"username": group.Username, "password": group.Password}},
		})
		groupTags[group.ID] = groupTag
	}

	rules := buildRouteRules(snapshot, groupTags)
	config := map[string]any{
		"log": map[string]any{"level": "info", "timestamp": true},
		"dns": map[string]any{
			"servers":  []any{map[string]any{"type": "local", "tag": "local"}},
			"strategy": "ipv4_only",
		},
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"route": map[string]any{
			"rules":                 rules,
			"final":                 "direct",
			"auto_detect_interface": true,
		},
	}
	return json.MarshalIndent(config, "", "  ")
}

func buildUpstream(upstream Upstream) map[string]any {
	base := map[string]any{
		"type":        upstream.Type,
		"tag":         fmt.Sprintf("upstream-%d", upstream.ID),
		"server":      upstream.Host,
		"server_port": upstream.Port,
	}
	if upstream.Type == "socks5" {
		base["type"] = "socks"
		base["version"] = "5"
		if upstream.Username != "" {
			base["username"] = upstream.Username
			base["password"] = upstream.Password
		}
		return base
	}
	base["method"] = upstream.Method
	base["password"] = upstream.Password
	return base
}

func buildRouteRules(snapshot Snapshot, groupTags map[int64]string) []any {
	allow, deny := splitRules(snapshot.AccessRules)
	domains := append([]string(nil), snapshot.DirectDomains...)
	sort.Strings(domains)
	rules := make([]any, 0, len(snapshot.Groups)*3+1)
	if len(deny) > 0 {
		rules = append(rules, map[string]any{"source_ip_cidr": deny, "action": "reject"})
	}
	for _, group := range snapshot.Groups {
		groupTag, ok := groupTags[group.ID]
		if !ok {
			continue
		}
		inbound := []string{fmt.Sprintf("inbound-%d", group.ID)}
		if len(domains) > 0 {
			directRule := map[string]any{"inbound": inbound, "domain": domains, "action": "route", "outbound": "direct"}
			if len(allow) > 0 {
				directRule["source_ip_cidr"] = allow
			}
			rules = append(rules, directRule)
		}
		if len(allow) > 0 {
			rules = append(rules,
				map[string]any{"inbound": inbound, "source_ip_cidr": allow, "action": "route", "outbound": groupTag},
				map[string]any{"inbound": inbound, "action": "reject"},
			)
		} else {
			rules = append(rules, map[string]any{"inbound": inbound, "action": "route", "outbound": groupTag})
		}
	}
	return rules
}

func splitRules(items []AccessRule) (allow []string, deny []string) {
	for _, item := range items {
		switch item.Kind {
		case "allow":
			allow = append(allow, item.CIDR)
		case "deny":
			deny = append(deny, item.CIDR)
		}
	}
	sort.Strings(allow)
	sort.Strings(deny)
	return allow, deny
}

func validate(snapshot Snapshot) error {
	ports := map[int]struct{}{}
	for _, upstream := range snapshot.Upstreams {
		if upstream.Name == "" || upstream.Host == "" || upstream.Port < 1 || upstream.Port > 65535 {
			return errors.New("upstream name, host and valid port are required")
		}
		if upstream.Type != "socks5" && upstream.Type != "shadowsocks" {
			return fmt.Errorf("upstream %q has unsupported type", upstream.Name)
		}
		if upstream.Type == "shadowsocks" && (upstream.Method == "" || upstream.Password == "") {
			return fmt.Errorf("upstream %q requires method and password", upstream.Name)
		}
	}
	for _, group := range snapshot.Groups {
		if !group.Enabled {
			continue
		}
		if group.Name == "" || group.ListenPort < 1 || group.ListenPort > 65535 {
			return errors.New("group name and valid listen port are required")
		}
		if group.Username == "" || group.Password == "" {
			return fmt.Errorf("group %q requires SOCKS5 credentials", group.Name)
		}
		if _, exists := ports[group.ListenPort]; exists {
			return fmt.Errorf("listen port %d is duplicated", group.ListenPort)
		}
		ports[group.ListenPort] = struct{}{}
		if group.HealthURL != "" {
			parsed, err := url.ParseRequestURI(group.HealthURL)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
				return fmt.Errorf("group %q has invalid health URL", group.Name)
			}
		}
	}
	for _, rule := range snapshot.AccessRules {
		if rule.Kind != "allow" && rule.Kind != "deny" {
			return errors.New("access rule kind must be allow or deny")
		}
		if _, _, err := net.ParseCIDR(rule.CIDR); err != nil {
			return fmt.Errorf("invalid access CIDR %q", rule.CIDR)
		}
	}
	return nil
}

func SOCKSLink(group Group) string {
	host := strings.TrimSpace(group.AdvertisedHost)
	if host == "" {
		host = group.ListenHost
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "SERVER_IP"
	}
	credentials := url.UserPassword(group.Username, group.Password)
	return (&url.URL{Scheme: "socks5", User: credentials, Host: net.JoinHostPort(host, fmt.Sprint(group.ListenPort))}).String()
}
