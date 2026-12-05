package httpapi

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
	"github.com/TokenFlux/TokenRouter/internal/pkg/apperror"
	response "github.com/TokenFlux/TokenRouter/internal/server/httpx"
	"github.com/TokenFlux/TokenRouter/internal/usage"
)

// ranking_snapshot.go projects the bot's account and model leaderboards for
// authenticated website readers. The existing minute-based exporter publishes
// ten leaders alongside a private index of every eligible account's position.
// This endpoint selects the current account through the authenticated subject,
// keeping identifiers and other accounts' indexed positions inside the server.
// Model popularity describes global model activity and has no personal position.
//
// Usage reads compare publication policy with current site settings. A disabled
// ranking or changed metric visibility takes effect before any rows leave the
// server. Failed categories and expired publications return availability errors;
// successful responses retain their collection timestamp, selected calendar
// period, and exact position outside the displayed leaders.

const (
	// Publication limits match the exporter and image renderer's freshness and
	// public row count, while the internal index retains the complete population.
	leaderboardMaxAge = 180 * time.Second
	leaderboardLimit  = 10
)

// leaderboardRow contains one public label, absolute position, and visible counters.
type leaderboardRow struct {
	Label  string `json:"label"`  // Public account/model label.
	Value  string `json:"value"`  // Formatted primary visible counter.
	Detail string `json:"detail"` // Formatted secondary visible counters.
	Rank   int    `json:"rank"`   // Position before public truncation.
}

// leaderboardPolicy records the visibility contract applied before publication formatting.
type leaderboardPolicy struct {
	SortBy          usage.UsageRankingSortBy `json:"sort_by"`           // Configured usage ordering metric.
	ShowActualCost  bool                     `json:"show_actual_cost"`  // Public cost visibility flag.
	ShowRequests    bool                     `json:"show_requests"`     // Public request visibility flag.
	ShowTotalTokens bool                     `json:"show_total_tokens"` // Public token visibility flag.
}

// storedLeaderboard contains public leaders and an account index retained server-side.
type storedLeaderboard struct {
	Title   string                    `json:"title"`   // Published Chinese category title.
	Period  string                    `json:"period"`  // Covered calendar or lifetime label.
	Metric  string                    `json:"metric"`  // Primary visible column heading.
	Note    string                    `json:"note"`    // Published ranking policy explanation.
	Rows    []leaderboardRow          `json:"rows"`    // Public top-ten ranking entries.
	Members map[string]leaderboardRow `json:"members"` // Internal complete account-position index.
	Total   int                       `json:"total"`   // Eligible accounts or models counted.
	Policy  leaderboardPolicy         `json:"policy"`  // Usage visibility at collection time.
	Error   string                    `json:"error"`   // Nonempty source collection failure.
}

// leaderboardSnapshot keeps all categories and periods under one publication timestamp.
type leaderboardSnapshot struct {
	UpdatedAt int64                                   `json:"updated_at"` // Collection time in Unix seconds.
	Boards    map[string]storedLeaderboard            `json:"boards"`     // Lifetime and compatible monthly categories.
	Periods   map[string]map[string]storedLeaderboard `json:"periods"`    // Calendar-period usage and model categories.
}

// leaderboardView exposes leaders and only the authenticated account's exact position.
type leaderboardView struct {
	Title     string           `json:"title"`      // Public category display title.
	Period    string           `json:"period"`     // Explicit covered period description.
	Metric    string           `json:"metric"`     // Primary visible column heading.
	Note      string           `json:"note"`       // Public collection and ordering policy.
	Rows      []leaderboardRow `json:"rows"`       // At most ten public leaders.
	Mine      *leaderboardRow  `json:"mine"`       // Current account position; null when ineligible.
	Total     int              `json:"total"`      // Complete eligible population count.
	UpdatedAt int64            `json:"updated_at"` // Collection time in Unix seconds.
	SortBy    string           `json:"sort_by"`    // Usage metric key; empty for other categories.
}

