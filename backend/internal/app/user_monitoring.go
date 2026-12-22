package app

import (
	"context"
	"database/sql"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	identitypostgres "github.com/TokenFlux/TokenRouter/internal/identity/postgres"
	"github.com/TokenFlux/TokenRouter/internal/ops"
	opshttp "github.com/TokenFlux/TokenRouter/internal/ops/httpapi"
	opspostgres "github.com/TokenFlux/TokenRouter/internal/ops/postgres"
	"github.com/TokenFlux/TokenRouter/internal/routing"
	routingpostgres "github.com/TokenFlux/TokenRouter/internal/routing/postgres"
)

// monitoringCacheTTL bounds how stale a shared observation snapshot may be.
// Thirty seconds halves the per-minute refresh load from marketplace pages
// while keeping the displayed observation window effectively current.
const monitoringCacheTTL = 30 * time.Second

// monitoringQueryTimeout bounds one shared aggregate computation by window
// size. A seven-day window scans roughly seven times the rows of the default
// day view, so a single fixed bound either starves the long window or lets a
// stuck day query hold every waiter; scaling keeps both bounded while the
// singleflight cache shares the wait across concurrent refreshes.
func monitoringQueryTimeout(hours int) time.Duration {
	switch {
	case hours > 72:
		return 60 * time.Second
	case hours > 24:
		return 45 * time.Second
	default:
		return 30 * time.Second
	}
}

// user_monitoring.go assembles user-visible service health with current group grants.
// Public active groups and explicitly granted exclusive groups are the only
// inputs to aggregate queries. Administrator identity does not bypass user-view
// authorization, and disabled monitoring returns an explicit unavailable state.
// Description and multiplier fields expose the same group metadata as the model
// catalog; the multiplier visibility flag applies before observations are read.
//
// Aggregate snapshots are cached briefly per authorized scope with singleflight
// coalescing. Every marketplace visitor refreshes observations each minute,
// and uncached reads made each refresh rescan the full 24-hour window; under
// concurrent retries those scans saturated the database and timed each other
// out. Authorization is still resolved on every request and the cache key
// contains the authorized group or offer set, so revoked access changes the
// key instead of serving a stale snapshot. A fresh snapshot's window end lags
// real time by at most the cache TTL; when a recomputation fails, the last
// successful snapshot for the same authorized scope is served instead of an
// error, so a transient database stall degrades to older observations rather
// than a failed page update.

// userMonitoring joins permission readers to the bounded Ops aggregate store.
type userMonitoring struct {
	access       marketplaceGroupAccess        // active-account exclusive group reader
	groups       routing.GroupRepository       // current active group configuration
	metrics      ops.UserMonitoringReader      // permission-scoped traffic aggregates
	modelMetrics ops.UserModelMonitoringReader // exact quoted-model traffic aggregates
	ops          *ops.OpsService               // monitoring availability gate
	cache        *monitoringSnapshotCache      // shared snapshot cache; nil disables caching
}

// monitoringSnapshotCache coalesces concurrent aggregate reads per authorized
// scope and reuses each successful snapshot until its TTL expires. Errors are
// never cached as snapshots; a failed recomputation falls back to the expired
// snapshot for the same scope when one exists, and the next request retries
// the computation instead of pinning an error state for the TTL.
type monitoringSnapshotCache struct {
	mu       sync.Mutex                      // guards entries and inflight
	entries  map[string]monitoringCacheEntry // successful snapshots by scope key
	inflight map[string]*monitoringCacheCall // in-progress computations by scope key
}

// monitoringCacheEntry is one successful snapshot with its expiry.
type monitoringCacheEntry struct {
	value   any       // ops.UserMonitoring or ops.UserModelMonitoring snapshot
	expires time.Time // instant after which the snapshot must be recomputed
}

// monitoringCacheCall is one in-progress computation shared by waiters.
type monitoringCacheCall struct {
	done  chan struct{} // closed when value and err are published
	value any           // computed snapshot; valid when err is nil
	err   error         // computation failure shared by all waiters
}

// newMonitoringSnapshotCache returns an empty cache ready for concurrent use.
func newMonitoringSnapshotCache() *monitoringSnapshotCache {
	return &monitoringSnapshotCache{
		entries:  make(map[string]monitoringCacheEntry),
		inflight: make(map[string]*monitoringCacheCall),
	}
}

