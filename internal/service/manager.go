package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/noaul/soso/internal/configgen"
	"github.com/noaul/soso/internal/model"
	"github.com/noaul/soso/internal/store"
)

type Runner interface {
	Run(ctx context.Context, name string, args ...string) error
}

type OSRunner struct{}

func (OSRunner) Run(ctx context.Context, name string, args ...string) error {
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err == nil {
		return nil
	}
	message := strings.TrimSpace(string(output))
	if len(message) > 500 {
		message = message[:500]
	}
	if message == "" {
		message = err.Error()
	}
	return errors.New(message)
}

type Manager struct {
	Store       *store.Store
	Binary      string
	ConfigPath  string
	ServiceName string
	Runner      Runner
	DryRun      bool
}

func (m Manager) Validate(ctx context.Context) ([]byte, error) {
	snapshot, err := m.Store.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	config, err := configgen.Build(snapshot)
	if err != nil {
		return nil, err
	}
	if m.DryRun {
		return config, nil
	}
	tempPath, cleanup, err := writeCandidate(m.ConfigPath, config)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	if err := m.runner().Run(ctx, valueOr(m.Binary, "sing-box"), "check", "-c", tempPath); err != nil {
		return nil, fmt.Errorf("sing-box validation failed: %w", err)
	}
	return config, nil
}

func (m Manager) Apply(ctx context.Context) (model.Revision, error) {
	config, err := m.Validate(ctx)
	if err != nil {
		return model.Revision{}, err
	}
	revision, err := m.Store.CreateRevision(ctx, "pending", string(config), "")
	if err != nil {
		return model.Revision{}, err
	}
	previous, hadPrevious, err := readOptional(m.ConfigPath)
	if err != nil {
		_ = m.Store.UpdateRevision(ctx, revision.ID, "failed", "could not read active config")
		return model.Revision{}, err
	}
	if err := atomicWrite(m.ConfigPath, config); err != nil {
		_ = m.Store.UpdateRevision(ctx, revision.ID, "failed", "could not replace active config")
		return model.Revision{}, err
	}
	if !m.DryRun {
		if err := m.restart(ctx); err != nil {
			restoreErr := restorePrevious(m.ConfigPath, previous, hadPrevious)
			if restoreErr == nil {
				_ = m.restart(ctx)
			}
			message := "service restart failed; previous config restored"
			if restoreErr != nil {
				message = "service restart failed and previous config restore failed"
			}
			_ = m.Store.UpdateRevision(ctx, revision.ID, "failed", message)
			_ = m.Store.AddEvent(ctx, model.Event{Level: "error", Type: "apply", Message: message})
			return model.Revision{}, fmt.Errorf("%s: %w", message, err)
		}
	}
	if err := m.Store.UpdateRevision(ctx, revision.ID, "applied", ""); err != nil {
		return model.Revision{}, err
	}
	revision.Status = "applied"
	_ = m.Store.AddEvent(ctx, model.Event{Level: "info", Type: "apply", Message: fmt.Sprintf("配置 v%d 已应用", revision.Version)})
	return revision, nil
}

func (m Manager) Rollback(ctx context.Context, revisionID int64) (model.Revision, error) {
	target, err := m.Store.GetRevision(ctx, revisionID)
	if err != nil {
		return model.Revision{}, err
	}
	if strings.TrimSpace(target.ConfigJSON) == "" {
		return model.Revision{}, errors.New("revision contains no configuration")
	}
	if !m.DryRun {
		tempPath, cleanup, err := writeCandidate(m.ConfigPath, []byte(target.ConfigJSON))
		if err != nil {
			return model.Revision{}, err
		}
		defer cleanup()
		if err := m.runner().Run(ctx, valueOr(m.Binary, "sing-box"), "check", "-c", tempPath); err != nil {
			return model.Revision{}, fmt.Errorf("rollback validation failed: %w", err)
		}
	}
	previous, hadPrevious, err := readOptional(m.ConfigPath)
	if err != nil {
		return model.Revision{}, fmt.Errorf("read active config before rollback: %w", err)
	}
	if err := atomicWrite(m.ConfigPath, []byte(target.ConfigJSON)); err != nil {
		return model.Revision{}, err
	}
	if !m.DryRun {
		if err := m.restart(ctx); err != nil {
			restoreErr := restorePrevious(m.ConfigPath, previous, hadPrevious)
			if restoreErr == nil {
				_ = m.restart(ctx)
			}
			message := "rollback restart failed; active config restored"
			if restoreErr != nil {
				message = "rollback restart failed and active config restore failed"
			}
			_ = m.Store.AddEvent(ctx, model.Event{Level: "error", Type: "rollback", Message: message})
			return model.Revision{}, fmt.Errorf("%s: %w", message, err)
		}
	}
	revision, err := m.Store.CreateRevision(ctx, "applied", target.ConfigJSON, "")
	if err != nil {
		return model.Revision{}, err
	}
	_ = m.Store.AddEvent(ctx, model.Event{Level: "warning", Type: "rollback", Message: fmt.Sprintf("已回滚到配置 v%d", target.Version)})
	return revision, nil
}

func (m Manager) restart(ctx context.Context) error {
	return m.runner().Run(ctx, "systemctl", "restart", valueOr(m.ServiceName, "sing-box"))
}

func (m Manager) runner() Runner {
	if m.Runner != nil {
		return m.Runner
	}
	return OSRunner{}
}

func writeCandidate(configPath string, data []byte) (string, func(), error) {
	dir := filepath.Dir(configPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", func() {}, err
	}
	file, err := os.CreateTemp(dir, ".soso-candidate-*.json")
	if err != nil {
		return "", func() {}, err
	}
	name := file.Name()
	cleanup := func() { _ = os.Remove(name) }
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		cleanup()
		return "", func() {}, err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		cleanup()
		return "", func() {}, err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		cleanup()
		return "", func() {}, err
	}
	if err := file.Close(); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return name, cleanup, nil
}

func atomicWrite(path string, data []byte) error {
	tempPath, cleanup, err := writeCandidate(path, data)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("activate config: %w", err)
	}
	return nil
}

func readOptional(path string) ([]byte, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	return data, err == nil, err
}

func restorePrevious(path string, previous []byte, hadPrevious bool) error {
	if !hadPrevious {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return atomicWrite(path, previous)
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
