-- Covering indexes for user-visible monitoring aggregates.
--
-- The model-plaza monitoring queries scan the last 24 hours of usage and
-- terminal errors for every authorized group. Without covering indexes they
-- heap-fetch each row (including the kilobyte-scale timings document) and
-- sequentially scan ops_error_logs for the terminal-failure anti-join, which
-- pushed both endpoints past their query timeout. These indexes let the
-- aggregates run index-only: usage rows carry every projected column
-- including the precomputed ttft_ms/tps_value metrics, and the error indexes
-- restrict to terminal-eligible failures so the anti-join and the error
-- branch probe instead of scanning.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_monitoring_cover2
    ON public.usage_logs (created_at)
    INCLUDE (group_id, api_key_id, model, requested_model, request_source,
             request_id, duration_ms, input_tokens, cache_creation_tokens,
             cache_read_tokens, output_tokens, ttft_ms, tps_value);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_error_logs_terminal_eligible
    ON public.ops_error_logs (request_id, group_id, api_key_id)
    WHERE is_count_tokens = FALSE AND user_id IS NOT NULL
        AND COALESCE(status_code, 0) >= 400
        AND COALESCE(error_owner, '') <> 'client'
        AND (NOT COALESCE(is_business_limited, false)
            AND NOT (COALESCE(status_code, 0) IN (401, 403)
                AND NOT (upstream_status_code IS NOT NULL
                    OR COALESCE(CASE WHEN jsonb_typeof(COALESCE(NULLIF(upstream_errors, 'null'::jsonb), '[]'::jsonb)) = 'array'
                                     THEN jsonb_array_length(COALESCE(NULLIF(upstream_errors, 'null'::jsonb), '[]'::jsonb))
                                     ELSE 0 END, 0) > 0
                    OR LOWER(COALESCE(error_owner, '')) = 'provider')));

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_error_logs_monitoring_cover
    ON public.ops_error_logs (created_at)
    INCLUDE (group_id, api_key_id, model, requested_model, request_id)
    WHERE is_count_tokens = FALSE AND user_id IS NOT NULL
        AND COALESCE(status_code, 0) >= 400
        AND COALESCE(error_owner, '') <> 'client'
        AND (NOT COALESCE(is_business_limited, false)
            AND NOT (COALESCE(status_code, 0) IN (401, 403)
                AND NOT (upstream_status_code IS NOT NULL
                    OR COALESCE(CASE WHEN jsonb_typeof(COALESCE(NULLIF(upstream_errors, 'null'::jsonb), '[]'::jsonb)) = 'array'
                                     THEN jsonb_array_length(COALESCE(NULLIF(upstream_errors, 'null'::jsonb), '[]'::jsonb))
                                     ELSE 0 END, 0) > 0
                    OR LOWER(COALESCE(error_owner, '')) = 'provider')));
