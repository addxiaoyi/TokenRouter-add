package postgres

import (
	"context"
	"errors"
	"math"

	"github.com/TokenFlux/TokenRouter/internal/ops"
)

// freewatch.go matches the plugin's current successful probes to gateway usage.
// Matching uses the configured probe credential, exact client model, and probe
// completion time. The plugin stores integer start seconds, so a two-second
// completion window admits that timestamp precision and ordinary persistence
// delay. Multiple matching requests leave the measurement unavailable instead
// of selecting an arbitrary request. Failed probes supply no performance row.
//
// Original output tokens and useful output timestamps determine request throughput
// and observed delivery rate. A single output arrival is buffered, even when the
// request subsequently spends time closing. Neither interval establishes the
// upstream model's internal generation speed, which remains explicitly absent.

// ReadFreewatchPerformance reads unambiguous current probes without exposing credentials.
// Only enabled installations and successful current model observations qualify.
// Missing usage, incomplete timing, or ambiguous matches produce no measurement;
// the caller owns query cancellation and the returned slice is independent.
//
// The dedicated probe key, exact requested model, and completion window identify
// each usage row. Request throughput includes the full plugin request interval.
// Delivery rate includes tokens reported in the first event and describes arrival
// throughput; it cannot establish when the upstream model generated those tokens.
func (s *UserMonitoringStore) ReadFreewatchPerformance(ctx context.Context) (_ []ops.FreewatchPerformance, returnErr error) {
	rows, err := s.db.QueryContext(ctx, `WITH settings AS (
        SELECT k.value FROM plugin_kv k JOIN plugin_installations i USING(plugin_id)
        WHERE k.plugin_id='helstare.freewatch' AND k.collection='settings'
            AND k.key='settings' AND i.enabled
    ), probes AS (
        SELECT m.value->>'model' AS model,
            (m.value->'history'->-1->>'ts')::bigint AS ts,
            (m.value->'history'->-1->>'ms')::bigint AS ms
        FROM plugin_kv m JOIN plugin_kv state ON state.plugin_id=m.plugin_id
            AND state.collection='state' AND state.key='state'
        WHERE m.plugin_id='helstare.freewatch' AND m.collection='state'
            AND state.value->'model_keys' ? m.key
            AND m.value->>'kind'='chat'
            AND m.value->'history'->-1->>'ok'='true'
    ) SELECT p.model,p.ts,p.ms,u.output_tokens,
        (u.timings->'values'->>'upstream_output_event_count')::bigint,
        (u.timings->'values'->>'upstream_first_output_ms')::bigint,
        (u.timings->'values'->>'upstream_last_output_ms')::bigint
    FROM probes p CROSS JOIN settings cfg
    JOIN api_keys key ON key.key=cfg.value->>'probe_key' AND key.deleted_at IS NULL
    CROSS JOIN LATERAL (
        SELECT usage.output_tokens,usage.timings,count(*) OVER() AS matches
        FROM usage_logs usage WHERE usage.api_key_id=key.id
            AND COALESCE(NULLIF(usage.requested_model,''),usage.model)=p.model
            AND usage.created_at>=to_timestamp(p.ts+p.ms/1000.0)-interval '2 seconds'
            AND usage.created_at<to_timestamp(p.ts+p.ms/1000.0)+interval '2 seconds'
            AND usage.timings->>'upstream_stream'='true'
            AND usage.timings->>'upstream_complete'='true'
            AND usage.timings->>'usage_complete'='true'
    ) u WHERE u.matches=1 AND p.ms>0 AND p.ts>=extract(epoch FROM now()-interval '24 hours')`)
	if err != nil {
		return nil, err
	}
	defer func() { returnErr = errors.Join(returnErr, rows.Close()) }()
	measurements := []ops.FreewatchPerformance{}
	for rows.Next() {
		var sample ops.FreewatchPerformance
		var first, last *int64
		if err := rows.Scan(&sample.Model, &sample.ProbeTS, &sample.ProbeDurationMS,
			&sample.OutputTokens, &sample.OutputEvents, &first, &last); err != nil {
			return nil, err
		}
		sample.Mode = "unknown"
		if sample.OutputTokens > 0 {
			// The full client interval includes waiting and closing, keeping a
			// buffered response from turning its short closing tail into a speed.
			throughput := math.Round(float64(sample.OutputTokens)*10000/float64(sample.ProbeDurationMS)) / 10
			sample.RequestTPS = &throughput
		}
		if sample.OutputEvents != nil && *sample.OutputEvents > 0 && first != nil && last != nil && *last >= *first {
			sample.Mode = "buffered"
			if *sample.OutputEvents > 1 && *last > *first {
				sample.Mode = "streaming"
				if sample.OutputTokens > 0 {
					// Delivery uses arrival offsets, including reported tokens in the
					// first event; it describes observed transport rather than generation.
					rate := math.Round(float64(sample.OutputTokens)*10000/float64(*last-*first)) / 10
					sample.DeliveryTPS = &rate
				}
			}
		}
		measurements = append(measurements, sample)
	}
	return measurements, rows.Err()
}
