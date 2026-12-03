package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/pkg/pagination"
)

// Pricing configuration lists accept an explicit descending ID order. The
// selected SQL fragment includes both the main column and its ID tie column, so
// the assertion checks the complete fragment returned to the query builder.

// TestPricingConfigListOrderBy_AllowsDescendingIDSort supplies ID sorting with
// a descending direction. It checks the complete generated order clause so list
// queries honor the selected direction.
func TestPricingConfigListOrderBy_AllowsDescendingIDSort(t *testing.T) {
	params := pagination.PaginationParams{
		SortBy:    "id",
		SortOrder: "desc",
	}

	require.Equal(t, "c.id DESC, c.id DESC", pricingConfigListOrderBy(params))
}

// TestPricingConfigListAllNullDescriptionAndSource loads one configuration
// whose description and billing source are SQL null. It checks both decode as
// empty strings instead of discarding the whole configuration list.
func TestPricingConfigListAllNullDescriptionAndSource(t *testing.T) {
	repo, mock := newConfigPricingTimeRepo(t)
	mock.ExpectQuery(`(?s)SELECT id, name, description, status, billing_model_source,.*FROM pricing_configs ORDER BY id`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "description", "status", "billing_model_source",
			"peak_rate_enabled", "peak_start", "peak_end", "peak_rate_multiplier",
			"long_context_pricing_enabled", "free_openai_fast",
			"batch_image_discount_multiplier", "batch_image_hold_multiplier",
			"web_search_price_per_call", "search_price_per_1k",
			"audio_realtime_price_per_min", "audio_tts_price_per_million_chars", "audio_stt_price_per_hour",
			"created_at", "updated_at",
		}).AddRow(
			int64(31), "ApophisCode 视频价格", nil, "active", nil,
			false, "", "", float64(0),
			false, false,
			float64(0), float64(0),
			nil, nil,
			nil, nil, nil,
			time.Time{}, time.Time{},
		))
	mock.ExpectQuery(`SELECT pricing_config_id, group_id FROM pricing_config_groups`).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"pricing_config_id", "group_id"}))
	mock.ExpectQuery(`(?s)SELECT id, pricing_config_id, models, billing_mode.*FROM pricing_config_model_pricing.*`).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows(configPricingTimeColumns))
	mock.ExpectQuery(`SELECT id, pricing_config_id, name, group_ids, provider_ids, sort_order, created_at, updated_at FROM pricing_config_provider_stats_pricing_rules`).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "pricing_config_id", "name", "group_ids", "provider_ids", "sort_order", "created_at", "updated_at"}))

	configs, err := repo.ListAll(context.Background())
	require.NoError(t, err)
	require.Len(t, configs, 1)
	require.Equal(t, "", configs[0].Description)
	require.Equal(t, "", configs[0].BillingModelSource)
	require.NoError(t, mock.ExpectationsWereMet())
}
