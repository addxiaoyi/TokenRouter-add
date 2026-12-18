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
// TPS averages only complete measured streams through the same expression used
// by usage reports; missing timing never contributes a synthetic zero speed.
// Failed observations follow Ops service eligibility: business restrictions and
// client-owned errors are excluded, while upstream failures remain eligible even
// when the upstream responds with a client-range status code.
// Freewatch's configured probe credential identifies automated gateway traffic
// even when those older usage records carry the ordinary user request source.
// One repeatable-read transaction fixes the database snapshot for summaries,
// trends, and popular models, so concurrent writes affect the next refresh.

// UserMonitoringStore reads group summaries using the application connection pool.
type UserMonitoringStore struct{ db *sql.DB } // externally managed query pool

// NewUserMonitoringStore binds aggregate reads without starting background work.
func NewUserMonitoringStore(db *sql.DB) *UserMonitoringStore { return &UserMonitoringStore{db: db} }

// ReadUserMonitoring fills authorized group observations through bounded aggregate queries.
// The caller supplies a validated window of at most seven days. Empty group
// input skips storage entirely, zero observations preserve nil success rates,
// and each query returns errors instead of synthesizing a healthy response.
// The supplied group slice is updated in place and contains current identity
// metadata. Success counts and final errors combine only for request success;
// cache rates use successful usage token totals, since failed requests supply
// no recorded input-token denominator in this projection.
//
// All three queries share a read-only repeatable-read transaction. Rows are closed
// before committing, and query or transaction failures return an error instead
// of publishing summaries assembled from different database snapshots.
func (s *UserMonitoringStore) ReadUserMonitoring(ctx context.Context, groups []ops.MonitoringGroup, start, end time.Time) (_ []ops.MonitoringGroup, returnErr error) {
	if len(groups) == 0 {
		return []ops.MonitoringGroup{}, nil
	}
	// Pin the same committed observations across all three reads; a shared time
	// window alone cannot exclude usage or error records written between statements.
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
	ids := make([]int64, 0, len(groups))
	byID := map[int64]int{}
	for i := range groups {
		ids = append(ids, groups[i].ID)
		byID[groups[i].ID] = i
		groups[i].Trend = []ops.MonitoringPoint{}
		groups[i].Models = []ops.MonitoringModel{}
	}
	rows, err := tx.QueryContext(ctx, `WITH observations AS (
        SELECT group_id,count(*) AS success,0::bigint AS errors,
            avg(duration_ms) AS duration,avg(`+usageTTFTSQL("")+`) AS ttft,
            COALESCE(sum(input_tokens),0) AS input_tokens,
            COALESCE(sum(cache_creation_tokens),0) AS cache_creation_tokens,
            COALESCE(sum(cache_read_tokens),0) AS cache_read_tokens,
            avg(`+usageCacheRateSQL("")+`) AS cache_rate,`+usageWeightedTPSSQL("")+` AS tps,count(DISTINCT model) AS active_models
        FROM usage_logs u WHERE `+userMonitoringSuccessSQL("u")+` AND group_id=ANY($1)
            AND created_at>=$2 AND created_at<$3 GROUP BY group_id
        UNION ALL
        SELECT group_id,0,count(*),NULL,NULL,0,0,0,NULL,NULL,0 FROM ops_error_logs e
        WHERE group_id=ANY($1) AND created_at>=$2 AND created_at<$3
            AND `+userMonitoringFailureSQL("e")+` GROUP BY group_id
    ) SELECT group_id,sum(success),sum(errors),max(duration),max(ttft),sum(input_tokens),
        sum(cache_creation_tokens),sum(cache_read_tokens),max(cache_rate),max(tps),max(active_models)
    FROM observations GROUP BY group_id`, pq.Array(ids), start, end)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, success, failures, input, creation, read, models int64
		var duration, ttft, cacheRate, tps *float64
		if err = rows.Scan(&id, &success, &failures, &duration, &ttft, &input, &creation, &read, &cacheRate, &tps, &models); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		g := &groups[byID[id]]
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
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return nil, err
	}
	// Align buckets to a stable UTC origin so refreshes do not shift historical
	// observations; the exact range still bounds both partial endpoint buckets.
	minutes := ops.UserMonitoringBucketMinutes(start, end)
	rows, err = tx.QueryContext(ctx, `SELECT group_id,bucket,sum(success),sum(errors) FROM (
        SELECT group_id,date_bin($4 * interval '1 minute',created_at,TIMESTAMPTZ '2000-01-01 00:00:00+00') AS bucket,
            count(*) AS success,0::bigint AS errors FROM usage_logs u
        WHERE `+userMonitoringSuccessSQL("u")+` AND group_id=ANY($1) AND created_at>=$2 AND created_at<$3 GROUP BY group_id,bucket
        UNION ALL
        SELECT group_id,date_bin($4 * interval '1 minute',created_at,TIMESTAMPTZ '2000-01-01 00:00:00+00'),0,count(*) FROM ops_error_logs e
        WHERE group_id=ANY($1) AND created_at>=$2 AND created_at<$3 AND `+userMonitoringFailureSQL("e")+` GROUP BY group_id,2
    ) samples GROUP BY group_id,bucket ORDER BY bucket`, pq.Array(ids), start, end, minutes)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var point ops.MonitoringPoint
		if err = rows.Scan(&id, &point.Time, &point.Success, &point.Errors); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		groups[byID[id]].Trend = append(groups[byID[id]].Trend, point)
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return nil, err
	}
	rows, err = tx.QueryContext(ctx, `WITH models AS (SELECT group_id,model,count(*) AS requests,avg(duration_ms) AS duration,avg(`+usageTTFTSQL("")+`) AS ttft,`+usageWeightedTPSSQL("")+` AS tps FROM usage_logs u WHERE `+userMonitoringSuccessSQL("u")+` AND group_id=ANY($1) AND created_at>=$2 AND created_at<$3 GROUP BY group_id,model), ranked AS (SELECT *,row_number() OVER(PARTITION BY group_id ORDER BY requests DESC,model) AS rank FROM models) SELECT group_id,model,requests,duration,ttft,tps FROM ranked WHERE rank<=10 ORDER BY group_id,rank`, pq.Array(ids), start, end)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var model ops.MonitoringModel
		if err = rows.Scan(&id, &model.Model, &model.Requests, &model.AvgDurationMS, &model.AvgTTFTMS, &model.AvgTPS); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		groups[byID[id]].Models = append(groups[byID[id]].Models, model)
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

