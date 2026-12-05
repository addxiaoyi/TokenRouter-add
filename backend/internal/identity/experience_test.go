package identity_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/identity"
)

// experience_test.go checks the account reward calculation independently of
// PostgreSQL and plugin responses. Completed dates and successful invitation
// counts remain separate inputs, allowing these cases to protect weighted
// invitation rewards, cumulative thresholds, and interrupted check-in progress.

// experienceRepo supplies stored counters for account experience service cases.
type experienceRepo struct {
	identity.UserRepository                           // unused account persistence operations
	totals                  identity.ExperienceTotals // stored experience source observations
}

// GetExperienceTotals supplies the configured observations for account progress calculation.
func (r *experienceRepo) GetExperienceTotals(context.Context, int64, string) (*identity.ExperienceTotals, error) {
	return &r.totals, nil
}

// TestGetExperienceRewards covers invitations combined with completed check-in dates.
// Invitation counts stay unweighted while XP and Free-group eligibility follow cumulative thresholds.
func TestGetExperienceRewards(t *testing.T) {
	cases := []struct {
		name        string // scenario displayed by subtest
		checkins    int64  // completed unique calendar dates
		invitations int64  // successfully bound invited friends
		points      int64  // expected cumulative experience points
		level       int64  // expected completed account level
		progress    int64  // expected points within current level
	}{
		{name: "new account"},
		{name: "one friend", invitations: 1, points: 5, progress: 5},
		{name: "one check-in", checkins: 1, points: 1, progress: 1},
		{name: "combined first level", checkins: 2, invitations: 1, points: 7, level: 1},
		{name: "two friends", invitations: 2, points: 10, level: 1, progress: 3},
		{name: "second level", checkins: 1, invitations: 4, points: 21, level: 2},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			repo := &experienceRepo{totals: identity.ExperienceTotals{
				CheckinExp:  scenario.checkins,
				InviteCount: scenario.invitations,
			}}
			service := identity.NewUserService(repo, nil, nil, nil, nil)
			progress, err := service.GetExperience(context.Background(), 1001)
			require.NoError(t, err)
			require.Equal(t, scenario.points, progress.Exp)
			require.Equal(t, scenario.checkins, progress.CheckinExp)
			require.Equal(t, scenario.invitations, progress.InviteCount)
			require.Equal(t, scenario.invitations*5, progress.InviteExp)
			require.Equal(t, scenario.level, progress.Level)
			require.Equal(t, scenario.progress, progress.LevelExp)
			require.Equal(t, scenario.level >= 1, progress.FreeUnlocked)
		})
	}
}
