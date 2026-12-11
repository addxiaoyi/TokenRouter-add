-- Precomputed TTFT/TPS columns for usage_logs.
--
-- Monitoring aggregates average TTFT and TPS over the last 24 hours. Deriving
-- both from the timings JSONB document on every read re-parses roughly one
-- kilobyte of JSON per row per query, which pushed the model-plaza monitoring
-- endpoints past their query timeout once daily usage reached tens of
-- thousands of rows. Storing the derived values at write time makes those
-- aggregates index-only scans over plain numeric columns.
--
-- The columns are regular nullable columns maintained by a trigger instead of
-- GENERATED ALWAYS columns: adding a stored generated column rewrites the
-- whole table under an access-exclusive lock, while a nullable column plus
-- trigger is catalog-only and historical rows can be backfilled in batches
-- without blocking gateway writes. The trigger expressions are exactly the
-- derivations previously evaluated inline by the monitoring queries, so
-- stored values match the historical JSONB derivation row for row, including
-- NULL for non-streaming, incomplete, or inverted observations.
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS ttft_ms BIGINT;
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS tps_value NUMERIC;

CREATE OR REPLACE FUNCTION public.usage_logs_timing_metrics() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.ttft_ms := (CASE WHEN NEW.timings->>'upstream_stream'='true'
        AND (NEW.timings->'values'->>(CASE WHEN NEW.timings->>'ttft_mode'='first_event'
            THEN 'upstream_first_event_ms' ELSE 'upstream_first_output_ms' END))::bigint
            >= (NEW.timings->'values'->>'upstream_started_ms')::bigint
        THEN (NEW.timings->'values'->>(CASE WHEN NEW.timings->>'ttft_mode'='first_event'
            THEN 'upstream_first_event_ms' ELSE 'upstream_first_output_ms' END))::bigint
            - (NEW.timings->'values'->>'upstream_started_ms')::bigint END);
    NEW.tps_value := (CASE WHEN NEW.timings->>'upstream_stream'='true'
        AND NEW.timings->>'upstream_complete'='true'
        AND NEW.timings->>'usage_complete'='true'
        AND NEW.output_tokens>0
        AND ((NEW.timings->'values'->>'upstream_last_output_ms')::bigint
            - (NEW.timings->'values'->>'upstream_started_ms')::bigint)>0
        THEN ROUND(NEW.output_tokens*1000.0
            / ((NEW.timings->'values'->>'upstream_last_output_ms')::bigint
            - (NEW.timings->'values'->>'upstream_started_ms')::bigint),1) END);
    RETURN NEW;
END
$$;

DROP TRIGGER IF EXISTS usage_logs_timing_metrics_trigger ON usage_logs;
CREATE TRIGGER usage_logs_timing_metrics_trigger
    BEFORE INSERT OR UPDATE OF timings, output_tokens ON usage_logs
    FOR EACH ROW EXECUTE FUNCTION public.usage_logs_timing_metrics();
