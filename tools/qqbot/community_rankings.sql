-- community_rankings.sql selects public community leaderboard aggregates from
-- completed account activity. Experience uses the deployed account query,
-- invitations use successful relations, and prizes require completed payment.
-- Complete account positions stay internal; public consumers receive ten rows
-- and the authenticated account's own position from the same ordered collection.
WITH account_experience AS (
    /* EXPERIENCE_TOTALS */
), invitation_rank AS (
    SELECT account.id AS user_id,
        COALESCE(NULLIF(BTRIM(account.username), ''), '用户 ' || account.id::text) AS label,
        affiliate.aff_count AS invites
    FROM user_affiliates affiliate
    JOIN users account ON account.id = affiliate.user_id AND account.deleted_at IS NULL
    WHERE affiliate.aff_count > 0
    ORDER BY affiliate.aff_count DESC, account.id
), settled_prizes AS (
    SELECT (value->>'user_id')::bigint AS user_id,
        SUM((value->>'prize_amount')::numeric) AS prize_amount,
        COUNT(*) AS wins
    FROM plugin_kv
    WHERE plugin_id = 'helstare.lottery' AND collection = 'draws'
        AND value->>'status' = 'won'
    GROUP BY (value->>'user_id')::bigint
), lottery_rank AS (
    SELECT account.id AS user_id,
        COALESCE(NULLIF(BTRIM(account.username), ''), '用户 ' || account.id::text) AS label,
        prize.prize_amount, prize.wins
    FROM settled_prizes prize
    JOIN users account ON account.id = prize.user_id AND account.deleted_at IS NULL
    ORDER BY prize.prize_amount DESC, prize.wins DESC, account.id
), experience_rank AS (
    SELECT account.id AS user_id,
        COALESCE(NULLIF(BTRIM(account.username), ''), '用户 ' || account.id::text) AS label,
        experience.exp, experience.level_step
    FROM account_experience experience
    JOIN users account ON account.id = experience.user_id AND account.deleted_at IS NULL
    ORDER BY experience.exp DESC, account.id
)
SELECT json_build_object(
    'invites', COALESCE((SELECT json_agg(ranked ORDER BY invites DESC, user_id) FROM invitation_rank ranked), '[]'::json),
    'lottery', COALESCE((SELECT json_agg(ranked ORDER BY prize_amount DESC, wins DESC, user_id) FROM lottery_rank ranked), '[]'::json),
    'xp', COALESCE((SELECT json_agg(ranked ORDER BY exp DESC, user_id) FROM experience_rank ranked), '[]'::json)
);
