package httpapi

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/noaul/soso/internal/configgen"
	"github.com/noaul/soso/internal/model"
	"github.com/noaul/soso/internal/service"
	"github.com/noaul/soso/internal/store"
)

type Server struct {
	Store         *store.Store
	Manager       service.Manager
	Checker       service.Checker
	Web           fs.FS
	AdminUser     string
	AdminPassword string
}

type Summary struct {
	HealthyUpstreams int   `json:"healthy_upstreams"`
	EnabledUpstreams int   `json:"enabled_upstreams"`
	EnabledGroups    int   `json:"enabled_groups"`
	P50LatencyMS     int64 `json:"p50_latency_ms"`
	RecentFailures   int   `json:"recent_failures"`
}

type GroupView struct {
	model.Group
	Link string `json:"link"`
}

type StateResponse struct {
	Summary       Summary            `json:"summary"`
	Upstreams     []model.Upstream   `json:"upstreams"`
	Groups        []GroupView        `json:"groups"`
	AccessRules   []model.AccessRule `json:"access_rules"`
	DirectDomains []string           `json:"direct_domains"`
	Events        []model.Event      `json:"events"`
	Revisions     []model.Revision   `json:"revisions"`
	System        map[string]any     `json:"system"`
}

func (s Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/upstreams", s.handleListUpstreams)
	mux.HandleFunc("POST /api/upstreams", s.handleCreateUpstream)
	mux.HandleFunc("PUT /api/upstreams/{id}", s.handleUpdateUpstream)
	mux.HandleFunc("DELETE /api/upstreams/{id}", s.handleDeleteUpstream)
	mux.HandleFunc("POST /api/upstreams/{id}/check", s.handleCheckUpstream)
	mux.HandleFunc("GET /api/groups", s.handleListGroups)
	mux.HandleFunc("POST /api/groups", s.handleCreateGroup)
	mux.HandleFunc("PUT /api/groups/{id}", s.handleUpdateGroup)
	mux.HandleFunc("DELETE /api/groups/{id}", s.handleDeleteGroup)
	mux.HandleFunc("PUT /api/access", s.handleAccess)
	mux.HandleFunc("POST /api/config/validate", s.handleValidate)
	mux.HandleFunc("POST /api/config/apply", s.handleApply)
	mux.HandleFunc("POST /api/config/rollback", s.handleRollback)
	mux.HandleFunc("GET /api/config/export", s.handleExport)
	mux.HandleFunc("/", s.handleStatic)
	return s.security(s.auth(mux))
}

