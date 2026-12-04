//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/routing"
	"github.com/TokenFlux/TokenRouter/internal/testutil/postgrescontainer"
)

// group_traffic_availability_integration_test.go checks traffic summary arithmetic against PostgreSQL.
// Fixtures separate user requests from internal probe traffic, sub-400 errors, and token-counting
// errors, and include boundary rows outside the window. A group with no traffic exercises the
// unknown result.

// TestGroupTrafficAvailabilitySummaryIntegration inserts user successes, a client error, and excluded rows for
// three groups. It checks window totals, per-bucket rates, exclusion of non-user observations, and
// latest status with its observation time.
func TestGroupTrafficAvailabilitySummaryIntegration(t *testing.T) {
	db := postgrescontainer.New(t)
	ctx := context.Background()
	var userID, keyID, providerID int64
	groupIDs := make([]int64, 3)
	require.NoError(t, db.QueryRow("INSERT INTO users(email,password_hash) VALUES('traffic-fixture@test.local','fixture') RETURNING id").Scan(&userID))
	require.NoError(t, db.QueryRow("INSERT INTO api_keys(user_id,key,name) VALUES($1,'traffic-fixture-key','traffic') RETURNING id", userID).Scan(&keyID))
	require.NoError(t, db.QueryRow("INSERT INTO providers(name,platform,type) VALUES('traffic-fixture','openai','apikey') RETURNING id").Scan(&providerID))
	for i, name := range []string{"traffic-visible", "traffic-other", "traffic-empty"} {
		require.NoError(t, db.QueryRow("INSERT INTO groups(name) VALUES($1) RETURNING id", name).Scan(&groupIDs[i]))
	}
	// Use whole minutes so PostgreSQL timestamp storage keeps the equality
	// assertions exact.
	now := time.Date(2053, 11, 23, 12, 0, 0, 0, time.UTC)
	for i, row := range []struct {
		group  int64     // stored routing group identity
		at     time.Time // recorded observation time
		source string    // user or internal probe origin
	}{
		{groupIDs[0], now.Add(-60 * time.Minute), "user"},
		{groupIDs[0], now.Add(-58 * time.Minute), "user"},
		{groupIDs[0], now.Add(-25 * time.Minute), "user"},
		{groupIDs[0], now.Add(-50 * time.Minute), "group_probe"},
		{groupIDs[0], now, "user"},
		{groupIDs[0], now.Add(-24*time.Hour - time.Minute), "user"},
		{groupIDs[1], now.Add(-60 * time.Minute), "user"},
	} {
		var actor, key any = userID, keyID
		var system any
		if row.source != "user" {
			// Internal probes have no customer funding identity; valid attribution
			// keeps this exclusion fixture faithful to the production table constraint.
			actor = nil
			key = nil
			system = `{"outcome":"succeeded","usage_state":"complete","cost_state":"known"}`
		}
		_, err := db.ExecContext(ctx, `INSERT INTO usage_logs
			(user_id,billing_user_id,api_key_id,provider_id,group_id,request_id,model,
			input_tokens,cache_creation_tokens,cache_read_tokens,output_tokens,duration_ms,timings,request_source,created_at,system_usage)
			VALUES($1,$1,$2,$3,$4,$5,'traffic-fixture',20,20,60,80,1000,'{}'::jsonb,$6,$7,$8::jsonb)`,
			actor, key, providerID, row.group, "traffic-fixture-"+time.Duration(i).String(), row.source, row.at, system)
		require.NoError(t, err)
	}
	for _, row := range []struct {
		group  int64     // stored routing group identity
		status int       // recorded client status code
		counts bool      // token-counting error exclusion flag
		at     time.Time // recorded observation time
	}{
		{groupIDs[0], 503, false, now.Add(-55 * time.Minute)},
		{groupIDs[0], 200, false, now.Add(-40 * time.Minute)},
		{groupIDs[0], 503, true, now.Add(-35 * time.Minute)},
	} {
		_, err := db.ExecContext(ctx, `INSERT INTO ops_error_logs(group_id,error_phase,error_type,status_code,is_count_tokens,created_at)
			VALUES($1,'request','fixture',$2,$3,$4)`, row.group, row.status, row.counts, row.at)
		require.NoError(t, err)
	}
	got, err := NewGroupTrafficAvailabilityStore(db).GetSummaryByGroupIDs(ctx, groupIDs, 1, 30, "UTC", now)
	require.NoError(t, err)
	require.Len(t, got, 3)

	first := got[groupIDs[0]]
	require.Equal(t, 1, first.WindowDays)
	require.Equal(t, 30, first.BucketMinutes)
	require.Len(t, first.Days, 48)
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
	require.True(t, now.Add(-25*time.Minute).Equal(*first.LastCheckedAt))

	second := got[groupIDs[1]]
	require.EqualValues(t, 1, second.TotalCount)
	require.EqualValues(t, 1, second.SuccessCount)
	require.InDelta(t, 1.0, *second.AvailabilityRate, 0.000001)
	require.Equal(t, routing.GroupAvailabilityProbeStatusSuccess, second.LastStatus)
	require.True(t, now.Add(-60*time.Minute).Equal(*second.LastCheckedAt))

	empty := got[groupIDs[2]]
	require.Zero(t, empty.TotalCount)
	require.Zero(t, empty.SuccessCount)
	require.Nil(t, empty.AvailabilityRate)
	require.Empty(t, empty.LastStatus)
	require.Nil(t, empty.LastCheckedAt)
	require.Len(t, empty.Days, 48)
}
