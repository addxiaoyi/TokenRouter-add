package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"

	"github.com/TokenFlux/TokenRouter/internal/ops"
)

// user_monitoring.go aggregates authorized group traffic for user service monitoring.
// Successful usage records and final client errors are separate observations;
// eligible terminal service errors take precedence over usage retained for
// billing, while recovered upstream attempts do not become client failures.
// Aligned time buckets keep missing traffic distinct from measured success,
// and nullable timing preserves
// historical records without first-token or duration observations.
//
// Every query restricts the supplied authorized group IDs and time boundaries.
// Only counts, group identity, model names, and aggregate timings leave storage.
// Model rows are bounded per group, and no provider, credential, request payload,
// or internal diagnostic fields enter the user-facing projection. Cache rates
// reuse the administrator token denominator while retaining the authorized group
// set, and missing input tokens remain distinct from an observed zero hit rate.
// TPS averages only complete measured streams from the precomputed tps_value
// column; missing timing never contributes a synthetic zero speed.
// Failed observations follow Ops service eligibility: business restrictions and
// client-owned errors are excluded, while upstream failures remain eligible even
// when the upstream responds with a client-range status code.
// Freewatch's configured probe credential identifies automated gateway traffic
// even when those older usage records carry the ordinary user request source.
// One repeatable-read transaction and one materialized observation set fix the
// database snapshot for summaries, trends, and popular models, so concurrent
// writes affect the next refresh and the window is scanned only once.

// UserMonitoringStore reads group summaries using the application connection pool.
type UserMonitoringStore struct{ db *sql.DB } // externally managed query pool

// NewUserMonitoringStore binds aggregate reads without starting background work.
func NewUserMonitoringStore(db *sql.DB) *UserMonitoringStore { return &UserMonitoringStore{db: db} }

