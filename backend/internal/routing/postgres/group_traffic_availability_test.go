package postgres

import (
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/routing"
)

// group_traffic_availability_test.go checks traffic summary mapping with mocked SQL.
// Fixtures isolate bucket arithmetic, window totals, latest-status selection, and
// read failures without a database. The mocked queries return the same row shapes
// as PostgreSQL, so mapping errors surface here while bucket alignment against
// real storage is covered by the integration test.

// TestGroupTrafficAvailabilitySummary supplies bucket and latest rows for two groups and an
// empty third group. It checks window totals, per-bucket rates, unknown empty buckets, and
// latest status with its observation time.
func TestGroupTrafficAvailabilitySummary(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	now := time.Date(2053, 11, 23, 12, 0, 0, 0, time.UTC)
	start := time.Date(2053, 11, 22, 12, 0, 0, 0, time.UTC)
	ids := []int64{1, 2, 3}
	mock.ExpectQuery("bucket_index").WithArgs(pq.Array(ids), start, now, 30).WillReturnRows(
		sqlmock.NewRows([]string{"group_id", "bucket_index", "success_count", "total_count"}).
			AddRow(1, 46, 2, 3).
			AddRow(1, 47, 1, 1).
			AddRow(2, 46, 1, 1),
	)
	mock.ExpectQuery("DISTINCT ON").WithArgs(pq.Array(ids), start, now).WillReturnRows(
		sqlmock.NewRows([]string{"group_id", "created_at", "success"}).
			AddRow(1, time.Date(2053, 11, 23, 11, 35, 0, 0, time.UTC), true).
			AddRow(2, time.Date(2053, 11, 23, 11, 0, 0, 0, time.UTC), true),
	)
	got, err := NewGroupTrafficAvailabilityStore(db).GetSummaryByGroupIDs(t.Context(), ids, 1, 30, "UTC", now)
	require.NoError(t, err)
	require.Len(t, got, 3)

	first := got[1]
	require.Equal(t, 1, first.WindowDays)
	require.Equal(t, 30, first.BucketMinutes)
	require.Len(t, first.Days, 48)
	require.Equal(t, "2053-11-22T12:00:00Z", first.Days[0].Date)
	require.EqualValues(t, 4, first.TotalCount)
	require.EqualValues(t, 3, first.SuccessCount)
	require.InDelta(t, 0.75, *first.AvailabilityRate, 0.000001)
	require.Nil(t, first.Days[0].AvailabilityRate)
	require.EqualValues(t, 2, first.Days[46].SuccessCount)
	require.EqualValues(t, 3, first.Days[46].TotalCount)
	require.InDelta(t, 2.0/3.0, *first.Days[46].AvailabilityRate, 0.000001)
	require.EqualValues(t, 1, first.Days[47].SuccessCount)
	require.EqualValues(t, 1, first.Days[47].TotalCount)
	require.InDelta(t, 1.0, *first.Days[47].AvailabilityRate, 0.000001)
	require.Equal(t, routing.GroupAvailabilityProbeStatusSuccess, first.LastStatus)
	require.True(t, time.Date(2053, 11, 23, 11, 35, 0, 0, time.UTC).Equal(*first.LastCheckedAt))

	second := got[2]
	require.EqualValues(t, 1, second.TotalCount)
	require.EqualValues(t, 1, second.SuccessCount)
	require.InDelta(t, 1.0, *second.AvailabilityRate, 0.000001)
	require.Equal(t, routing.GroupAvailabilityProbeStatusSuccess, second.LastStatus)
	require.True(t, time.Date(2053, 11, 23, 11, 0, 0, 0, time.UTC).Equal(*second.LastCheckedAt))

	empty := got[3]
	require.Zero(t, empty.TotalCount)
	require.Zero(t, empty.SuccessCount)
	require.Nil(t, empty.AvailabilityRate)
	require.Empty(t, empty.LastStatus)
	require.Nil(t, empty.LastCheckedAt)
	require.Len(t, empty.Days, 48)
	require.NoError(t, mock.ExpectationsWereMet())
}

