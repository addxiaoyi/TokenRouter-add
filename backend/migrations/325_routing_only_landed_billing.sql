-- Landed-group billing: a routing-only group only selects providers; the
-- price of a request is resolved from the billing group recorded on the
-- provider binding that actually served it (provider_groups.billing_group_id),
-- and usage_logs.billing_group_id records which group priced each request.
-- All three columns are inert while routing_only stays false everywhere:
-- existing groups keep billing from their own rate multiplier, bindings
-- without a billing group keep entry-group billing, and historical usage
-- rows keep a null billing group. Deleting a billing group clears the
-- reference instead of cascading, so bindings fall back to entry-group
-- billing and usage history survives.
ALTER TABLE groups ADD COLUMN IF NOT EXISTS routing_only BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE provider_groups ADD COLUMN IF NOT EXISTS billing_group_id BIGINT REFERENCES groups(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_provider_groups_billing_group_id ON provider_groups(billing_group_id);
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS billing_group_id BIGINT REFERENCES groups(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_usage_logs_billing_group_id ON usage_logs(billing_group_id);
ALTER TABLE batch_image_jobs ADD COLUMN IF NOT EXISTS billing_group_id BIGINT REFERENCES groups(id) ON DELETE SET NULL;