// ReadUserMonitoring fills authorized group observations through one bounded
// aggregate query. The caller supplies a validated window of at most seven
// days. Empty group input skips storage entirely, zero observations preserve
// nil success rates, and query failures return errors instead of synthesizing
// a healthy response. The supplied group slice is updated in place and
// contains current identity metadata. Success counts and final errors combine
// only for request success; cache rates use successful usage token totals,
// since failed requests supply no recorded input-token denominator here.
//
// Successful usage and eligible errors are materialized once and reused by
// the summary, trend, and popular-model aggregates. Scanning the window once
// per aggregate, probing terminal failures row by row, and re-parsing the
// timings document for TPS each pushed the 24-hour read past its timeout at
// production volume. The materialized rows project only columns carried by
// the monitoring covering indexes, and TPS derives from the precomputed
// tps_value column, so the read stays index-only. Terminal failures are
// bounded to one day either side of the window: a failure and its retained
// usage row are written seconds apart, so the bound cannot separate a pair,
// and it lets the failure set hash-join from the covering index instead of
// probing the error table once per usage row. One repeatable-read transaction
// fixes the snapshot, and a raised local work_mem keeps the hash joins and
// distinct-model sort in memory without changing server-wide settings.
func (s *UserMonitoringStore) ReadUserMonitoring(ctx context.Context, groups []ops.MonitoringGroup, start, end time.Time) (_ []ops.MonitoringGroup, returnErr error) {
	if len(groups) == 0 {
		return []ops.MonitoringGroup{}, nil
	}
	// Pin the same committed observations across the aggregate reads; a shared
	// time window alone cannot exclude records written between statements.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return nil, err
	}
	// Release the transaction on every early return, preserving cleanup errors
	// while treating an already committed or cancelled transaction as fully released.
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			returnErr = errors.Join(returnErr, err)
		}
	}()
	// The hash joins over a seven-day window spill at the server default
	// work_mem, and spilled batches re-read the materialized rows from disk.
	if _, err := tx.ExecContext(ctx, `SET LOCAL work_mem='32MB'`); err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(groups))
	byID := map[int64]int{}
	for i := range groups {
		ids = append(ids, groups[i].ID)
		byID[groups[i].ID] = i
		groups[i].Trend = []ops.MonitoringPoint{}
		groups[i].Models = []ops.MonitoringModel{}
	}
	// Align buckets to a stable UTC origin so refreshes do not shift historical
	// observations; the exact range still bounds both partial endpoint buckets.
	minutes := ops.UserMonitoringBucketMinutes(start, end)
	rows, err := tx.QueryContext(ctx, `WITH probe_keys AS MATERIALIZED (`+userMonitoringProbeKeysSQL()+`
    ), terminal_failures AS MATERIALIZED (
        SELECT DISTINCT e.request_id,e.group_id,e.api_key_id
        FROM ops_error_logs e
        WHERE e.group_id=ANY($1)
            AND e.created_at>=$2::timestamptz-interval '1 day' AND e.created_at<$3::timestamptz+interval '1 day'
            AND `+userMonitoringFailureEligibilitySQL("e")+`
            AND NOT EXISTS (SELECT 1 FROM probe_keys probe WHERE probe.id=e.api_key_id)
    ), successful AS MATERIALIZED (
        SELECT u.group_id,u.model,u.created_at,u.duration_ms,`+usageTTFTSQL("u")+` AS ttft_ms,
            u.input_tokens,u.cache_creation_tokens,u.cache_read_tokens,
            u.output_tokens,u.tps_value
        FROM usage_logs u
        WHERE u.request_source='user' AND u.group_id=ANY($1)
            AND u.created_at>=$2 AND u.created_at<$3
            AND NOT EXISTS (SELECT 1 FROM probe_keys probe WHERE probe.id=u.api_key_id)
            AND NOT EXISTS (
                SELECT 1 FROM terminal_failures failure
                WHERE failure.request_id=u.request_id
                    AND failure.group_id=u.group_id
                    AND failure.api_key_id=u.api_key_id
            )
    ), eligible_errors AS MATERIALIZED (
        SELECT e.group_id,e.created_at
        FROM ops_error_logs e
        WHERE e.group_id=ANY($1) AND e.created_at>=$2 AND e.created_at<$3
            AND `+userMonitoringFailureEligibilitySQL("e")+`
            AND NOT EXISTS (SELECT 1 FROM probe_keys probe WHERE probe.id=e.api_key_id)
    ), summary AS (
        SELECT group_id,count(*) AS success,0::bigint AS errors,
            avg(duration_ms) AS duration,avg(ttft_ms) AS ttft,
            COALESCE(sum(input_tokens),0) AS input_tokens,
            COALESCE(sum(cache_creation_tokens),0) AS cache_creation_tokens,
            COALESCE(sum(cache_read_tokens),0) AS cache_read_tokens,
            avg(`+usageCacheRateSQL("")+`) AS cache_rate,`+usageWeightedTPSSQL("")+` AS tps,
            count(DISTINCT model) AS active_models
        FROM successful GROUP BY group_id
        UNION ALL
        SELECT group_id,0,count(*),NULL,NULL,0,0,0,NULL,NULL,0
        FROM eligible_errors GROUP BY group_id
    ), trend AS (
        SELECT group_id,bucket,sum(success) AS success,sum(errors) AS errors FROM (
            SELECT group_id,date_bin($4 * interval '1 minute',created_at,TIMESTAMPTZ '2000-01-01 00:00:00+00') AS bucket,
                count(*) AS success,0::bigint AS errors
            FROM successful GROUP BY group_id,bucket
            UNION ALL
            SELECT group_id,date_bin($4 * interval '1 minute',created_at,TIMESTAMPTZ '2000-01-01 00:00:00+00'),0,count(*)
            FROM eligible_errors GROUP BY group_id,2
        ) samples GROUP BY group_id,bucket
    ), model_stats AS (
        SELECT group_id,model,count(*) AS requests,avg(duration_ms) AS duration,
            avg(ttft_ms) AS ttft,`+usageWeightedTPSSQL("")+` AS tps
        FROM successful GROUP BY group_id,model
    ), ranked AS (
        SELECT *,row_number() OVER (PARTITION BY group_id ORDER BY requests DESC,model) AS rank
        FROM model_stats
    )
    SELECT 0 AS kind,group_id,NULL::timestamptz AS bucket,NULL::text AS model,
        sum(success),sum(errors),max(duration),max(ttft),max(tps),
        sum(input_tokens),sum(cache_creation_tokens),sum(cache_read_tokens),
        max(cache_rate),max(active_models),0::bigint AS sort_key
    FROM summary GROUP BY group_id
    UNION ALL
    SELECT 1,group_id,bucket,NULL,success,errors,NULL,NULL,NULL,0,0,0,NULL,0,0
    FROM trend
    UNION ALL
    SELECT 2,group_id,NULL,model,requests,0,duration,ttft,tps,0,0,0,NULL,0,rank
    FROM ranked WHERE rank<=10
    ORDER BY kind,group_id,bucket NULLS FIRST,sort_key`, pq.Array(ids), start, end, minutes)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var kind int
		var id, success, failures, input, creation, read, models, sortKey int64
		var bucket *time.Time
		var modelName *string
		var duration, ttft, tps, cacheRate *float64
		if err = rows.Scan(&kind, &id, &bucket, &modelName, &success, &failures, &duration, &ttft, &tps, &input, &creation, &read, &cacheRate, &models, &sortKey); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		g := &groups[byID[id]]
		switch kind {
		case 0:
			g.InputTokens = input
			g.CacheCreationTokens = creation
			g.CacheReadTokens = read
			g.CacheHitRate = cacheRate
			g.Success = success
			g.Errors = failures
			g.AvgDurationMS = duration
			g.AvgTTFTMS = ttft
			g.AvgTPS = tps
			g.ActiveModels = models
			if success+failures > 0 {
				rate := float64(success) * 100 / float64(success+failures)
				g.SuccessRate = &rate
			}
		case 1:
			g.Trend = append(g.Trend, ops.MonitoringPoint{Time: *bucket, Success: success, Errors: failures})
		case 2:
			g.Models = append(g.Models, ops.MonitoringModel{Model: *modelName, Requests: success, AvgDurationMS: duration, AvgTTFTMS: ttft, AvgTPS: tps})
		}
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	// Finish the shared read before publishing any aggregates, so commit failure
	// follows the same explicit error path as an incomplete query or row scan.
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return groups, nil
}

