package app

import (
	"context"
	"strings"

	"github.com/redis/go-redis/v9"

	"github.com/TokenFlux/TokenRouter/internal/apikey"
	"github.com/TokenFlux/TokenRouter/internal/helaxis"
	helaxishttp "github.com/TokenFlux/TokenRouter/internal/helaxis/httpapi"
	helaxisredis "github.com/TokenFlux/TokenRouter/internal/helaxis/rediscache"
	"github.com/TokenFlux/TokenRouter/internal/routing"
	"github.com/TokenFlux/TokenRouter/internal/site"
)

// helaxis.go assembles the HelAxis device authorization service and its HTTP
// handler from application-owned Redis, API Key, catalogue, and site settings.
// The provider keeps deployment URLs authoritative while leaving ceremony state
// and credential creation inside the HelAxis domain package.

// provideHelaxisHTTP binds native pairing to shared Redis, Key, catalogue, and
// public-site configuration. URL resolution remains deployment-authoritative.
func provideHelaxisHTTP(redisClient *redis.Client, keys *apikey.APIKeyService, catalogue *routing.RequestableCatalogue, public *site.PublicService) *helaxishttp.Handler {
	service := &helaxis.Service{Pairings: helaxisredis.New(redisClient), Keys: keys, Catalogue: catalogue}
	return &helaxishttp.Handler{
		Service: service,
		Keys:    keys,
		URLs: func(ctx context.Context) (string, string, error) {
			settings, err := public.GetPublicSettings(ctx)
			if err != nil || settings == nil {
				return "", "", helaxis.ErrAuthorizationUnavailable
			}
			frontendURL := strings.TrimSpace(settings.FrontendURL)
			apiURL := strings.TrimSpace(settings.APIBaseURL)
			if frontendURL == "" {
				return "", "", helaxis.ErrAuthorizationUnavailable
			}
			return frontendURL, apiURL, nil
		},
	}
}
