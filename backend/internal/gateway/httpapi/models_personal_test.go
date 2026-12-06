package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/apikey"
	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
	"github.com/TokenFlux/TokenRouter/internal/routing/capability"
)

// models_personal_test.go checks owner and lifecycle admission before model discovery.
// The in-memory credential reader supplies records with a sentinel secret, while
// assertions cover safe metadata responses and explicit failed catalogue reads.
// No gateway or paid third-party request participates in these scenarios.

// personalKeyFixture supplies one current credential to authenticated handler cases.
type personalKeyFixture struct {
	key *apikey.APIKey // Current fixture credential.
}

// GetByID returns the configured record without changing its lifecycle fields.
func (f personalKeyFixture) GetByID(context.Context, int64) (*apikey.APIKey, error) {
	return f.key, nil
}

// TestKeyModelsOwnership rejects foreign, team and unavailable credentials before
// resolving their catalogues. A valid personal Key returns only safe metadata;
// the credential sentinel stays absent from the serialized response body.
func TestKeyModelsOwnership(t *testing.T) {
	teamID := int64(2)
	expired := time.Now().Add(-time.Hour)
	for _, scenario := range []struct {
		name string         // Lifecycle scenario label.
		key  *apikey.APIKey // Credential read response.
		code int            // Expected HTTP status.
	}{
		{"owned", &apikey.APIKey{ID: 12, UserID: 7, Status: "active", Key: "credential-sentinel"}, 200},
		{"missing", nil, 403},
		{"foreign", &apikey.APIKey{UserID: 8, Status: "active"}, 403},
		{"team", &apikey.APIKey{UserID: 7, TeamID: &teamID, Status: "active"}, 403},
		{"inactive", &apikey.APIKey{UserID: 7, Status: "inactive"}, 403},
		{"expired", &apikey.APIKey{UserID: 7, Status: "active", ExpiresAt: &expired}, 403},
		{"quota", &apikey.APIKey{UserID: 7, Status: "active", Quota: 1, QuotaUsed: 1}, 403},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			calls := 0
			router := gin.New()
			group := router.Group("/api/v1/model-quality", func(c *gin.Context) {
				c.Set(authctx.ContextKeyUser, authctx.AuthSubject{UserID: 7})
			})
			RegisterKeyModels(group, personalKeyFixture{scenario.key}, func(context.Context, *apikey.APIKey) ([]KeyModel, error) {
				calls++
				return []KeyModel{{ID: "paid/model", DisplayName: "Model", Protocols: []capability.ProtocolID{"chat_completions"}}}, nil
			})
			reply := httptest.NewRecorder()
			router.ServeHTTP(reply, httptest.NewRequest(http.MethodGet, "/api/v1/model-quality/keys/12/models", nil))
			require.Equal(t, scenario.code, reply.Code)
			require.Equal(t, "private, no-store", reply.Header().Get("Cache-Control"))
			require.NotContains(t, reply.Body.String(), "credential-sentinel")
			if scenario.code == 200 {
				require.Equal(t, 1, calls)
				require.Contains(t, reply.Body.String(), `"id":"paid/model"`)
			} else {
				require.Zero(t, calls)
			}
		})
	}
}

// TestKeyModelsEmptyAndFailed keeps empty configuration separate from failed
// discovery. Storage diagnostics remain private and anonymous requests cannot
// invoke the model resolver even when the Key identifier is syntactically valid.
func TestKeyModelsEmptyAndFailed(t *testing.T) {
	for _, scenario := range []struct {
		name string // Scenario display label.
		auth bool   // Supplies panel identity.
		err  error  // Model resolver failure.
		code int    // Expected HTTP status.
	}{
		{"empty", true, nil, 200},
		{"failed", true, errors.New("private-storage-detail"), 503},
		{"anonymous", false, nil, 401},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			router := gin.New()
			group := router.Group("/model-quality", func(c *gin.Context) {
				if scenario.auth {
					c.Set(authctx.ContextKeyUser, authctx.AuthSubject{UserID: 7})
				}
			})
			RegisterKeyModels(group, personalKeyFixture{&apikey.APIKey{UserID: 7, Status: "active"}}, func(context.Context, *apikey.APIKey) ([]KeyModel, error) {
				return nil, scenario.err
			})
			reply := httptest.NewRecorder()
			router.ServeHTTP(reply, httptest.NewRequest(http.MethodGet, "/model-quality/keys/12/models", nil))
			require.Equal(t, scenario.code, reply.Code)
			require.NotContains(t, reply.Body.String(), "private-storage-detail")
			if scenario.code == 200 {
				require.Contains(t, reply.Body.String(), `"models":[]`)
			}
		})
	}
}
