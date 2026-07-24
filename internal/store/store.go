package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/noaul/soso/internal/model"
	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db}
	if err := store.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	statements := []string{
		`PRAGMA foreign_keys = ON`,
		`PRAGMA journal_mode = WAL`,
		`PRAGMA busy_timeout = 5000`,
		`CREATE TABLE IF NOT EXISTS upstreams (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            name TEXT NOT NULL UNIQUE,
            type TEXT NOT NULL,
            host TEXT NOT NULL,
            port INTEGER NOT NULL,
            username TEXT NOT NULL DEFAULT '',
            password TEXT NOT NULL DEFAULT '',
            method TEXT NOT NULL DEFAULT '',
            enabled INTEGER NOT NULL DEFAULT 1,
            healthy INTEGER NOT NULL DEFAULT 0,
            latency_ms INTEGER NOT NULL DEFAULT 0,
            failure_count INTEGER NOT NULL DEFAULT 0,
            last_checked TEXT NOT NULL DEFAULT '',
            created_at TEXT NOT NULL,
            updated_at TEXT NOT NULL
        )`,
		`CREATE TABLE IF NOT EXISTS groups (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            name TEXT NOT NULL UNIQUE,
            listen_host TEXT NOT NULL DEFAULT '0.0.0.0',
            listen_port INTEGER NOT NULL UNIQUE,
            advertised_host TEXT NOT NULL DEFAULT '',
            username TEXT NOT NULL,
            password TEXT NOT NULL,
            mode TEXT NOT NULL DEFAULT 'failover',
            health_url TEXT NOT NULL DEFAULT '',
            interval_seconds INTEGER NOT NULL DEFAULT 30,
            tolerance_ms INTEGER NOT NULL DEFAULT 50,
            enabled INTEGER NOT NULL DEFAULT 1,
            selected_upstream_id INTEGER NOT NULL DEFAULT 0,
            created_at TEXT NOT NULL,
            updated_at TEXT NOT NULL
        )`,
		`CREATE TABLE IF NOT EXISTS group_upstreams (
            group_id INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
            upstream_id INTEGER NOT NULL REFERENCES upstreams(id) ON DELETE CASCADE,
            priority INTEGER NOT NULL,
            PRIMARY KEY (group_id, upstream_id)
        )`,
		`CREATE TABLE IF NOT EXISTS access_rules (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            kind TEXT NOT NULL,
            cidr TEXT NOT NULL,
            note TEXT NOT NULL DEFAULT '',
            created_at TEXT NOT NULL,
            UNIQUE(kind, cidr)
        )`,
		`CREATE TABLE IF NOT EXISTS events (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            level TEXT NOT NULL,
            type TEXT NOT NULL,
            message TEXT NOT NULL,
            created_at TEXT NOT NULL
        )`,
		`CREATE TABLE IF NOT EXISTS revisions (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            version INTEGER NOT NULL UNIQUE,
            status TEXT NOT NULL,
            config_json TEXT NOT NULL,
            error TEXT NOT NULL DEFAULT '',
            created_at TEXT NOT NULL
        )`,
		`CREATE TABLE IF NOT EXISTS settings (
            key TEXT PRIMARY KEY,
            value TEXT NOT NULL
        )`,
	}
	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migrate database: %w", err)
		}
	}
	return nil
}