func (s Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s Server) handleState(w http.ResponseWriter, r *http.Request) {
	upstreams, err := s.Store.ListUpstreams(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	groups, err := s.Store.ListGroups(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	rules, err := s.Store.AccessRules(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	domains, err := s.Store.DirectDomains(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	events, _ := s.Store.ListEvents(r.Context(), 20)
	revisions, _ := s.Store.ListRevisions(r.Context(), 20)
	views := make([]GroupView, 0, len(groups))
	for _, group := range groups {
		views = append(views, GroupView{Group: group, Link: configgen.SOCKSLink(group)})
	}
	writeJSON(w, http.StatusOK, StateResponse{
		Summary: summarize(upstreams, groups), Upstreams: upstreams, Groups: views,
		AccessRules: rules, DirectDomains: domains, Events: events, Revisions: revisions,
		System: map[string]any{"dry_run": s.Manager.DryRun, "validation": validationMode(s.Manager.DryRun)},
	})
}

func (s Server) handleListUpstreams(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListUpstreams(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s Server) handleCreateUpstream(w http.ResponseWriter, r *http.Request) {
	var item model.Upstream
	if !decodeJSON(w, r, &item) {
		return
	}
	if message := validateUpstream(item); message != "" {
		writeAPIError(w, http.StatusBadRequest, message)
		return
	}
	created, err := s.Store.CreateUpstream(r.Context(), item)
	if err != nil {
		writeError(w, err)
		return
	}
	_ = s.Store.AddEvent(r.Context(), model.Event{Level: "info", Type: "upstream", Message: fmt.Sprintf("已创建上游 %s", created.Name)})
	writeJSON(w, http.StatusCreated, created)
}

func (s Server) handleUpdateUpstream(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var item model.Upstream
	if !decodeJSON(w, r, &item) {
		return
	}
	if message := validateUpstream(item); message != "" {
		writeAPIError(w, http.StatusBadRequest, message)
		return
	}
	updated, err := s.Store.UpdateUpstream(r.Context(), id, item)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s Server) handleDeleteUpstream(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Store.DeleteUpstream(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s Server) handleCheckUpstream(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	item, err := s.Checker.CheckOne(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"upstream": item, "healthy": false, "error": "health check failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"upstream": item, "healthy": true})
}

func (s Server) handleListGroups(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListGroups(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	views := make([]GroupView, 0, len(items))
	for _, item := range items {
		views = append(views, GroupView{Group: item, Link: configgen.SOCKSLink(item)})
	}
	writeJSON(w, http.StatusOK, views)
}

func (s Server) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	var item model.Group
	if !decodeJSON(w, r, &item) {
		return
	}
	if message := validateGroup(item); message != "" {
		writeAPIError(w, http.StatusBadRequest, message)
		return
	}
	created, err := s.Store.CreateGroup(r.Context(), item)
	if err != nil {
		writeError(w, err)
		return
	}
	_ = s.Store.AddEvent(r.Context(), model.Event{Level: "info", Type: "group", Message: fmt.Sprintf("已创建聚合组 %s", created.Name)})
	writeJSON(w, http.StatusCreated, GroupView{Group: created, Link: configgen.SOCKSLink(created)})
}

func (s Server) handleUpdateGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var item model.Group
	if !decodeJSON(w, r, &item) {
		return
	}
	if message := validateGroup(item); message != "" {
		writeAPIError(w, http.StatusBadRequest, message)
		return
	}
	updated, err := s.Store.UpdateGroup(r.Context(), id, item)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, GroupView{Group: updated, Link: configgen.SOCKSLink(updated)})
}

func (s Server) handleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Store.DeleteGroup(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s Server) handleAccess(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Rules         []model.AccessRule `json:"rules"`
		DirectDomains []string           `json:"direct_domains"`
	}
	if !decodeJSON(w, r, &payload) {
		return
	}
	for _, rule := range payload.Rules {
		if rule.Kind != "allow" && rule.Kind != "deny" {
			writeAPIError(w, http.StatusBadRequest, "rule kind must be allow or deny")
			return
		}
		if _, _, err := net.ParseCIDR(rule.CIDR); err != nil {
			writeAPIError(w, http.StatusBadRequest, fmt.Sprintf("invalid CIDR: %s", rule.CIDR))
			return
		}
	}
	if _, err := s.Store.ReplaceAccessRules(r.Context(), payload.Rules); err != nil {
		writeError(w, err)
		return
	}
	if err := s.Store.SetDirectDomains(r.Context(), cleanDomains(payload.DirectDomains)); err != nil {
		writeError(w, err)
		return
	}
	_ = s.Store.AddEvent(r.Context(), model.Event{Level: "info", Type: "access", Message: "访问规则已更新"})
	writeJSON(w, http.StatusOK, map[string]any{"rules": payload.Rules, "direct_domains": cleanDomains(payload.DirectDomains)})
}

func (s Server) handleValidate(w http.ResponseWriter, r *http.Request) {
	if !decodeEmptyJSON(w, r) {
		return
	}
	config, err := s.Manager.Validate(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true, "mode": validationMode(s.Manager.DryRun), "bytes": len(config)})
}

func (s Server) handleApply(w http.ResponseWriter, r *http.Request) {
	if !decodeEmptyJSON(w, r) {
		return
	}
	revision, err := s.Manager.Apply(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, revision)
}

func (s Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		RevisionID int64 `json:"revision_id"`
	}
	if !decodeJSON(w, r, &payload) {
		return
	}
	if payload.RevisionID <= 0 {
		writeAPIError(w, http.StatusBadRequest, "revision_id is required")
		return
	}
	revision, err := s.Manager.Rollback(r.Context(), payload.RevisionID)
	if err != nil {
		writeAPIError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, revision)
}

func (s Server) handleExport(w http.ResponseWriter, r *http.Request) {
	config, err := s.Manager.Validate(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="soso-sing-box.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(config)
}

func (s Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	if s.Web == nil {
		http.NotFound(w, r)
		return
	}
	requested := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if requested == "." || requested == "" {
		requested = "index.html"
	}
	data, err := fs.ReadFile(s.Web, requested)
	if err != nil {
		data, err = fs.ReadFile(s.Web, "index.html")
		requested = "index.html"
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if contentType := mime.TypeByExtension(path.Ext(requested)); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	if strings.HasPrefix(requested, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s Server) auth(next http.Handler) http.Handler {
	if s.AdminUser == "" && s.AdminPassword == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, ok := r.BasicAuth()
		userOK := subtle.ConstantTimeCompare([]byte(username), []byte(s.AdminUser)) == 1
		passwordOK := subtle.ConstantTimeCompare([]byte(password), []byte(s.AdminPassword)) == 1
		if !ok || !userOK || !passwordOK {
			w.Header().Set("WWW-Authenticate", `Basic realm="Soso", charset="UTF-8"`)
			writeAPIError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s Server) security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; connect-src 'self'")
		next.ServeHTTP(w, r)
	})
}

func summarize(upstreams []model.Upstream, groups []model.Group) Summary {
	result := Summary{}
	latencies := make([]int64, 0)
	for _, item := range upstreams {
		if !item.Enabled {
			continue
		}
		result.EnabledUpstreams++
		if item.Healthy {
			result.HealthyUpstreams++
			latencies = append(latencies, item.LatencyMS)
		} else if item.FailureCount > 0 {
			result.RecentFailures++
		}
	}
	for _, group := range groups {
		if group.Enabled {
			result.EnabledGroups++
		}
	}
	if len(latencies) > 0 {
		sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
		result.P50LatencyMS = latencies[(len(latencies)-1)/2]
	}
	return result
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeAPIError(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		writeAPIError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return false
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid JSON payload")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeAPIError(w, http.StatusBadRequest, "request must contain one JSON object")
		return false
	}
	return true
}

func decodeEmptyJSON(w http.ResponseWriter, r *http.Request) bool {
	var payload map[string]any
	return decodeJSON(w, r, &payload)
}

func validateUpstream(item model.Upstream) string {
	if strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.Host) == "" || item.Port < 1 || item.Port > 65535 {
		return "name, host and valid port are required"
	}
	if item.Type != "socks5" && item.Type != "shadowsocks" {
		return "type must be socks5 or shadowsocks"
	}
	if item.Type == "shadowsocks" && (item.Method == "" || item.Password == "") {
		return "Shadowsocks method and password are required"
	}
	return ""
}

func validateGroup(item model.Group) string {
	if strings.TrimSpace(item.Name) == "" || item.ListenPort < 1 || item.ListenPort > 65535 {
		return "name and valid listen port are required"
	}
	if item.Username == "" || item.Password == "" {
		return "SOCKS5 username and password are required"
	}
	if len(item.UpstreamIDs) == 0 {
		return "at least one upstream is required"
	}
	if item.Mode != "failover" && item.Mode != "latency" {
		return "mode must be failover or latency"
	}
	return ""
}

func cleanDomains(items []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.ToLower(strings.TrimSpace(item))
		item = strings.TrimPrefix(item, "https://")
		item = strings.TrimPrefix(item, "http://")
		item = strings.TrimSuffix(item, "/")
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}
	sort.Strings(result)
	return result
}

func validationMode(dryRun bool) string {
	if dryRun {
		return "structural"
	}
	return "sing-box"
}

func writeError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeAPIError(w, http.StatusNotFound, "resource not found")
		return
	}
	message := "request failed"
	if strings.Contains(strings.ToLower(err.Error()), "unique constraint") {
		message = "name, port or address already exists"
	}
	writeAPIError(w, http.StatusInternalServerError, message)
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
