package httpapi

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/helaxis"
	"github.com/TokenFlux/TokenRouter/internal/protocol"
)

// device_authorization_test.go checks deployment URL resolution used by native
// pairing and browser consent. Configured API paths must produce consistent
// per-protocol endpoints, while the resolver keeps the HTTPS and URL component
// restrictions required before any pairing or credential can be issued.

// TestPublicURLsProtocolMapping supplies root and prefixed deployment addresses.
// Every protocol endpoint must share the configured deployment prefix, with
// exactly the version path expected by its native client adapter.
func TestPublicURLsProtocolMapping(t *testing.T) {
	t.Parallel()

	for _, fixture := range []struct {
		name        string // deployment case label
		frontendURL string // configured website address
		apiURL      string // configured inference address
		gatewayURL  string // expected deployment prefix
	}{
		{
			name:        "origin",
			frontendURL: "https://site.example.com",
			apiURL:      "https://api.example.com",
			gatewayURL:  "https://api.example.com",
		},
		{
			name:        "versioned origin",
			frontendURL: "https://site.example.com",
			apiURL:      "https://api.example.com/v1",
			gatewayURL:  "https://api.example.com",
		},
		{
			name:        "deployment prefix",
			frontendURL: "https://site.example.com",
			apiURL:      "https://api.example.com/gateway",
			gatewayURL:  "https://api.example.com/gateway",
		},
		{
			name:        "versioned deployment prefix",
			frontendURL: "https://site.example.com",
			apiURL:      "https://api.example.com/gateway/v1",
			gatewayURL:  "https://api.example.com/gateway",
		},
		{
			name:        "nested deployment prefix",
			frontendURL: "https://site.example.com",
			apiURL:      "https://api.example.com/team/gateway/v1/",
			gatewayURL:  "https://api.example.com/team/gateway",
		},
		{
			name:        "website fallback",
			frontendURL: "https://site.example.com/gateway",
			gatewayURL:  "https://site.example.com/gateway",
		},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()

			handler := Handler{
				URLs: func(context.Context) (string, string, error) {
					return fixture.frontendURL, fixture.apiURL, nil
				},
			}
			frontendURL, baseURL, protocolURLs, err := handler.publicURLs(t.Context())
			require.NoError(t, err)
			require.Equal(t, fixture.frontendURL, frontendURL)
			require.Equal(t, fixture.gatewayURL+"/v1", baseURL)
			require.Equal(t, helaxis.ProtocolBaseURLs{
				protocol.ProtocolAnthropicMessages:     fixture.gatewayURL,
				protocol.ProtocolOpenAIResponses:       fixture.gatewayURL + "/v1",
				protocol.ProtocolResponsesCompact:      fixture.gatewayURL + "/v1",
				protocol.ProtocolOpenAIChatCompletions: fixture.gatewayURL + "/v1",
				protocol.ProtocolGeminiGenerateContent: fixture.gatewayURL + "/v1beta",
			}, protocolURLs)
		})
	}
}

// TestPublicURLsHTTPSValidation supplies addresses outside the existing public
// deployment contract. Website and inference destinations must both pass the
// same HTTPS, host, userinfo, query, and fragment restrictions before use.
func TestPublicURLsHTTPSValidation(t *testing.T) {
	t.Parallel()

	for _, address := range []string{
		"http://api.example.com/gateway",
		"/gateway",
		"https:///gateway",
		"https://name@api.example.com/gateway",
		"https://api.example.com/gateway?mode=test",
		"https://api.example.com/gateway#section",
	} {
		for _, destination := range []string{"website", "inference"} {
			t.Run(destination+" "+address, func(t *testing.T) {
				t.Parallel()

				handler := Handler{
					URLs: func(context.Context) (string, string, error) {
						if destination == "website" {
							return address, "https://api.example.com/gateway", nil
						}
						return "https://site.example.com", address, nil
					},
				}
				_, _, _, err := handler.publicURLs(t.Context())
				require.ErrorIs(t, err, helaxis.ErrAuthorizationUnavailable)
			})
		}
	}
}
