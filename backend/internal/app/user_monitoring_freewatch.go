package app

import (
	"context"
	"errors"
	"time"

	"github.com/TokenFlux/TokenRouter/internal/ops"
)

// user_monitoring_freewatch.go supplies shared probe transport observations to
// authenticated Freewatch readers. These synthetic samples remain separate from
// ordinary user traffic aggregates. The store returns only the installed plugin's
// current probe measurements and omits credentials, account identity, and payloads.

// ReadFreewatchPerformance reads the plugin's shared measurements with a bounded query.
// Authentication belongs to the HTTP handler, matching the plugin's user-visible
// overview. A missing reader returns an explicit error instead of estimated speeds.
func (s userMonitoring) ReadFreewatchPerformance(ctx context.Context) ([]ops.FreewatchPerformance, error) {
	reader, ok := s.metrics.(interface {
		ReadFreewatchPerformance(context.Context) ([]ops.FreewatchPerformance, error)
	})
	if !ok {
		return nil, errors.New("freewatch performance reader is unavailable")
	}
	queryCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return reader.ReadFreewatchPerformance(queryCtx)
}
