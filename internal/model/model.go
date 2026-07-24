package model

import "time"

type Upstream struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Type         string    `json:"type"`
	Host         string    `json:"host"`
	Port         int       `json:"port"`
	Username     string    `json:"username,omitempty"`
	Password     string    `json:"password,omitempty"`
	Method       string    `json:"method,omitempty"`
	Enabled      bool      `json:"enabled"`
	Healthy      bool      `json:"healthy"`
	LatencyMS    int64     `json:"latency_ms"`
	FailureCount int       `json:"failure_count"`
	LastChecked  time.Time `json:"last_checked,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Group struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	ListenHost      string    `json:"listen_host"`
	ListenPort      int       `json:"listen_port"`
	AdvertisedHost  string    `json:"advertised_host"`
	Username        string    `json:"username"`
	Password        string    `json:"password,omitempty"`
	Mode            string    `json:"mode"`
	HealthURL       string    `json:"health_url"`
	IntervalSeconds int       `json:"interval_seconds"`
	ToleranceMS     int       `json:"tolerance_ms"`
	Enabled         bool      `json:"enabled"`
	UpstreamIDs     []int64   `json:"upstream_ids"`
	SelectedID      int64     `json:"selected_upstream_id,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type AccessRule struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	CIDR      string    `json:"cidr"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

type Event struct {
	ID        int64     `json:"id"`
	Level     string    `json:"level"`
	Type      string    `json:"type"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type Revision struct {
	ID         int64     `json:"id"`
	Version    int       `json:"version"`
	Status     string    `json:"status"`
	ConfigJSON string    `json:"config_json,omitempty"`
	Error      string    `json:"error,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type Snapshot struct {
	Upstreams     []Upstream   `json:"upstreams"`
	Groups        []Group      `json:"groups"`
	AccessRules   []AccessRule `json:"access_rules"`
	DirectDomains []string     `json:"direct_domains,omitempty"`
}
