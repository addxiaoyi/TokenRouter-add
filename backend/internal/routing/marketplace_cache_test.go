package routing_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/routing"
)

// marketplace_cache_test.go verifies broad marketplace listings are assembled
// once and then served from the in-process cache within the fresh window.

// countingMarketplaceGroups records active-group reads for cache assertions.
type countingMarketplaceGroups struct {
	calls atomic.Int64 // recorded ListActive call count
}

// ListActive returns no groups so assembly completes without model readers.
func (g *countingMarketplaceGroups) ListActive(context.Context) ([]routing.Group, error) {
	g.calls.Add(1)
	return nil, nil
}

// TestMarketplaceBroadListingCache verifies repeated broad listings reuse one
// assembly while a different option set assembles separately.
func TestMarketplaceBroadListingCache(t *testing.T) {
	groups := &countingMarketplaceGroups{}
	svc := routing.NewMarketplace(groups, nil, nil, routing.RequestableResolver{}, nil, nil, nil, routing.MarketplaceOptions{})

	for range 3 {
		result, err := svc.ListPublic(context.Background(), routing.MarketplaceListOptions{OmitProtocolAttributes: true})
		require.NoError(t, err)
		require.Empty(t, result)
	}
	require.EqualValues(t, 1, groups.calls.Load())

	_, err := svc.ListPublic(context.Background(), routing.MarketplaceListOptions{OmitProtocolAttributes: true, SummaryOnly: true})
	require.NoError(t, err)
	require.EqualValues(t, 2, groups.calls.Load())
}
