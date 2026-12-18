-- TPS is decode speed (first useful output -> last useful output), not
-- output over the whole attempt. Including TTFT/prefill/reasoning wait made
-- monitoring TPS far below observed generation speed, especially for
-- reasoning models and short replies. Intervals under 100ms (single or
-- buffered chunks) carry no decode evidence and stay NULL.

CREATE OR REPLACE FUNCTION public.usage_logs_timing_metrics() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    decode_interval BIGINT;
BEGIN
    NEW.ttft_ms := (CASE WHEN NEW.timings->>'upstream_stream'='true'
        AND (NEW.timings->'values'->>(CASE WHEN NEW.timings->>'ttft_mode'='first_event'
            THEN 'upstream_first_event_ms' ELSE 'upstream_first_output_ms' END))::bigint
            >= (NEW.timings->'values'->>'upstream_started_ms')::bigint
        THEN (NEW.timings->'values'->>(CASE WHEN NEW.timings->>'ttft_mode'='first_event'
            THEN 'upstream_first_event_ms' ELSE 'upstream_first_output_ms' END))::bigint
            - (NEW.timings->'values'->>'upstream_started_ms')::bigint END);
    decode_interval := (NEW.timings->'values'->>'upstream_last_output_ms')::bigint
        - (NEW.timings->'values'->>'upstream_first_output_ms')::bigint;
    IF NEW.timings->>'upstream_stream'='true'
        AND NEW.timings->>'upstream_complete'='true'
        AND NEW.timings->>'usage_complete'='true'
        AND NEW.output_tokens>0 AND decode_interval>=100 THEN
        NEW.tps_value := ROUND(NEW.output_tokens*1000.0/decode_interval,1);
    ELSE
        NEW.tps_value := NULL;
    END IF;
    RETURN NEW;
END
$$;
-- No backfill: a mass UPDATE over the monitoring window outlasts the deploy
-- health check and triggers rollback. Monitoring aggregates derive the
-- decode interval from stored timings, so history is correct immediately;
-- tps_value rows written before this migration keep the old definition
-- until they age out of the window.
