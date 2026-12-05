package httpapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/usage"
)

// ranking_snapshot_test.go checks authenticated leaderboard projection without
// a database, bot, or filesystem publication worker. Local fixtures distinguish
// complete personal ranks from public leaders and exercise freshness and current
// visibility policy before counters reach the response.

// TestReadLeaderboardKeepsPrivatePositions covers an account outside the public top ten.
// It verifies exact identity selection and confirms the serialized response omits
// the account index and internal identifiers retained in the publication.
func TestReadLeaderboardKeepsPrivatePositions(t *testing.T) {
	now := time.Now()
	rows := make([]leaderboardRow, 12)
	for position := range rows {
		rows[position] = leaderboardRow{Label: "same name", Rank: position + 1}
	}
	board := storedLeaderboard{Rows: rows, Members: map[string]leaderboardRow{
		"42": {Label: "same name", Rank: 121, Value: "7 XP"},
		"99": {Label: "private outside leaders", Rank: 122},
	}, Total: 122}
	publication := leaderboardSnapshot{UpdatedAt: now.Unix(), Boards: map[string]storedLeaderboard{"xp": board}}
	path := filepath.Join(t.TempDir(), "leaderboards.json")
	encoded, err := json.Marshal(publication)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, encoded, 0o600))
	view, err := readLeaderboard(path, "xp", "month", 42, now, leaderboardPolicy{})
	require.NoError(t, err)
	require.Len(t, view.Rows, 10)
	require.Equal(t, 121, view.Mine.Rank)
	require.Equal(t, 122, view.Total)
	response, err := json.Marshal(view)
	require.NoError(t, err)
	require.NotContains(t, string(response), "members")
	require.NotContains(t, string(response), "user_id")
	require.NotContains(t, string(response), "private outside leaders")
	view, err = readLeaderboard(path, "xp", "week", 1000, now, leaderboardPolicy{})
	require.NoError(t, err)
	require.Nil(t, view.Mine)
}

// TestReadLeaderboardChecksPeriodPolicyAndFreshness supplies independent activity periods.
// It verifies selected-period identity and rejects stale, missing, failed, or
// visibility-mismatched publications before reporting counters as current.
func TestReadLeaderboardChecksPeriodPolicyAndFreshness(t *testing.T) {
	now := time.Now()
	policy := leaderboardPolicy{SortBy: usage.UsageRankingSortByRequests, ShowRequests: true}
	board := storedLeaderboard{Period: "today", Policy: policy, Members: map[string]leaderboardRow{}}
	publication := leaderboardSnapshot{UpdatedAt: now.Unix(), Periods: map[string]map[string]storedLeaderboard{
		"day": {"usage": board, "models": {Period: "models today"}},
	}}
	path := filepath.Join(t.TempDir(), "leaderboards.json")
	encoded, err := json.Marshal(publication)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, encoded, 0o600))
	view, err := readLeaderboard(path, "usage", "day", 42, now, policy)
	require.NoError(t, err)
	require.Equal(t, "today", view.Period)
	view, err = readLeaderboard(path, "models", "day", 42, now, leaderboardPolicy{})
	require.NoError(t, err)
	require.Nil(t, view.Mine)
	_, err = readLeaderboard(path, "usage", "week", 42, now, policy)
	require.Error(t, err)
	_, err = readLeaderboard(path, "usage", "day", 42, now.Add(181*time.Second), policy)
	require.Error(t, err)
	_, err = readLeaderboard(path, "usage", "day", 42, now, leaderboardPolicy{})
	require.Error(t, err)
	board.Error = "source unavailable"
	publication.Periods["day"]["usage"] = board
	encoded, err = json.Marshal(publication)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, encoded, 0o600))
	_, err = readLeaderboard(path, "usage", "day", 42, now, policy)
	require.Error(t, err)
}
