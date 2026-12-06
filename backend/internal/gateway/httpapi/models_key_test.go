package httpapi

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/apikey"
	"github.com/TokenFlux/TokenRouter/internal/identity"
	"github.com/TokenFlux/TokenRouter/internal/protocol"
	"github.com/TokenFlux/TokenRouter/internal/routing"
)

// models_key_test.go verifies that panel choices preserve the gateway's public
// request identities. Group-local aliases expand before composite prefixes, and
// protocol metadata follows the eligible target. These fixtures resolve saved
// configuration only and never query an upstream model or spend account quota.

// TestKeyModelsCompositeAliases keeps a concrete alias attached to its own
// eligible group before adding its prefix. An unavailable target in another
// group cannot inherit that alias or its supported entry protocols.
func TestKeyModelsCompositeAliases(t *testing.T) {
	first := &routing.Group{ID: 1, Status: "active"}
	second := &routing.Group{ID: 2, Status: "active"}
	key := &apikey.APIKey{
		User: &identity.User{ID: 7}, IsComposite: true,
		ModelMapping:    map[string]string{"friendly": "target"},
		CompositeGroups: []apikey.APIKeyCompositeGroup{{Prefix: "paid", Group: first}, {Prefix: "free", Group: second}},
	}
	backend := &modelsBackendStub{byGroup: map[int64]routing.RequestableModelsResult{
		1: {Models: []routing.RequestableModel{{ID: "target", Protocols: []protocol.ProtocolID{protocol.ProtocolOpenAIChatCompletions}}}},
		2: {Models: []routing.RequestableModel{{ID: "other"}}},
	}}
	choices, err := NewModelsHandler(backend, nil).KeyModels(context.Background(), key, nil)
	require.NoError(t, err)
	require.Len(t, choices, 3)
	require.Equal(t, "paid/target", choices[0].ID)
	require.Equal(t, "paid/friendly", choices[1].ID)
	require.Equal(t, "free/other", choices[2].ID)
	require.Equal(t, choices[0].Protocols, choices[1].Protocols)
	require.Equal(t, "target", choices[1].DisplayName)
}
