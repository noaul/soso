package service

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/noaul/soso/internal/model"
	"github.com/noaul/soso/internal/store"
)

type Checker struct {
	Store    *store.Store
	Timeout  time.Duration
	Interval time.Duration
}

func (c Checker) CheckOne(ctx context.Context, id int64) (model.Upstream, error) {
	item, err := c.Store.GetUpstream(ctx, id)
	if err != nil {
		return model.Upstream{}, err
	}
	if !item.Enabled {
		return item, fmt.Errorf("upstream %q is disabled", item.Name)
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	started := time.Now()
	connection, dialErr := (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", net.JoinHostPort(item.Host, fmt.Sprint(item.Port)))
	latency := time.Since(started).Milliseconds()
	if latency < 0 {
		latency = 0
	}
	now := time.Now().UTC()
	wasHealthy := item.Healthy
	if dialErr == nil {
		_ = connection.Close()
		item.Healthy = true
		item.LatencyMS = latency
		item.FailureCount = 0
		item.LastChecked = now
		if err := c.Store.UpdateHealth(ctx, id, true, latency, 0); err != nil {
			return item, err
		}
		if !wasHealthy && !item.LastChecked.IsZero() {
			_ = c.Store.AddEvent(ctx, model.Event{Level: "info", Type: "health", Message: fmt.Sprintf("%s 已恢复，延迟 %d ms", item.Name, latency)})
		}
		return item, nil
	}
	item.Healthy = false
	item.LatencyMS = latency
	item.FailureCount++
	item.LastChecked = now
	if err := c.Store.UpdateHealth(ctx, id, false, latency, item.FailureCount); err != nil {
		return item, err
	}
	if wasHealthy || item.FailureCount == 1 || item.FailureCount == 3 {
		_ = c.Store.AddEvent(ctx, model.Event{Level: "warning", Type: "health", Message: fmt.Sprintf("%s 健康检查失败（连续 %d 次）", item.Name, item.FailureCount)})
	}
	return item, fmt.Errorf("upstream %q health check failed: %w", item.Name, dialErr)
}

func (c Checker) CheckAll(ctx context.Context) []model.Upstream {
	items, err := c.Store.ListUpstreams(ctx)
	if err != nil {
		return nil
	}
	checked := make([]model.Upstream, 0, len(items))
	for _, item := range items {
		if !item.Enabled {
			checked = append(checked, item)
			continue
		}
		result, _ := c.CheckOne(ctx, item.ID)
		checked = append(checked, result)
	}
	return checked
}

func (c Checker) Start(ctx context.Context) {
	interval := c.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	go func() {
		c.CheckAll(ctx)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c.CheckAll(ctx)
			}
		}
	}()
}
