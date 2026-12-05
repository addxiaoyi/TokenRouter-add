import { apiClient } from './client'

// leaderboards.ts reads the shared website and bot leaderboard projection for
// signed-in users. The server supplies public leaders and the caller's own exact
// position, while full account indexes and administrator credentials stay behind
// the authenticated endpoint.

// LeaderboardKind identifies the five public categories shared with bot commands.
export type LeaderboardKind = 'usage' | 'models' | 'invites' | 'lottery' | 'xp'
// LeaderboardPeriod selects Shanghai calendar windows for usage and model activity.
export type LeaderboardPeriod = 'day' | 'week' | 'month'

// LeaderboardRow contains an absolute position and already public display counters.
export interface LeaderboardRow {
  label: string // Public account or model label.
  value: string // Formatted primary visible counter.
  detail: string // Formatted secondary visible counters.
  rank: number // Position before top-ten truncation.
}

// LeaderboardReport describes one published category and the signed-in account's position.
export interface LeaderboardReport {
  title: string // Published category display title.
  period: string // Calendar or lifetime reporting label.
  metric: string // Primary visible column heading.
  note: string // Collection and ranking policy explanation.
  rows: LeaderboardRow[] // At most ten public leaders.
  mine: LeaderboardRow | null // Own position; null for absent activity or model popularity.
  total: number // Complete eligible population count.
  updated_at: number // Publication time in Unix seconds.
  sort_by: string // Configured usage metric key.
}

// readLeaderboard retrieves leaders and the caller's own rank for one selection.
// The caller cancels obsolete requests with its AbortSignal. Lifetime categories
// retain their cumulative scope when a calendar period is supplied.
export async function readLeaderboard(
  kind: LeaderboardKind,
  period: LeaderboardPeriod,
  signal: AbortSignal,
): Promise<LeaderboardReport> {
  const { data } = await apiClient.get<LeaderboardReport>('/usage/leaderboards', {
    params: { kind, period },
    signal,
  })
  return data
}
