package app

import (
	"context"
	"database/sql"
	"time"

	identitypostgres "github.com/TokenFlux/TokenRouter/internal/identity/postgres"
	"github.com/TokenFlux/TokenRouter/internal/ops"
	opshttp "github.com/TokenFlux/TokenRouter/internal/ops/httpapi"
	opspostgres "github.com/TokenFlux/TokenRouter/internal/ops/postgres"
	"github.com/TokenFlux/TokenRouter/internal/routing"
	routingpostgres "github.com/TokenFlux/TokenRouter/internal/routing/postgres"
)

// user_monitoring.go assembles user-visible service health with current group grants.
// Public active groups and explicitly granted exclusive groups are the only
// inputs to aggregate queries. Administrator identity does not bypass user-view
// authorization, and disabled monitoring returns an explicit unavailable state.
// Description and multiplier fields expose the same group metadata as the model
// catalog; the multiplier visibility flag applies before observations are read.

// userMonitoring joins permission readers to the bounded Ops aggregate store.
type userMonitoring struct {
	access       marketplaceGroupAccess        // active-account exclusive group reader
	groups       routing.GroupRepository       // current active group configuration
	metrics      ops.UserMonitoringReader      // permission-scoped traffic aggregates
	modelMetrics ops.UserModelMonitoringReader // exact quoted-model traffic aggregates
	ops          *ops.OpsService               // monitoring availability gate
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
	queryCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	view.Groups, err = s.metrics.ReadUserMonitoring(queryCtx, visible, view.Start, view.End)
	return view, err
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
	queryCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	view.Models, err = s.modelMetrics.ReadUserModelMonitoring(queryCtx, authorized, view.Start, view.End)
	return view, err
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
		visible := ops.MonitoringGroup{ID: group.ID, Name: group.Name, Description: group.Description}
		hideRate, _ := group.RoutingPolicy.FeaturesConfig["hide_marketplace_rate_multiplier"].(bool)
		if !hideRate {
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
	return opshttp.NewUserMonitoringHandler(userMonitoring{access: marketplaceGroupAccess{users: users}, groups: groups, metrics: metrics, modelMetrics: metrics, ops: service})
}
