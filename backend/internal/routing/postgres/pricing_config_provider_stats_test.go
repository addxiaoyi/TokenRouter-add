package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

// pricing_config_provider_stats_test.go checks provider-cost interval loading
// with mocked rows. The null tier-label case guards the scan feeding the
// provider statistics price tree, where one null row used to fail the whole
// pricing cache build.

// TestBatchLoadProviderStatsIntervalsNullTierLabel loads one provider-cost
// interval row whose tier label is SQL null. It checks the label decodes as
// an empty string instead of failing the provider-cost interval load.
func TestBatchLoadProviderStatsIntervalsNullTierLabel(t *testing.T) {
	repo, mock := newConfigPricingTimeRepo(t)
	mock.ExpectQuery(`(?s)SELECT id, pricing_id, min_tokens, max_tokens, tier_label,.*FROM pricing_config_provider_stats_pricing_intervals.*`).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "pricing_id", "min_tokens", "max_tokens", "tier_label",
			"input_price", "output_price", "cache_write_price", "cache_write_5m_price", "cache_write_1h_price", "cache_write_30m_price", "cache_write_12h_price", "cache_read_price",
			"per_request_price", "sort_order", "created_at", "updated_at",
		}).AddRow(
			int64(1), int64(1), 0, nil, nil,
			nil, nil, nil, nil, nil, nil, nil, nil,
			nil, 0, time.Time{}, time.Time{},
		))

	intervalMap, err := repo.batchLoadProviderStatsIntervals(context.Background(), []int64{1})
	require.NoError(t, err)
	require.Len(t, intervalMap[int64(1)], 1)
	require.Equal(t, "", intervalMap[int64(1)][0].TierLabel)
	require.NoError(t, mock.ExpectationsWereMet())
}
