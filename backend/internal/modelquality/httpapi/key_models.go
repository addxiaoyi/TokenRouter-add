package httpapi

import (
	"context"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/TokenFlux/TokenRouter/internal/apikey"
	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
	"github.com/TokenFlux/TokenRouter/internal/server/httpx"
)

// key_models.go exposes a private, read-only model catalogue for detector forms.
// Authentication supplies the owner identity and application assembly validates
// the selected Key before resolving choices. Responses contain model metadata
// only and explicitly prevent storage in shared browser or intermediary caches.

// KeyModel describes one complete request ID and its optional display metadata.
type KeyModel struct {
	ID          string   `json:"id"`           // complete request identity
	DisplayName string   `json:"display_name"` // effective model label
	Protocols   []string `json:"protocols"`    // supported entry protocols
}

// KeyModelsResolver reads configured model choices for a validated personal Key.
// The route checks ownership and lifecycle before calling the resolver; returned
// values contain model metadata and never expose stored credentials.
type KeyModelsResolver func(context.Context, *apikey.APIKey) ([]KeyModel, error)

// PersonalKeyReader supplies current owner and lifecycle information without writes.
type PersonalKeyReader interface {
	// GetByID reads one credential with its current group and owner permissions.
	// The handler removes its secret from the response by projecting model metadata
	// only; unavailable and foreign records share the same public rejection.
	GetByID(context.Context, int64) (*apikey.APIKey, error)
}

// RegisterKeyModels mounts model discovery beneath authenticated panel middleware.
// The caller supplies JWT, backend-user policy and panel rate limits. Discovery
// resolves saved configuration only and never submits a chargeable model request.
func RegisterKeyModels(group *gin.RouterGroup, keys PersonalKeyReader, resolve KeyModelsResolver) {
	group.GET("/keys/:id/models", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		subject, ok := authctx.GetAuthSubjectFromContext(c)
		if !ok {
			httpx.Unauthorized(c, "User not authenticated")
			return
		}
		keyID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || keyID <= 0 {
			httpx.BadRequest(c, "Invalid key identifier")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
		defer cancel()
		key, err := keys.GetByID(ctx, keyID)
		if err != nil || key == nil || key.UserID != subject.UserID || key.TeamID != nil ||
			!key.IsActive() || key.IsExpired() || key.IsQuotaExhausted() {
			httpx.ErrorWithDetails(c, 403, "Personal key unavailable", "MODEL_QUALITY_KEY_UNAVAILABLE", nil)
			return
		}
		models, err := resolve(ctx, key)
		if err != nil {
			if err == ErrCCTestKeyUnavailable {
				httpx.ErrorWithDetails(c, 403, "Personal key unavailable", "MODEL_QUALITY_KEY_UNAVAILABLE", nil)
			} else {
				httpx.ErrorWithDetails(c, 503, "Model catalogue unavailable", "MODEL_QUALITY_MODELS_UNAVAILABLE", nil)
			}
			return
		}
		if models == nil {
			models = []KeyModel{}
		}
		httpx.Success(c, gin.H{"models": models})
	})
}