// do returns the cached snapshot for key, joins an in-progress computation, or
// runs compute as the single leader for that key. Waiters respect their own
// context cancellation while the leader's computation continues for the rest.
// A nil cache runs compute directly so tests and partial wiring stay valid.
func (c *monitoringSnapshotCache) do(ctx context.Context, key string, compute func() (any, error)) (any, error) {
	if c == nil {
		return compute()
	}
	c.mu.Lock()
	if entry, ok := c.entries[key]; ok && time.Now().Before(entry.expires) {
		c.mu.Unlock()
		return entry.value, nil
	}
	if call, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		select {
		case <-call.done:
			return call.value, call.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &monitoringCacheCall{done: make(chan struct{})}
	c.inflight[key] = call
	c.mu.Unlock()

	call.value, call.err = compute()

	c.mu.Lock()
	if call.err == nil {
		c.entries[key] = monitoringCacheEntry{value: call.value, expires: time.Now().Add(monitoringCacheTTL)}
	} else if entry, ok := c.entries[key]; ok {
		// Serve the last successful snapshot for this authorized scope rather
		// than failing every waiter; the entry stays expired, so the next
		// request retries the computation and replaces it on success.
		call.value, call.err = entry.value, nil
	}
	delete(c.inflight, key)
	c.mu.Unlock()
	close(call.done)
	return call.value, call.err
}

// Read resolves permissions before querying a bounded observation window.
// Group grants are read for every request so revoked access cannot survive a
// cached dashboard. Missing monitoring returns an explicit disabled response,
// while inaccessible exclusive groups never enter the storage query inputs.
func (s userMonitoring) Read(ctx context.Context, userID int64, hours int) (ops.UserMonitoring, error) {
	end := time.Now().UTC()
	view := ops.UserMonitoring{Enabled: s.ops.IsMonitoringEnabled(ctx), Start: end.Add(-time.Duration(hours) * time.Hour), End: end, Groups: []ops.MonitoringGroup{}}
	view.BucketMinutes = ops.UserMonitoringBucketMinutes(view.Start, view.End)
	visible, err := s.visibleGroups(ctx, userID)
	if err != nil {
		return view, err
	}
	if !view.Enabled {
		return view, nil
	}
	// The key carries the window and every authorized group ID, so users with
	// different grants never share a snapshot and revocation misses the cache.
	key := "groups:" + strconv.Itoa(hours) + ":" + monitoringGroupKey(visible)
	cached, err := s.cache.do(ctx, key, func() (any, error) {
		end := time.Now().UTC()
		snapshot := ops.UserMonitoring{Enabled: true, Start: end.Add(-time.Duration(hours) * time.Hour), End: end, Groups: []ops.MonitoringGroup{}}
		snapshot.BucketMinutes = ops.UserMonitoringBucketMinutes(snapshot.Start, snapshot.End)
		// Detach from the leader's request so its disconnect cannot fail the
		// shared computation for every waiter; the timeout still bounds it.
		queryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), monitoringQueryTimeout(hours))
		defer cancel()
		groups, err := s.metrics.ReadUserMonitoring(queryCtx, visible, snapshot.Start, snapshot.End)
		snapshot.Groups = groups
		return snapshot, err
	})
	if err != nil {
		return view, err
	}
	return cached.(ops.UserMonitoring), nil
}

