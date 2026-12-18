package routing_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/routing"
)

// marketplace_cache_test.go verifies broad marketplace listings are assembled
// once and then served from the in-process cache: fresh within a minute, stale
// with a single background refresh inside the stale bound, synchronously
// rebuilt past it, and protected by a backoff after a failed refresh.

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

// TestMarketplaceSharedAssemblyAcrossGrantSets verifies public and
// authenticated broad listings with different exclusive grants reuse the one
// warmed assembly instead of each grant set assembling cold.
func TestMarketplaceSharedAssemblyAcrossGrantSets(t *testing.T) {
	groups := &countingMarketplaceGroups{}
	svc := routing.NewMarketplace(groups, nil, nil, routing.RequestableResolver{}, nil, nil, nil, routing.MarketplaceOptions{})
	options := routing.MarketplaceListOptions{OmitProtocolAttributes: true}

	_, err := svc.ListPublic(context.Background(), options)
	require.NoError(t, err)
	_, err = svc.ListVisible(context.Background(), []int64{1, 2}, options)
	require.NoError(t, err)
	_, err = svc.ListVisible(context.Background(), []int64{3}, options)
	require.NoError(t, err)
	require.EqualValues(t, 1, groups.calls.Load())
}

// fakeMarketplaceClock is a manually advanced clock injected through
// MarketplaceOptions.Now so cache aging is deterministic in tests.
type fakeMarketplaceClock struct {
	mu      sync.Mutex // guards current against concurrent cache reads
	current time.Time  // reported current time
}

// Now reports the fake clock's current time.
func (c *fakeMarketplaceClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.current
}

// Advance moves the fake clock forward by the given duration.
func (c *fakeMarketplaceClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.current = c.current.Add(d)
}

// scriptedMarketplaceGroups is an active-group reader whose failure and
// blocking behavior tests can change between assemblies. It returns no groups
// so assembly completes without model readers, while call counts and entry
// signals expose when a rebuild starts.
type scriptedMarketplaceGroups struct {
	mu      sync.Mutex    // guards calls, err, and block
	calls   int           // recorded ListActive call count
	err     error         // error returned by later calls when set
	block   chan struct{} // when set, calls wait until the channel closes
	entered chan struct{} // buffered signal sent on every call entry
}

// ListActive records the call, signals entry, optionally blocks until the
// test releases it, and then returns the scripted error with no groups.
func (g *scriptedMarketplaceGroups) ListActive(context.Context) ([]routing.Group, error) {
	g.mu.Lock()
	g.calls++
	err := g.err
	block := g.block
	g.mu.Unlock()
	select {
	case g.entered <- struct{}{}:
	default:
	}
	if block != nil {
		<-block
	}
	return nil, err
}

// setScript replaces the error and blocking behavior for subsequent calls.
func (g *scriptedMarketplaceGroups) setScript(err error, block chan struct{}) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.err = err
	g.block = block
}

// callCount reports how many assemblies have started.
func (g *scriptedMarketplaceGroups) callCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}

// newScriptedMarketplace builds a Marketplace over the scripted reader and
// fake clock, with an optional Warn callback for refresh-failure signals.
func newScriptedMarketplace(groups *scriptedMarketplaceGroups, clock *fakeMarketplaceClock, warn func(string, ...any)) *routing.Marketplace {
	return routing.NewMarketplace(groups, nil, nil, routing.RequestableResolver{}, nil, nil, nil, routing.MarketplaceOptions{Now: clock.Now, Warn: warn})
}

