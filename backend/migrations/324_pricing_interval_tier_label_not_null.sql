-- Backfill null interval tier labels with the stored empty-string convention
-- for unlabeled intervals, then forbid nulls. A null label previously broke
-- the pricing cache build: the interval loaders scanned tier_label into a
-- plain string, so one null row discarded every pricing configuration and
-- left all groups without prices. Writers already store empty strings for
-- unlabeled intervals, so the constraint matches existing write behavior.
UPDATE pricing_config_pricing_intervals SET tier_label = '' WHERE tier_label IS NULL;
ALTER TABLE pricing_config_pricing_intervals ALTER COLUMN tier_label SET NOT NULL;
UPDATE pricing_config_provider_stats_pricing_intervals SET tier_label = '' WHERE tier_label IS NULL;
ALTER TABLE pricing_config_provider_stats_pricing_intervals ALTER COLUMN tier_label SET NOT NULL;
