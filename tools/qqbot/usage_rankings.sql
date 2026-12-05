-- usage_rankings.sql groups retained request records by the paying account.
-- The exporter substitutes fixed eligibility and ordering clauses matching the
-- website's usage ranking policy; calendar bounds remain psql parameters.
WITH user_usage AS (
    SELECT COALESCE(log.billing_user_id, log.user_id) AS user_id,
        COUNT(*) AS requests,
        COALESCE(SUM(log.input_tokens + log.output_tokens +
            log.cache_creation_tokens + log.cache_read_tokens), 0) AS total_tokens,
        COALESCE(SUM(log.actual_cost), 0) AS actual_cost
    FROM usage_logs log
    WHERE log.created_at >= :'start'::timestamptz
        AND log.created_at < :'end'::timestamptz
        AND COALESCE(log.billing_user_id, log.user_id) > 0
    GROUP BY COALESCE(log.billing_user_id, log.user_id)
), ranked AS (
    SELECT * FROM user_usage WHERE /* ELIGIBILITY */
    ORDER BY /* ORDERING */
)
SELECT COALESCE(json_agg(visible), '[]'::json)
FROM (
    SELECT ranked.*, COALESCE(NULLIF(BTRIM(account.username), ''),
        'User #' || ranked.user_id::text) AS display_name
    FROM ranked
    LEFT JOIN users account ON account.id = ranked.user_id
    ORDER BY /* ORDERING */
) visible;