func (s *Store) CreateUpstream(ctx context.Context, item model.Upstream) (model.Upstream, error) {
	now := time.Now().UTC()
	result, err := s.db.ExecContext(ctx, `INSERT INTO upstreams
        (name,type,host,port,username,password,method,enabled,healthy,latency_ms,failure_count,last_checked,created_at,updated_at)
        VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, item.Name, item.Type, item.Host, item.Port, item.Username, item.Password, item.Method,
		boolInt(item.Enabled), boolInt(item.Healthy), item.LatencyMS, item.FailureCount, timeText(item.LastChecked), timeText(now), timeText(now))
	if err != nil {
		return model.Upstream{}, fmt.Errorf("create upstream: %w", err)
	}
	item.ID, _ = result.LastInsertId()
	item.CreatedAt, item.UpdatedAt = now, now
	return item, nil
}

func (s *Store) UpdateUpstream(ctx context.Context, id int64, item model.Upstream) (model.Upstream, error) {
	now := time.Now().UTC()
	result, err := s.db.ExecContext(ctx, `UPDATE upstreams SET name=?,type=?,host=?,port=?,username=?,password=?,method=?,enabled=?,updated_at=? WHERE id=?`,
		item.Name, item.Type, item.Host, item.Port, item.Username, item.Password, item.Method, boolInt(item.Enabled), timeText(now), id)
	if err != nil {
		return model.Upstream{}, fmt.Errorf("update upstream: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return model.Upstream{}, sql.ErrNoRows
	}
	return s.GetUpstream(ctx, id)
}

func (s *Store) GetUpstream(ctx context.Context, id int64) (model.Upstream, error) {
	row := s.db.QueryRowContext(ctx, upstreamSelect+` WHERE id=?`, id)
	return scanUpstream(row)
}

func (s *Store) ListUpstreams(ctx context.Context) ([]model.Upstream, error) {
	rows, err := s.db.QueryContext(ctx, upstreamSelect+` ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Upstream, 0)
	for rows.Next() {
		item, err := scanUpstream(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) DeleteUpstream(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM upstreams WHERE id=?`, id)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) UpdateHealth(ctx context.Context, id int64, healthy bool, latencyMS int64, failureCount int) error {
	result, err := s.db.ExecContext(ctx, `UPDATE upstreams SET healthy=?,latency_ms=?,failure_count=?,last_checked=?,updated_at=? WHERE id=?`,
		boolInt(healthy), latencyMS, failureCount, timeText(time.Now().UTC()), timeText(time.Now().UTC()), id)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) CreateGroup(ctx context.Context, item model.Group) (model.Group, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Group{}, err
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, `INSERT INTO groups
        (name,listen_host,listen_port,advertised_host,username,password,mode,health_url,interval_seconds,tolerance_ms,enabled,selected_upstream_id,created_at,updated_at)
        VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, item.Name, valueOr(item.ListenHost, "0.0.0.0"), item.ListenPort, item.AdvertisedHost, item.Username,
		item.Password, valueOr(item.Mode, "failover"), item.HealthURL, valueOrInt(item.IntervalSeconds, 30), valueOrInt(item.ToleranceMS, 50),
		boolInt(item.Enabled), item.SelectedID, timeText(now), timeText(now))
	if err != nil {
		return model.Group{}, fmt.Errorf("create group: %w", err)
	}
	item.ID, _ = result.LastInsertId()
	if err := replaceGroupUpstreams(ctx, tx, item.ID, item.UpstreamIDs); err != nil {
		return model.Group{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Group{}, err
	}
	return s.GetGroup(ctx, item.ID)
}

func (s *Store) UpdateGroup(ctx context.Context, id int64, item model.Group) (model.Group, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Group{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE groups SET name=?,listen_host=?,listen_port=?,advertised_host=?,username=?,password=?,mode=?,health_url=?,interval_seconds=?,tolerance_ms=?,enabled=?,updated_at=? WHERE id=?`,
		item.Name, valueOr(item.ListenHost, "0.0.0.0"), item.ListenPort, item.AdvertisedHost, item.Username, item.Password,
		valueOr(item.Mode, "failover"), item.HealthURL, valueOrInt(item.IntervalSeconds, 30), valueOrInt(item.ToleranceMS, 50), boolInt(item.Enabled), timeText(time.Now().UTC()), id)
	if err != nil {
		return model.Group{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return model.Group{}, sql.ErrNoRows
	}
	if err := replaceGroupUpstreams(ctx, tx, id, item.UpstreamIDs); err != nil {
		return model.Group{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Group{}, err
	}
	return s.GetGroup(ctx, id)
}

func (s *Store) GetGroup(ctx context.Context, id int64) (model.Group, error) {
	row := s.db.QueryRowContext(ctx, groupSelect+` WHERE id=?`, id)
	item, err := scanGroup(row)
	if err != nil {
		return model.Group{}, err
	}
	item.UpstreamIDs, err = s.groupUpstreamIDs(ctx, item.ID)
	return item, err
}

func (s *Store) ListGroups(ctx context.Context) ([]model.Group, error) {
	rows, err := s.db.QueryContext(ctx, groupSelect+` ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Group, 0)
	for rows.Next() {
		item, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range items {
		items[i].UpstreamIDs, err = s.groupUpstreamIDs(ctx, items[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (s *Store) DeleteGroup(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM groups WHERE id=?`, id)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func replaceGroupUpstreams(ctx context.Context, tx *sql.Tx, groupID int64, upstreamIDs []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM group_upstreams WHERE group_id=?`, groupID); err != nil {
		return err
	}
	for priority, upstreamID := range upstreamIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO group_upstreams(group_id,upstream_id,priority) VALUES(?,?,?)`, groupID, upstreamID, priority); err != nil {
			return fmt.Errorf("attach upstream to group: %w", err)
		}
	}
	return nil
}

func (s *Store) groupUpstreamIDs(ctx context.Context, groupID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT upstream_id FROM group_upstreams WHERE group_id=? ORDER BY priority`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) ReplaceAccessRules(ctx context.Context, rules []model.AccessRule) ([]model.AccessRule, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM access_rules`); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for i := range rules {
		result, err := tx.ExecContext(ctx, `INSERT INTO access_rules(kind,cidr,note,created_at) VALUES(?,?,?,?)`, rules[i].Kind, rules[i].CIDR, rules[i].Note, timeText(now))
		if err != nil {
			return nil, fmt.Errorf("replace access rules: %w", err)
		}
		rules[i].ID, _ = result.LastInsertId()
		rules[i].CreatedAt = now
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return rules, nil
}

func (s *Store) AccessRules(ctx context.Context) ([]model.AccessRule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,cidr,note,created_at FROM access_rules ORDER BY kind,cidr`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.AccessRule, 0)
	for rows.Next() {
		var item model.AccessRule
		var created string
		if err := rows.Scan(&item.ID, &item.Kind, &item.CIDR, &item.Note, &created); err != nil {
			return nil, err
		}
		item.CreatedAt = parseTime(created)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) Snapshot(ctx context.Context) (model.Snapshot, error) {
	upstreams, err := s.ListUpstreams(ctx)
	if err != nil {
		return model.Snapshot{}, err
	}
	groups, err := s.ListGroups(ctx)
	if err != nil {
		return model.Snapshot{}, err
	}
	rules, err := s.AccessRules(ctx)
	if err != nil {
		return model.Snapshot{}, err
	}
	domains, err := s.DirectDomains(ctx)
	if err != nil {
		return model.Snapshot{}, err
	}
	return model.Snapshot{Upstreams: upstreams, Groups: groups, AccessRules: rules, DirectDomains: domains}, nil
}

func (s *Store) SetDirectDomains(ctx context.Context, domains []string) error {
	data, err := json.Marshal(domains)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES('direct_domains',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, string(data))
	return err
}

func (s *Store) DirectDomains(ctx context.Context) ([]string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key='direct_domains'`).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var domains []string
	if err := json.Unmarshal([]byte(value), &domains); err != nil {
		return nil, err
	}
	return domains, nil
}

func (s *Store) AddEvent(ctx context.Context, event model.Event) error {
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO events(level,type,message,created_at) VALUES(?,?,?,?)`, event.Level, event.Type, event.Message, timeText(event.CreatedAt))
	return err
}

func (s *Store) ListEvents(ctx context.Context, limit int) ([]model.Event, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,level,type,message,created_at FROM events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Event, 0)
	for rows.Next() {
		var item model.Event
		var created string
		if err := rows.Scan(&item.ID, &item.Level, &item.Type, &item.Message, &created); err != nil {
			return nil, err
		}
		item.CreatedAt = parseTime(created)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateRevision(ctx context.Context, status, configJSON, errorText string) (model.Revision, error) {
	var version int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0)+1 FROM revisions`).Scan(&version); err != nil {
		return model.Revision{}, err
	}
	now := time.Now().UTC()
	result, err := s.db.ExecContext(ctx, `INSERT INTO revisions(version,status,config_json,error,created_at) VALUES(?,?,?,?,?)`, version, status, configJSON, errorText, timeText(now))
	if err != nil {
		return model.Revision{}, err
	}
	id, _ := result.LastInsertId()
	return model.Revision{ID: id, Version: version, Status: status, ConfigJSON: configJSON, Error: errorText, CreatedAt: now}, nil
}

func (s *Store) UpdateRevision(ctx context.Context, id int64, status, errorText string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE revisions SET status=?,error=? WHERE id=?`, status, errorText, id)
	return err
}

func (s *Store) ListRevisions(ctx context.Context, limit int) ([]model.Revision, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,version,status,config_json,error,created_at FROM revisions ORDER BY version DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Revision, 0)
	for rows.Next() {
		var item model.Revision
		var created string
		if err := rows.Scan(&item.ID, &item.Version, &item.Status, &item.ConfigJSON, &item.Error, &created); err != nil {
			return nil, err
		}
		item.CreatedAt = parseTime(created)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetRevision(ctx context.Context, id int64) (model.Revision, error) {
	var item model.Revision
	var created string
	err := s.db.QueryRowContext(ctx, `SELECT id,version,status,config_json,error,created_at FROM revisions WHERE id=?`, id).
		Scan(&item.ID, &item.Version, &item.Status, &item.ConfigJSON, &item.Error, &created)
	item.CreatedAt = parseTime(created)
	return item, err
}

func (s *Store) SeedDemo(ctx context.Context) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM upstreams`).Scan(&count); err != nil || count > 0 {
		return err
	}
	primary, err := s.CreateUpstream(ctx, model.Upstream{Name: "USVPS-SS", Type: "shadowsocks", Host: "192.0.2.10", Port: 30003, Method: "aes-128-gcm", Password: "demo-upstream-secret", Enabled: true, Healthy: true, LatencyMS: 39})
	if err != nil {
		return err
	}
	backup, err := s.CreateUpstream(ctx, model.Upstream{Name: "ss-landing", Type: "shadowsocks", Host: "192.0.2.11", Port: 20001, Method: "aes-128-gcm", Password: "demo-backup-secret", Enabled: true, Healthy: true, LatencyMS: 62})
	if err != nil {
		return err
	}
	_, err = s.CreateGroup(ctx, model.Group{Name: "house-primary", ListenHost: "0.0.0.0", ListenPort: 31888, AdvertisedHost: "proxy.example.com", Username: "client", Password: "change-me", Mode: "failover", HealthURL: "https://www.gstatic.com/generate_204", IntervalSeconds: 30, ToleranceMS: 80, Enabled: true, UpstreamIDs: []int64{primary.ID, backup.ID}})
	if err != nil {
		return err
	}
	_, err = s.ReplaceAccessRules(ctx, []model.AccessRule{{Kind: "allow", CIDR: "198.51.100.7/32", Note: "Example server"}, {Kind: "deny", CIDR: "203.0.113.0/24", Note: "Example blocked range"}})
	if err != nil {
		return err
	}
	return s.AddEvent(ctx, model.Event{Level: "info", Type: "system", Message: "演练工作区已初始化"})
}

const upstreamSelect = `SELECT id,name,type,host,port,username,password,method,enabled,healthy,latency_ms,failure_count,last_checked,created_at,updated_at FROM upstreams`
const groupSelect = `SELECT id,name,listen_host,listen_port,advertised_host,username,password,mode,health_url,interval_seconds,tolerance_ms,enabled,selected_upstream_id,created_at,updated_at FROM groups`

type scanner interface{ Scan(...any) error }

func scanUpstream(row scanner) (model.Upstream, error) {
	var item model.Upstream
	var enabled, healthy int
	var lastChecked, created, updated string
	err := row.Scan(&item.ID, &item.Name, &item.Type, &item.Host, &item.Port, &item.Username, &item.Password, &item.Method,
		&enabled, &healthy, &item.LatencyMS, &item.FailureCount, &lastChecked, &created, &updated)
	item.Enabled, item.Healthy = enabled != 0, healthy != 0
	item.LastChecked, item.CreatedAt, item.UpdatedAt = parseTime(lastChecked), parseTime(created), parseTime(updated)
	return item, err
}

func scanGroup(row scanner) (model.Group, error) {
	var item model.Group
	var enabled int
	var created, updated string
	err := row.Scan(&item.ID, &item.Name, &item.ListenHost, &item.ListenPort, &item.AdvertisedHost, &item.Username, &item.Password,
		&item.Mode, &item.HealthURL, &item.IntervalSeconds, &item.ToleranceMS, &enabled, &item.SelectedID, &created, &updated)
	item.Enabled = enabled != 0
	item.CreatedAt, item.UpdatedAt = parseTime(created), parseTime(updated)
	return item, err
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func timeText(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func parseTime(value string) time.Time {
	parsed, _ := time.Parse(time.RFC3339Nano, value)
	return parsed
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func valueOrInt(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}