// userMonitoringProbeKeysSQL returns the Freewatch probe credential identities
// as a materialized-CTE body shared by the group and model reads. Matching the
// plugin's saved credential inside PostgreSQL also recognizes historical
// user-source rows; credentials and plugin configuration never enter the
// public monitoring response. The filter uses explicit configuration,
// independently of key names, user agents, model spelling, and whether the
// scheduled probe is currently enabled. Resolving the credential once per
// query lets the planner hash-join the exclusion instead of re-resolving the
// plugin settings for every usage and error row.
func userMonitoringProbeKeysSQL() string {
	return `
        SELECT DISTINCT probe_key.id
        FROM plugin_kv probe_settings
        JOIN api_keys probe_key ON probe_settings.value->>'probe_key'=probe_key.key
        WHERE probe_settings.plugin_id='helstare.freewatch'
            AND probe_settings.collection='settings' AND probe_settings.key='settings'`
}

// userMonitoringFailureEligibilitySQL selects authenticated terminal service failures.
// The caller applies the configured Freewatch key exclusion at the narrowest useful scope,
// keeping group-level reads unchanged while model reads reuse their request-level key set.
func userMonitoringFailureEligibilitySQL(alias string) string {
	return alias + `.is_count_tokens=FALSE AND ` + alias + `.user_id IS NOT NULL
        AND COALESCE(` + alias + `.status_code,0)>=400
        AND COALESCE(` + alias + `.error_owner,'')<>'client' AND ` +
		opsSLACountableSQL(alias+".status_code", alias+".upstream_status_code", alias+".upstream_errors", alias+".error_owner", alias+".is_business_limited", nil)
}