// TestMarketplaceStaleEntryServesImmediatelyPastOldBound reproduces an idle
// authorized group set whose entry is older than the former five-minute stale
// bound. The next request must return the stale listing without waiting for
// the blocked rebuild, while exactly one background refresh starts.
func TestMarketplaceStaleEntryServesImmediatelyPastOldBound(t *testing.T) {
	groups := &scriptedMarketplaceGroups{entered: make(chan struct{}, 8)}
	clock := &fakeMarketplaceClock{current: time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)}
	svc := newScriptedMarketplace(groups, clock, nil)
	options := routing.MarketplaceListOptions{OmitProtocolAttributes: true}

	_, err := svc.ListPublic(context.Background(), options)
	require.NoError(t, err)
	require.Equal(t, 1, groups.callCount())

	release := make(chan struct{})
	groups.setScript(nil, release)
	clock.Advance(10 * time.Minute)

	type result struct {
		err error
	}
	done := make(chan result, 1)
	go func() {
		_, err := svc.ListPublic(context.Background(), options)
		done <- result{err: err}
	}()
	select {
	case res := <-done:
		require.NoError(t, res.err)
	case <-time.After(2 * time.Second):
		t.Fatal("stale entry inside the stale bound blocked on the background rebuild")
	}
	require.Eventually(t, func() bool { return groups.callCount() == 2 }, 2*time.Second, time.Millisecond)

	// A second request during the same rebuild neither waits nor starts
	// another assembly.
	_, err = svc.ListPublic(context.Background(), options)
	require.NoError(t, err)
	require.Equal(t, 2, groups.callCount())
	close(release)
}

// TestMarketplaceRefreshFailureBackoff verifies that a failed background
// refresh does not let following requests retrigger an expensive rebuild
// during the backoff window. Once the window elapses, the next request serves
// stale again and starts one new refresh attempt.
func TestMarketplaceRefreshFailureBackoff(t *testing.T) {
	groups := &scriptedMarketplaceGroups{entered: make(chan struct{}, 8)}
	clock := &fakeMarketplaceClock{current: time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)}
	failed := make(chan struct{}, 8)
	svc := newScriptedMarketplace(groups, clock, func(string, ...any) { failed <- struct{}{} })
	options := routing.MarketplaceListOptions{OmitProtocolAttributes: true}

	_, err := svc.ListPublic(context.Background(), options)
	require.NoError(t, err)
	require.Equal(t, 1, groups.callCount())

	groups.setScript(errors.New("assembly unavailable"), nil)
	clock.Advance(10 * time.Minute)
	_, err = svc.ListPublic(context.Background(), options)
	require.NoError(t, err)
	select {
	case <-failed:
	case <-time.After(2 * time.Second):
		t.Fatal("background refresh failure was not reported")
	}
	require.Equal(t, 2, groups.callCount())

	// Requests inside the backoff window keep serving the stale listing
	// without starting another rebuild.
	clock.Advance(30 * time.Second)
	for range 3 {
		_, err = svc.ListPublic(context.Background(), options)
		require.NoError(t, err)
	}
	require.Equal(t, 2, groups.callCount())

	// After the backoff window the next request retries the refresh once.
	groups.setScript(nil, nil)
	clock.Advance(31 * time.Second)
	_, err = svc.ListPublic(context.Background(), options)
	require.NoError(t, err)
	require.Eventually(t, func() bool { return groups.callCount() == 3 }, 2*time.Second, time.Millisecond)
}

// TestMarketplaceEntryPastStaleBoundRebuildsSynchronously verifies the stale
// bound still caps how old a served listing can become. Past the bound the
// request waits for the rebuild instead of serving the old entry, so a
// persistently failing refresh cannot hide behind stale data forever.
func TestMarketplaceEntryPastStaleBoundRebuildsSynchronously(t *testing.T) {
	groups := &scriptedMarketplaceGroups{entered: make(chan struct{}, 8)}
	clock := &fakeMarketplaceClock{current: time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)}
	svc := newScriptedMarketplace(groups, clock, nil)
	options := routing.MarketplaceListOptions{OmitProtocolAttributes: true}

	_, err := svc.ListPublic(context.Background(), options)
	require.NoError(t, err)
	require.Equal(t, 1, groups.callCount())
	<-groups.entered

	release := make(chan struct{})
	groups.setScript(nil, release)
	clock.Advance(25 * time.Hour)

	done := make(chan error, 1)
	go func() {
		_, err := svc.ListPublic(context.Background(), options)
		done <- err
	}()
	select {
	case <-groups.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("synchronous rebuild past the stale bound did not start")
	}
	select {
	case err := <-done:
		t.Fatalf("request past the stale bound returned before rebuilding: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("synchronous rebuild did not finish after release")
	}
	require.Equal(t, 2, groups.callCount())
}