// userMonitoringSuccessSQL selects user usage without a matching service failure.
// The alias is a code-owned usage table identifier. Billing can retain partial
// tokens after a failed stream, so a usage row alone does not prove success.
// Matching the internal request and routing group keeps an eligible final failure
// in the error branch without counting its tokens or timing as successful usage.
// Both branches share service eligibility and automated-probe exclusions, keeping
// model cards, group totals, and their histories on the same traffic population.
func userMonitoringSuccessSQL(alias string) string {
	return alias + `.request_source='user' AND ` + userMonitoringCustomerSQL(alias) + ` AND NOT EXISTS (
        SELECT 1 FROM ops_error_logs terminal
        WHERE NULLIF(` + alias + `.request_id,'') IS NOT NULL
            AND terminal.request_id=` + alias + `.request_id
            AND terminal.group_id=` + alias + `.group_id
            AND terminal.api_key_id=` + alias + `.api_key_id
            AND ` + userMonitoringFailureSQL("terminal") + `
    )`
}

// userMonitoringFailureSQL selects terminal service failures from authenticated requests.
// The alias is a code-owned error table identifier. Ops business restrictions and
// client-owned errors stay outside service success rates; successful responses
// with recovered upstream attempts remain successful. The same predicate feeds
// model totals, group totals, and interval histories so changing presentation
// cannot change which failures qualify for the observation window.
func userMonitoringFailureSQL(alias string) string {
	return userMonitoringFailureEligibilitySQL(alias) + ` AND ` + userMonitoringCustomerSQL(alias)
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

// userMonitoringCustomerSQL excludes the configured Freewatch probe credential.
// The code-owned alias supplies an API-key identity. Matching the plugin's saved
// credential inside PostgreSQL also recognizes historical user-source rows;
// credentials and plugin configuration never enter the public monitoring response.
// The filter uses explicit configuration, independently of key names, user agents,
// model spelling, and whether the scheduled probe is currently enabled.
func userMonitoringCustomerSQL(alias string) string {
	return `NOT EXISTS (
        SELECT 1 FROM api_keys probe_key
        JOIN plugin_kv probe_settings ON probe_settings.plugin_id='helstare.freewatch'
            AND probe_settings.collection='settings' AND probe_settings.key='settings'
            AND probe_settings.value->>'probe_key'=probe_key.key
        WHERE probe_key.id=` + alias + `.api_key_id
    )`
}
