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
// identify one model; vendor namespaces and version suffixes stay intact. Multiple
// terminal errors for one request contribute one failed observation, while rows
// without a request ID remain separate.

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
// Historical mappings resolve only spellings present in eligible errors before
// request-linked usage retains precedence. Ambiguous identities stay unmatched.
// The latest terminal error supplies a request's failed-model identity; an empty
// request ID leaves separate error observations intact.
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
	// Restrict historical service errors to request IDs from the selected models and
	// window. This preserves cross-window success exclusion without probing the full
	// error table once for each usage row. Rank terminal failures before model matching
	// so an earlier error cannot count when the request ends on a different model.
	rows, err := s.db.QueryContext(ctx, `WITH requested AS (
        SELECT group_id,model,lower(btrim(model)) AS identity
        FROM unnest($1::bigint[], $2::text[]) AS offers(group_id,model)
	), excluded_probe_keys AS MATERIALIZED (
		SELECT DISTINCT probe_key.id
        FROM plugin_kv probe_settings
        JOIN api_keys probe_key ON probe_settings.value->>'probe_key'=probe_key.key
        WHERE probe_settings.plugin_id='helstare.freewatch'
            AND probe_settings.collection='settings' AND probe_settings.key='settings'
    ), candidate_usage AS MATERIALIZED (
        SELECT u.group_id,u.api_key_id,u.request_id,u.created_at,u.model,u.duration_ms,
            `+usageTTFTSQL("u")+` AS ttft,u.output_tokens,(CASE WHEN u.timings->>'upstream_stream'='true' AND u.timings->>'upstream_complete'='true' AND u.timings->>'usage_complete'='true' AND u.output_tokens>0 THEN (u.timings->'values'->>'upstream_last_output_ms')::bigint-(u.timings->'values'->>'upstream_first_output_ms')::bigint END) AS decode_ms,
            `+usageCacheRateSQL("u")+` AS cache_rate,
            u.input_tokens,u.cache_creation_tokens,u.cache_read_tokens
        FROM usage_logs u JOIN requested r
            ON r.group_id=u.group_id AND r.identity=lower(btrim(u.model))
        WHERE u.request_source='user' AND u.created_at>=$3 AND u.created_at<$4
            AND NOT EXISTS (SELECT 1 FROM excluded_probe_keys probe WHERE probe.id=u.api_key_id)
    ), candidate_request_keys AS MATERIALIZED (
        SELECT DISTINCT request_id,group_id,api_key_id FROM candidate_usage
        WHERE NULLIF(request_id,'') IS NOT NULL
    ), terminal_usage_failures AS MATERIALIZED (
        SELECT DISTINCT e.request_id,e.group_id,e.api_key_id
        FROM candidate_request_keys candidate
        JOIN ops_error_logs e ON e.request_id=candidate.request_id
            AND e.group_id=candidate.group_id AND e.api_key_id=candidate.api_key_id
        WHERE `+userMonitoringFailureEligibilitySQL("e")+`
            AND NOT EXISTS (SELECT 1 FROM excluded_probe_keys probe WHERE probe.id=e.api_key_id)
    ), successful_usage AS MATERIALIZED (
        SELECT usage.* FROM candidate_usage usage
        WHERE NOT EXISTS (
            SELECT 1 FROM terminal_usage_failures failure
            WHERE failure.request_id=usage.request_id AND failure.group_id=usage.group_id
                AND failure.api_key_id=usage.api_key_id
        )
    ), eligible_errors AS MATERIALIZED (
        SELECT e.id,e.group_id,e.api_key_id,e.created_at,e.model,e.requested_model,e.request_id
        FROM ops_error_logs e
        WHERE e.group_id=ANY($1) AND e.created_at>=$3 AND e.created_at<$4
            AND `+userMonitoringFailureEligibilitySQL("e")+`
            AND NOT EXISTS (SELECT 1 FROM excluded_probe_keys probe WHERE probe.id=e.api_key_id)
    ), eligible_error_names AS (
        SELECT DISTINCT group_id,api_key_id,lower(btrim(model)) AS requested_identity
        FROM eligible_errors
    ), historical_mappings AS (
        SELECT u.group_id,u.api_key_id,lower(btrim(u.requested_model)) AS requested_identity,
            lower(btrim(u.model)) AS identity,min(NULLIF(u.model,'')) AS model,
            min(u.created_at) AS first_seen
        FROM usage_logs u
        JOIN eligible_error_names name ON name.group_id=u.group_id
            AND name.api_key_id=u.api_key_id
            AND name.requested_identity=lower(btrim(u.requested_model))
        WHERE u.request_source='user' AND u.created_at>=$3 AND u.created_at<$4
        GROUP BY u.group_id,u.api_key_id,lower(btrim(u.requested_model)),lower(btrim(u.model))
    ), error_mappings AS (
        SELECT e.id,CASE WHEN count(DISTINCT historical.identity)=1
            THEN min(historical.model) END AS model
        FROM eligible_errors e
        JOIN historical_mappings historical ON historical.api_key_id=e.api_key_id
            AND historical.group_id=e.group_id
            AND historical.requested_identity=lower(btrim(e.model))
            AND historical.first_seen<=e.created_at
        GROUP BY e.id
    ), resolved_errors AS MATERIALIZED (
        SELECT e.id,e.request_id,e.group_id,e.api_key_id,e.created_at,lower(btrim(COALESCE(
            (SELECT NULLIF(retained.model,'') FROM usage_logs retained
                WHERE NULLIF(e.request_id,'') IS NOT NULL
                    AND retained.request_id=e.request_id AND retained.group_id=e.group_id
                    AND retained.api_key_id=e.api_key_id
                    AND retained.request_source='user'
                ORDER BY retained.created_at DESC,retained.id DESC LIMIT 1),
            CASE WHEN e.model<>e.requested_model THEN NULLIF(e.model,'') END,
            mapping.model,
            CASE WHEN binding.id IS NOT NULL
                THEN btrim(substr(e.model,strpos(e.model,'/')+1)) END,
            NULLIF(e.requested_model,''),NULLIF(e.model,'')))) AS identity
        FROM eligible_errors e
        LEFT JOIN error_mappings mapping ON mapping.id=e.id
        LEFT JOIN api_key_composite_groups binding ON binding.api_key_id=e.api_key_id
            AND binding.group_id=e.group_id AND strpos(e.model,'/')>0
            AND binding.normalized_prefix=lower(btrim(split_part(e.model,'/',1)))
            AND EXISTS (SELECT 1 FROM api_keys key WHERE key.id=e.api_key_id AND key.is_composite)
	), latest_terminal_errors AS (
	    SELECT e.request_id,e.group_id,e.api_key_id,e.identity,e.created_at,
	        row_number() OVER (PARTITION BY e.request_id,e.group_id,e.api_key_id
	            ORDER BY e.created_at DESC,e.id DESC) AS request_rank
	    FROM resolved_errors e
	    WHERE NULLIF(e.request_id,'') IS NOT NULL
	), resolved_error_rows AS (
	    SELECT e.request_id,e.group_id,e.api_key_id,r.model,e.created_at
	    FROM latest_terminal_errors e JOIN requested r
	        ON r.group_id=e.group_id AND r.identity=e.identity
	    WHERE e.request_rank=1
    ), resolved_error_models AS (
        SELECT group_id,model,created_at FROM resolved_error_rows
        UNION ALL
        SELECT e.group_id,r.model,e.created_at
        FROM resolved_errors e JOIN requested r
            ON r.group_id=e.group_id AND r.identity=e.identity
        WHERE NULLIF(e.request_id,'') IS NULL
    ), observations AS (
        SELECT u.group_id,r.model,u.created_at,1::bigint AS success,0::bigint AS errors,
            u.duration_ms::double precision AS duration,u.ttft,u.output_tokens,u.decode_ms,u.cache_rate,
            u.input_tokens,u.cache_creation_tokens,u.cache_read_tokens
        FROM successful_usage u JOIN requested r
            ON r.group_id=u.group_id AND r.identity=lower(btrim(u.model))
        UNION ALL
        SELECT e.group_id,e.model,e.created_at,0,1,NULL,NULL,0,NULL,NULL,0,0,0
        FROM resolved_error_models e
    ), bucketed AS (
        SELECT *,date_bin($5 * interval '1 minute',created_at,
            TIMESTAMPTZ '2000-01-01 00:00:00+00') AS bucket FROM observations
    ) SELECT group_id,model,bucket,sum(success),sum(errors),avg(duration),avg(ttft),
        (sum(output_tokens) FILTER (WHERE decode_ms>=100)*1000.0/nullif(sum(decode_ms) FILTER (WHERE decode_ms>=100),0)),
        COALESCE(sum(input_tokens),0),COALESCE(sum(cache_creation_tokens),0),COALESCE(sum(cache_read_tokens),0),avg(cache_rate)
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
		var duration, ttft, tps, cacheRate *float64
		if err = rows.Scan(&offer.GroupID, &offer.Model, &bucket, &success, &failures, &duration, &ttft, &tps, &input, &creation, &read, &cacheRate); err != nil {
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
		model.CacheHitRate = cacheRate
		if success+failures > 0 {
			// Request counts weight busy and sparse periods equally per request.
			rate := float64(success) * 100 / float64(success+failures)
			model.SuccessRate = &rate
		}
	}
	return models, rows.Err()
}