// Leaderboard serves a selected calendar or lifetime board for the current account.
// The authenticated route supplies identity; query parameters select only category
// and period. Current usage settings remain authoritative over exported visibility.
func (h *UsageHandler) Leaderboard(c *gin.Context) {
	subject, ok := authctx.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	c.Header("Cache-Control", "private, no-store")
	kind := c.DefaultQuery("kind", "xp")
	period := c.DefaultQuery("period", "month")
	switch kind {
	case "usage", "models", "invites", "lottery", "xp":
	default:
		response.BadRequest(c, "Invalid leaderboard category")
		return
	}
	if period != "day" && period != "week" && period != "month" {
		response.BadRequest(c, "Invalid leaderboard period")
		return
	}
	var policy leaderboardPolicy
	if kind == "usage" {
		settings, err := h.settingService.GetUsageRankingSettings(c.Request.Context())
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		if !settings.Enabled {
			response.Forbidden(c, "Usage ranking is currently disabled")
			return
		}
		policy = leaderboardPolicy{
			SortBy:          settings.SortBy,
			ShowActualCost:  settings.ShowActualCost,
			ShowRequests:    settings.ShowRequests,
			ShowTotalTokens: settings.ShowTotalTokens,
		}
	}
	path := os.Getenv("TOKENROUTER_LEADERBOARDS_PATH")
	if path == "" {
		path = "/app/data/leaderboards.json"
	}
	view, err := readLeaderboard(path, kind, period, subject.UserID, time.Now(), policy)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, view)
}

// readLeaderboard selects public rows and the authenticated account from one publication.
// Callers validate selectors and pass current usage policy before reading. The
// private member map is decoded separately from the response, so query parameters
// cannot choose another account and JSON encoding cannot expose the full index.
// Source failures, missing indexes, policy drift, and expired data all reject
// the read. Exact ranks are preserved even when the account lies beyond ten rows.
func readLeaderboard(path, kind, period string, userID int64, now time.Time, policy leaderboardPolicy) (*leaderboardView, error) {
	encoded, err := os.ReadFile(path)
	if err != nil {
		return nil, apperror.ServiceUnavailable("LEADERBOARD_UNAVAILABLE", "Leaderboard is updating")
	}
	var snapshot leaderboardSnapshot
	if err := json.Unmarshal(encoded, &snapshot); err != nil {
		return nil, fmt.Errorf("decode leaderboard publication: %w", err)
	}
	age := now.Sub(time.Unix(snapshot.UpdatedAt, 0))
	if age > leaderboardMaxAge || age < -leaderboardMaxAge {
		return nil, apperror.ServiceUnavailable("LEADERBOARD_UNAVAILABLE", "Leaderboard is updating")
	}
	board, exists := snapshot.Boards[kind]
	if kind == "usage" || kind == "models" {
		board, exists = snapshot.Periods[period][kind]
	}
	if !exists || board.Error != "" || (kind != "models" && board.Members == nil) {
		return nil, apperror.ServiceUnavailable("LEADERBOARD_UNAVAILABLE", "Leaderboard is updating")
	}
	if kind == "usage" && board.Policy != policy {
		return nil, apperror.ServiceUnavailable("LEADERBOARD_UNAVAILABLE", "Leaderboard policy is updating")
	}
	rows := board.Rows
	if len(rows) > leaderboardLimit {
		// Retain the complete index for personal position lookup while enforcing the
		// public limit independently of the exporter, including oversized valid documents.
		rows = rows[:leaderboardLimit]
	}
	if rows == nil {
		rows = []leaderboardRow{}
	}
	view := &leaderboardView{
		Title:     board.Title,
		Period:    board.Period,
		Metric:    board.Metric,
		Note:      board.Note,
		Rows:      rows,
		Total:     board.Total,
		UpdatedAt: snapshot.UpdatedAt,
		SortBy:    string(board.Policy.SortBy),
	}
	if row, found := board.Members[strconv.FormatInt(userID, 10)]; found && kind != "models" {
		view.Mine = &row
	}
	return view, nil
}
