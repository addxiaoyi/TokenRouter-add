package httpapi

import (
	"context"

	"github.com/gin-gonic/gin"

	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
	"github.com/TokenFlux/TokenRouter/internal/ops"
	"github.com/TokenFlux/TokenRouter/internal/server/httpx"
)

// freewatch.go exposes shared probe transport measurements to authenticated users.
// The same audience can read the installed plugin's monitoring page. Responses
// contain only current probe identity and performance, while private caching is
// disabled and the route retains the monitoring query limiter.

// ReadFreewatchPerformance returns original gateway measurements for current plugin probes.
// Authentication precedes storage access. Integrations without a performance
// reader return an explicit error, allowing the page to mark speeds unavailable.
func (h *UserMonitoringHandler) ReadFreewatchPerformance(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	subject, ok := authctx.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		httpx.Unauthorized(c, "User not authenticated")
		return
	}
	reader, ok := h.reader.(interface {
		ReadFreewatchPerformance(context.Context) ([]ops.FreewatchPerformance, error)
	})
	if !ok {
		httpx.InternalError(c, "Freewatch performance is unavailable")
		return
	}
	measurements, err := reader.ReadFreewatchPerformance(c.Request.Context())
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	httpx.Success(c, measurements)
}
