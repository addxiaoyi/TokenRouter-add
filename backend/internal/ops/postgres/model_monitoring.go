package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/lib/pq"

	"github.com/TokenFlux/TokenRouter/internal/ops"
)

// model_monitoring.go aggregates request observations for quoted model offers.
// Each offer retains both its routing group and public model identifier.
// The caller supplies only authorized offers from a bounded catalog page, keeping
// the response independent of model popularity and other groups' traffic. Models
// without observations retain null measurements and empty histories instead of
// inheriting the containing group's request success rate or cache denominator.
//
// One SQL statement produces totals and aligned buckets from the same database
// snapshot. Grouping sets preserve request-weighted totals without averaging
// bucket percentages, and eligible service failures contribute to request counts
// while successful usage supplies nullable performance and input-token caching.
// Usage stores the routing model alongside its original client spelling. Error
// capture keeps the client spelling, so retained usage resolves historical key
// mappings before current composite bindings are consulted. New errors already
// retain routed model identity separately from their original client spelling.
// Matching ignores surrounding whitespace and case, as routing model rules do,
// while responses keep the requested catalog spelling. Historical mappings must
// identify one model; vendor namespaces and version suffixes stay intact.

// ReadUserModelMonitoring returns independent observations for the supplied offers.
// Callers validate authorization and bound the observation window and offer count.
// Offers are deduplicated without changing their order, and missing observations
// preserve null rates. One grouping-set query supplies summaries and histories
// from the same statement snapshot, so a concurrent request cannot appear in only
// one representation. Only successful user usage contributes timing and token
// statistics; eligible terminal service errors contribute failed-request counts.
// Error identities prefer the request's usage model, then an explicit routed
// error model, an unambiguous historical model mapping, and finally the saved
// requested name. Current composite key bindings resolve remaining prefixed
// names. Unresolvable names stay unmatched instead of guessing by suffix.
// Historical mappings aggregate once per window, and error identities resolve
// once per observation before matching the requested offers.
func (s *UserMonitoringStore) ReadUserModelMonitoring(ctx context.Context, offers []ops.MonitoringModelOffer, start, end time.Time) (_ []ops.MonitoringModelStats, returnErr error) {
	models := make([]ops.MonitoringModelStats, 0, len(offers))
	positions := make(map[ops.MonitoringModelOffer]int, len(offers))
	groupIDs := make([]int64, 0, len(offers))
	names := make([]string, 0, len(offers))
	for _, offer := range offers {
		if _, exists := positions[offer]; exists {
			continue
		}
		positions[offer] = len(models)
		groupIDs = append(groupIDs, offer.GroupID)
		names = append(names, offer.Model)
		models = append(models, ops.MonitoringModelStats{MonitoringModelOffer: offer, Trend: []ops.MonitoringPoint{}})
	}
	if len(models) == 0 {
		return models, nil
	}
	rows, err := s.db.QueryContext(ctx, `WITH requested AS (
        SELECT group_id,model,lower(btrim(model)) AS identity
        FROM unnest($1::bigint[], $2::text[]) AS offers(group_id,model)
    ), historical_mappings AS MATERIALIZED (
        SELECT group_id,api_key_id,lower(btrim(requested_model)) AS requested_identity,
            lower(btrim(model)) AS identity,min(NULLIF(model,'')) AS model,
            min(created_at) AS first_seen
        FROM usage_logs
        WHERE group_id=ANY($1) AND request_source='user'
            AND created_at>=$3 AND created_at<$4
        GROUP BY group_id,api_key_id,lower(btrim(requested_model)),lower(btrim(model))
    ), resolved_errors AS MATERIALIZED (
        SELECT e.group_id,e.created_at,lower(btrim(COALESCE(
            (SELECT NULLIF(retained.model,'') FROM usage_logs retained
                WHERE NULLIF(e.request_id,'') IS NOT NULL
                    AND retained.request_id=e.request_id AND retained.group_id=e.group_id
                    AND retained.api_key_id=e.api_key_id
                    AND retained.request_source='user'
                ORDER BY retained.created_at DESC,retained.id DESC LIMIT 1),
            CASE WHEN e.model<>e.requested_model THEN NULLIF(e.model,'') END,
            (SELECT CASE WHEN count(DISTINCT historical.identity)=1
                    THEN min(historical.model) END
                FROM historical_mappings historical
                WHERE historical.api_key_id=e.api_key_id AND historical.group_id=e.group_id
                    AND historical.requested_identity=lower(btrim(e.model))
                    AND historical.first_seen<=e.created_at),
            CASE WHEN binding.id IS NOT NULL
                THEN btrim(substr(e.model,strpos(e.model,'/')+1)) END,
            NULLIF(e.requested_model,''),NULLIF(e.model,'')))) AS identity
        FROM ops_error_logs e
        LEFT JOIN api_key_composite_groups binding ON binding.api_key_id=e.api_key_id
            AND binding.group_id=e.group_id AND strpos(e.model,'/')>0
            AND binding.normalized_prefix=lower(btrim(split_part(e.model,'/',1)))
            AND EXISTS (SELECT 1 FROM api_keys key WHERE key.id=e.api_key_id AND key.is_composite)
        WHERE e.group_id=ANY($1) AND e.created_at>=$3 AND e.created_at<$4
            AND `+userMonitoringFailureSQL("e")+`
    ), observations AS (
        SELECT u.group_id,r.model,u.created_at,1::bigint AS success,0::bigint AS errors,
            u.duration_ms::double precision AS duration,`+usageTTFTSQL("u")+` AS ttft,
            `+usageTPSSQL("u")+` AS tps,u.input_tokens,u.cache_creation_tokens,u.cache_read_tokens
        FROM usage_logs u JOIN requested r
            ON r.group_id=u.group_id AND r.identity=lower(btrim(u.model))
        WHERE `+userMonitoringSuccessSQL("u")+` AND u.created_at>=$3 AND u.created_at<$4
        UNION ALL
        SELECT e.group_id,r.model,e.created_at,0,1,NULL,NULL,NULL,0,0,0
        FROM resolved_errors e JOIN requested r
            ON r.group_id=e.group_id AND r.identity=e.identity
    ), bucketed AS (
        SELECT *,date_bin($5 * interval '1 minute',created_at,
            TIMESTAMPTZ '2000-01-01 00:00:00+00') AS bucket FROM observations
    ) SELECT group_id,model,bucket,sum(success),sum(errors),avg(duration),avg(ttft),avg(tps),
        COALESCE(sum(input_tokens),0),COALESCE(sum(cache_creation_tokens),0),COALESCE(sum(cache_read_tokens),0)
    FROM bucketed GROUP BY GROUPING SETS ((group_id,model),(group_id,model,bucket))
    ORDER BY group_id,model,bucket NULLS FIRST`, pq.Array(groupIDs), pq.Array(names), start, end, ops.UserMonitoringBucketMinutes(start, end))
	if err != nil {
		return nil, err
	}
	// Release the query cursor after scanning so both scan errors and close errors
	// reach the caller instead of publishing a partially read observation snapshot.
	defer func() { returnErr = errors.Join(returnErr, rows.Close()) }()
	for rows.Next() {
		var offer ops.MonitoringModelOffer
		var bucket *time.Time
		var success, failures, input, creation, read int64
		var duration, ttft, tps *float64
		if err = rows.Scan(&offer.GroupID, &offer.Model, &bucket, &success, &failures, &duration, &ttft, &tps, &input, &creation, &read); err != nil {
			return nil, err
		}
		model := &models[positions[offer]]
		if bucket != nil {
			model.Trend = append(model.Trend, ops.MonitoringPoint{Time: *bucket, Success: success, Errors: failures})
			continue
		}
		model.Success = success
		model.Errors = failures
		model.AvgDurationMS = duration
		model.AvgTTFTMS = ttft
		model.AvgTPS = tps
		model.CacheHitRate = ops.CacheHitRate(read, input, creation)
		if success+failures > 0 {
			// Request counts weight busy and sparse periods equally per request.
			rate := float64(success) * 100 / float64(success+failures)
			model.SuccessRate = &rate
		}
	}
	return models, rows.Err()
}