// monitoringGroupKey renders authorized group IDs in stable order for cache
// scoping. Group metadata is deliberately excluded; a renamed group or changed
// multiplier appears when the short-lived snapshot expires.
func monitoringGroupKey(groups []ops.MonitoringGroup) string {
	ids := make([]string, 0, len(groups))
	for _, group := range groups {
		ids = append(ids, strconv.FormatInt(group.ID, 10))
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

// ReadModels resolves current group grants before querying exact model offers.
// Inaccessible groups are omitted, including revoked exclusive grants. The caller
// bounds the offer list; storage receives only authorized identities and a shared
// twenty-four-hour window, independently of the service page's top-model ranking.
func (s userMonitoring) ReadModels(ctx context.Context, userID int64, offers []ops.MonitoringModelOffer) (ops.UserModelMonitoring, error) {
	end := time.Now().UTC()
	view := ops.UserModelMonitoring{Enabled: s.ops.IsMonitoringEnabled(ctx), Start: end.Add(-24 * time.Hour), End: end, Models: []ops.MonitoringModelStats{}}
	view.BucketMinutes = ops.UserMonitoringBucketMinutes(view.Start, view.End)
	groups, err := s.visibleGroups(ctx, userID)
	if err != nil || !view.Enabled {
		return view, err
	}
	visible := make(map[int64]bool, len(groups))
	for _, group := range groups {
		visible[group.ID] = true
	}
	authorized := make([]ops.MonitoringModelOffer, 0, len(offers))
	for _, offer := range offers {
		if visible[offer.GroupID] {
			authorized = append(authorized, offer)
		}
	}
	// The key carries every authorized offer, so different catalog pages and
	// different grant sets compute and cache independently.
	key := "models:" + monitoringOfferKey(authorized)
	cached, err := s.cache.do(ctx, key, func() (any, error) {
		end := time.Now().UTC()
		snapshot := ops.UserModelMonitoring{Enabled: true, Start: end.Add(-24 * time.Hour), End: end, Models: []ops.MonitoringModelStats{}}
		snapshot.BucketMinutes = ops.UserMonitoringBucketMinutes(snapshot.Start, snapshot.End)
		// Detach from the leader's request so its disconnect cannot fail the
		// shared computation for every waiter; the timeout still bounds it.
		queryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), monitoringQueryTimeout(24))
		defer cancel()
		models, err := s.modelMetrics.ReadUserModelMonitoring(queryCtx, authorized, snapshot.Start, snapshot.End)
		snapshot.Models = models
		return snapshot, err
	})
	if err != nil {
		return view, err
	}
	return cached.(ops.UserModelMonitoring), nil
}

// monitoringOfferKey renders authorized offers in stable order for cache
// scoping. Model names keep their exact spelling because observations match
// the quoted catalog identity.
func monitoringOfferKey(offers []ops.MonitoringModelOffer) string {
	parts := make([]string, 0, len(offers))
	for _, offer := range offers {
		parts = append(parts, strconv.FormatInt(offer.GroupID, 10)+":"+offer.Model)
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

// visibleGroups returns configured public groups and currently granted exclusive groups.
// Account status and grants are read on every call. Provider outages retain their
// historical visibility, and price multipliers follow the catalog's visibility flag.
func (s userMonitoring) visibleGroups(ctx context.Context, userID int64) ([]ops.MonitoringGroup, error) {
	allowed, err := s.access.AllowedGroupIDs(ctx, userID)
	if err != nil {
		return nil, err
	}
	groups, err := s.groups.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	visibleGroups := make([]ops.MonitoringGroup, 0, len(groups))
	grants := map[int64]bool{}
	for _, id := range allowed {
		grants[id] = true
	}
	for _, group := range groups {
		if group.IsExclusive && !grants[group.ID] {
			continue
		}
		// Retain configured groups during provider outages so the monitoring page
		// can still show their failures and historical traffic to authorized users.
		if group.ProviderCount <= 0 {
			continue
		}
		visible := ops.MonitoringGroup{ID: group.ID, Name: group.Name, Description: group.Description, RoutingOnly: group.RoutingOnly}
		hideRate, _ := group.RoutingPolicy.FeaturesConfig["hide_marketplace_rate_multiplier"].(bool)
		if !hideRate && !group.RoutingOnly {
			rate := group.RateMultiplier
			visible.RateMultiplier = &rate
		}
		visibleGroups = append(visibleGroups, visible)
	}
	return visibleGroups, nil
}

// provideUserMonitoringHTTP binds current grants and active groups to aggregate reads.
func provideUserMonitoringHTTP(db *sql.DB, users *identitypostgres.UserStore, groups *routingpostgres.GroupStore, service *ops.OpsService) *opshttp.UserMonitoringHandler {
	metrics := opspostgres.NewUserMonitoringStore(db)
	return opshttp.NewUserMonitoringHandler(userMonitoring{access: marketplaceGroupAccess{users: users}, groups: groups, metrics: metrics, modelMetrics: metrics, ops: service, cache: newMonitoringSnapshotCache()})
}
