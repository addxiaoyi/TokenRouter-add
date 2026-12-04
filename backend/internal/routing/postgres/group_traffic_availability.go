package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/lib/pq"

	"github.com/TokenFlux/TokenRouter/internal/routing"
)

// group_traffic_availability.go summarizes group availability from real user traffic instead of probe rounds.
// Successful user requests in usage_logs and final client errors in ops_error_logs are the observations;
// a bucket rate divides successful requests by all observed requests, and a bucket without observations
// stays unknown. The store answers the marketplace windowed summary contract, so the public catalog, the
// model marketplace, and the status chart share one traffic-based availability without an active prober.
//
// Success and failure use the same observation definitions as the user service monitoring in
// ops/postgres/user_monitoring.go: only request_source='user' rows count as successes, and only
// non-token-counting errors with status 400 or above count as failures. Internal probe traffic carries
// its own request_source and never enters these counts. Buckets align to the marketplace local-time
// window exactly like the probe summary did, and the latest status comes from the newest observed request
// inside the window, with a failure winning an exact timestamp tie so a mixed instant reports the
// conservative outcome.

// trafficObservationsSQL selects one row per observed user request with its outcome flag. Both summary
// queries read this definition so bucket counts and the latest status cannot disagree about what counts
// as a success or a failure.
const trafficObservationsSQL = `(
	SELECT group_id, created_at, TRUE AS success FROM usage_logs
	WHERE request_source = 'user' AND group_id = ANY($1)
	  AND created_at >= $2 AND created_at < $3
	UNION ALL
	SELECT group_id, created_at, FALSE AS success FROM ops_error_logs
	WHERE group_id = ANY($1) AND created_at >= $2 AND created_at < $3
	  AND is_count_tokens = FALSE AND COALESCE(status_code, 0) >= 400
)`

// GroupTrafficAvailabilityStore reads group availability from recorded user traffic in PostgreSQL.
type GroupTrafficAvailabilityStore struct {
	// db is borrowed from the application and stays open through summary calls. Store methods create queries without owning the pool's shutdown.
	db *sql.DB
}

// NewGroupTrafficAvailabilityStore binds traffic summary reads to the marketplace availability contract without starting background work.
func NewGroupTrafficAvailabilityStore(db *sql.DB) routing.MarketplaceAvailability {
	return &GroupTrafficAvailabilityStore{db: db}
}

// GetSummaryByGroupIDs returns window counts, time buckets, and the latest traffic observation for each
// requested group. Window and bucket settings are normalized; empty or invalid timezones use UTC. Nil
// storage or an empty ID list returns an empty map.
//
// Buckets end at the first local bucket boundary at or after now and cover whole fixed-duration buckets
// over the requested nominal day span. Counts use created_at in a half-open UTC interval; buckets without
// observations retain nil availability. Latest status is the newest observed request inside the window,
// so a group with no traffic in the window has no latest status even when older traffic exists. The two
// queries use separate database reads, and any read failure discards the assembled result.
// @project-doc docs/interfaces/model_catalog_and_marketplace.md#group_availability_probe
func (s *GroupTrafficAvailabilityStore) GetSummaryByGroupIDs(ctx context.Context, groupIDs []int64, days int, bucketMinutes int, timezoneName string, now time.Time) (map[int64]*routing.GroupAvailabilitySummary, error) {
	out := make(map[int64]*routing.GroupAvailabilitySummary, len(groupIDs))
	if s == nil || s.db == nil || len(groupIDs) == 0 {
		return out, nil
	}
	days, bucketMinutes = routing.NormalizeMarketplaceAvailabilityWindow(days, bucketMinutes)

	loc := time.UTC
	// Retain UTC when the requested location cannot load, keeping bucket
	// timestamps usable for public summaries with invalid timezone settings.
	if timezoneName != "" {
		if parsed, err := time.LoadLocation(timezoneName); err == nil && parsed != nil {
			loc = parsed
		}
	}
	localNow := now.In(loc)
	bucketDuration := time.Duration(bucketMinutes) * time.Minute
	endLocal := nextLocalBucketBoundary(localNow, bucketDuration)
	// Round the nominal day span up to complete fixed-duration buckets; the result
	// includes the current partial bucket when now lies inside it.
	totalMinutes := days * 24 * 60
	bucketCount := (totalMinutes + bucketMinutes - 1) / bucketMinutes
	if bucketCount <= 0 {
		bucketCount = 1
	}
	startLocal := endLocal.Add(-time.Duration(bucketCount) * bucketDuration)
	startUTC := startLocal.UTC()
	endUTC := endLocal.UTC()

	for _, groupID := range groupIDs {
		summary := &routing.GroupAvailabilitySummary{
			WindowDays:    days,
			BucketMinutes: bucketMinutes,
			Days:          make([]routing.GroupAvailabilityBucket, 0, bucketCount),
		}
		for i := range bucketCount {
			bucketStart := startLocal.Add(time.Duration(i) * bucketDuration)
			summary.Days = append(summary.Days, routing.GroupAvailabilityBucket{
				Date: bucketStart.Format(time.RFC3339),
			})
		}
		out[groupID] = summary
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT
			group_id,
			FLOOR((EXTRACT(EPOCH FROM created_at) - EXTRACT(EPOCH FROM $2::timestamptz)) / ($4::double precision * 60))::int AS bucket_index,
			COUNT(*) FILTER (WHERE success = true) AS success_count,
			COUNT(*) AS total_count
		FROM `+trafficObservationsSQL+`
		GROUP BY group_id, bucket_index
	`, pq.Array(groupIDs), startUTC, endUTC, bucketMinutes)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var groupID int64
		var bucketIndex int
		var successCount int64
		var totalCount int64
		if err := rows.Scan(&groupID, &bucketIndex, &successCount, &totalCount); err != nil {
			return nil, err
		}
		summary, ok := out[groupID]
		if !ok {
			continue
		}
		if bucketIndex < 0 || bucketIndex >= len(summary.Days) {
			continue
		}
		rate := availabilityRate(successCount, totalCount)
		summary.Days[bucketIndex].SuccessCount = successCount
		summary.Days[bucketIndex].TotalCount = totalCount
		summary.Days[bucketIndex].AvailabilityRate = rate
		summary.SuccessCount += successCount
		summary.TotalCount += totalCount
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, summary := range out {
		summary.AvailabilityRate = availabilityRate(summary.SuccessCount, summary.TotalCount)
	}

	// Read latest status inside the counting window so a group with no recent
	// traffic reports unknown instead of an older observation.
	latestRows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT ON (group_id) group_id, created_at, success
		FROM `+trafficObservationsSQL+`
		ORDER BY group_id, created_at DESC, success ASC
	`, pq.Array(groupIDs), startUTC, endUTC)
	if err != nil {
		return nil, err
	}
	defer func() { _ = latestRows.Close() }()

	for latestRows.Next() {
		var groupID int64
		var checkedAt time.Time
		var success bool
		if err := latestRows.Scan(&groupID, &checkedAt, &success); err != nil {
			return nil, err
		}
		if summary, ok := out[groupID]; ok {
			if success {
				summary.LastStatus = routing.GroupAvailabilityProbeStatusSuccess
			} else {
				summary.LastStatus = routing.GroupAvailabilityProbeStatusFailed
			}
			t := checkedAt
			summary.LastCheckedAt = &t
		}
	}
	if err := latestRows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}