// TestGroupTrafficAvailabilityLatestFailure returns a failed latest observation for one group.
// It checks the summary reports the failed status while window totals still count the success.
func TestGroupTrafficAvailabilityLatestFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	now := time.Date(2053, 11, 23, 12, 0, 0, 0, time.UTC)
	start := time.Date(2053, 11, 22, 12, 0, 0, 0, time.UTC)
	ids := []int64{1}
	mock.ExpectQuery("bucket_index").WithArgs(pq.Array(ids), start, now, 30).WillReturnRows(
		sqlmock.NewRows([]string{"group_id", "bucket_index", "success_count", "total_count"}).
			AddRow(1, 46, 1, 2),
	)
	mock.ExpectQuery("DISTINCT ON").WithArgs(pq.Array(ids), start, now).WillReturnRows(
		sqlmock.NewRows([]string{"group_id", "created_at", "success"}).
			AddRow(1, time.Date(2053, 11, 23, 11, 5, 0, 0, time.UTC), false),
	)
	got, err := NewGroupTrafficAvailabilityStore(db).GetSummaryByGroupIDs(t.Context(), ids, 1, 30, "UTC", now)
	require.NoError(t, err)
	require.Equal(t, routing.GroupAvailabilityProbeStatusFailed, got[1].LastStatus)
	require.True(t, time.Date(2053, 11, 23, 11, 5, 0, 0, time.UTC).Equal(*got[1].LastCheckedAt))
	require.EqualValues(t, 2, got[1].TotalCount)
	require.EqualValues(t, 1, got[1].SuccessCount)
	require.NoError(t, mock.ExpectationsWereMet())
}

// TestGroupTrafficAvailabilityNormalizesWindow passes nonpositive window settings and checks the
// summary query uses the one-day, thirty-minute default window instead of an empty range.
func TestGroupTrafficAvailabilityNormalizesWindow(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	now := time.Date(2053, 11, 23, 12, 0, 0, 0, time.UTC)
	start := time.Date(2053, 11, 22, 12, 0, 0, 0, time.UTC)
	ids := []int64{1}
	mock.ExpectQuery("bucket_index").WithArgs(pq.Array(ids), start, now, 30).WillReturnRows(
		sqlmock.NewRows([]string{"group_id", "bucket_index", "success_count", "total_count"}),
	)
	mock.ExpectQuery("DISTINCT ON").WithArgs(pq.Array(ids), start, now).WillReturnRows(
		sqlmock.NewRows([]string{"group_id", "created_at", "success"}),
	)
	got, err := NewGroupTrafficAvailabilityStore(db).GetSummaryByGroupIDs(t.Context(), ids, 0, 0, "UTC", now)
	require.NoError(t, err)
	require.Equal(t, 1, got[1].WindowDays)
	require.Equal(t, 30, got[1].BucketMinutes)
	require.Len(t, got[1].Days, 48)
	require.NoError(t, mock.ExpectationsWereMet())
}

// TestGroupTrafficAvailabilityEmptyInput returns an empty map without queries when storage is nil,
// the store is nil, or no groups are requested. It protects callers from nil dereferences on
// disabled or unconfigured summary reads.
func TestGroupTrafficAvailabilityEmptyInput(t *testing.T) {
	got, err := NewGroupTrafficAvailabilityStore(nil).GetSummaryByGroupIDs(t.Context(), []int64{1}, 1, 30, "UTC", time.Now())
	require.NoError(t, err)
	require.Empty(t, got)

	var store *GroupTrafficAvailabilityStore
	got, err = store.GetSummaryByGroupIDs(t.Context(), []int64{1}, 1, 30, "UTC", time.Now())
	require.NoError(t, err)
	require.Empty(t, got)

	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	got, err = NewGroupTrafficAvailabilityStore(db).GetSummaryByGroupIDs(t.Context(), nil, 1, 30, "UTC", time.Now())
	require.NoError(t, err)
	require.Empty(t, got)
	require.NoError(t, mock.ExpectationsWereMet())
}

// TestGroupTrafficAvailabilityQueryErrors injects a failure in each summary read and checks the
// error propagates without a partial result. It keeps a failed observation read from presenting
// stale or empty availability as a measured outcome.
func TestGroupTrafficAvailabilityQueryErrors(t *testing.T) {
	failure := errors.New("database unavailable")

	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	mock.ExpectQuery("bucket_index").WillReturnError(failure)
	_, err = NewGroupTrafficAvailabilityStore(db).GetSummaryByGroupIDs(t.Context(), []int64{1}, 1, 30, "UTC", time.Now())
	require.ErrorIs(t, err, failure)
	require.NoError(t, mock.ExpectationsWereMet())

	db, mock, err = sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	mock.ExpectQuery("bucket_index").WillReturnRows(
		sqlmock.NewRows([]string{"group_id", "bucket_index", "success_count", "total_count"}),
	)
	mock.ExpectQuery("DISTINCT ON").WillReturnError(failure)
	_, err = NewGroupTrafficAvailabilityStore(db).GetSummaryByGroupIDs(t.Context(), []int64{1}, 1, 30, "UTC", time.Now())
	require.ErrorIs(t, err, failure)
	require.NoError(t, mock.ExpectationsWereMet())
}
