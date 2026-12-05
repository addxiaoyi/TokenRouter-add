package httpapi

import (
	"context"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
	"github.com/TokenFlux/TokenRouter/internal/ops"
	"github.com/TokenFlux/TokenRouter/internal/server/httpx"
)

// user_monitoring.go exposes aggregate service health to authenticated users.
// The application reader derives permitted groups from current grants, and this
// endpoint supplies only authenticated identity and a bounded window. Private
// response caching is disabled to avoid retaining revoked group access.

const (
	// maxMonitoringOffers bounds model observations to one marketplace catalog page.
	maxMonitoringOffers = 24
)

// UserMonitoringReader supplies permission-scoped observations without administrative details.
type UserMonitoringReader interface {
	// Read resolves the user's current groups and returns a bounded observation window.
	Read(context.Context, int64, int) (ops.UserMonitoring, error)
}

// UserModelMonitoringReader supplies independent observations for quoted model offers.
type UserModelMonitoringReader interface {
	// ReadModels returns observations only for visible requested group and model pairs.
	ReadModels(context.Context, int64, []ops.MonitoringModelOffer) (ops.UserModelMonitoring, error)
}

// UserMonitoringHandler exposes permission-aware group and optional model observation queries.
type UserMonitoringHandler struct {
	reader UserMonitoringReader      // authorized group aggregate reader
	models UserModelMonitoringReader // optional exact model aggregate reader
}

// NewUserMonitoringHandler binds authorized aggregate readers without fetching private data.
// Readers implementing model observations enable the model route as well. Group-only
// integrations remain valid and receive an explicit error for unsupported model reads.
func NewUserMonitoringHandler(reader UserMonitoringReader) *UserMonitoringHandler {
	models, _ := reader.(UserModelMonitoringReader)
	return &UserMonitoringHandler{reader: reader, models: models}
}

// ReadModels validates a bounded list of quoted model identities before reading.
// Each offer uses group_id:model with the first colon separating its group.
// Remaining colons and vendor slashes belong to the exact model identifier.
func (h *UserMonitoringHandler) ReadModels(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	subject, ok := authctx.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		httpx.Unauthorized(c, "User not authenticated")
		return
	}
	values := c.QueryArray("offer")
	if len(values) == 0 || len(values) > maxMonitoringOffers {
		httpx.BadRequest(c, "Supply between 1 and 24 model offers")
		return
	}
	offers := make([]ops.MonitoringModelOffer, 0, len(values))
	for _, value := range values {
		group, model, found := strings.Cut(value, ":")
		id, err := strconv.ParseInt(group, 10, 64)
		if !found || err != nil || id <= 0 || strings.TrimSpace(model) == "" {
			httpx.BadRequest(c, "Model offers must use group_id:model")
			return
		}
		offers = append(offers, ops.MonitoringModelOffer{GroupID: id, Model: model})
	}
	if h.models == nil {
		httpx.InternalError(c, "Model monitoring is unavailable")
		return
	}
	view, err := h.models.ReadModels(c.Request.Context(), subject.UserID, offers)
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	httpx.Success(c, view)
}

// Read returns service summaries for the current user over 1, 24, 72, or 168 hours.
// Unknown windows and missing identity are rejected before any query, and the
// supplied request context cancels both permission and observation reads.
func (h *UserMonitoringHandler) Read(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	subject, ok := authctx.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		httpx.Unauthorized(c, "User not authenticated")
		return
	}
	hours, err := strconv.Atoi(c.DefaultQuery("hours", "24"))
	if err != nil || (hours != 1 && hours != 24 && hours != 72 && hours != 168) {
		httpx.BadRequest(c, "Monitoring window must be 1, 24, 72, or 168 hours")
		return
	}
	view, err := h.reader.Read(c.Request.Context(), subject.UserID, hours)
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	httpx.Success(c, view)
}

// RegisterUserMonitoring mounts aggregate reads behind authentication and heavy-query limits.
func RegisterUserMonitoring(group *gin.RouterGroup, h *UserMonitoringHandler, heavy gin.HandlerFunc) {
	group.GET("/monitoring", heavy, h.Read)
	group.GET("/monitoring/models", heavy, h.ReadModels)
	group.GET("/monitoring/freewatch/performance", heavy, h.ReadFreewatchPerformance)
}
