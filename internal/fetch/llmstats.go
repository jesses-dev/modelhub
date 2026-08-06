package fetch

import (
	"strings"

	"github.com/jelloeater-agent/modelhub/internal/model"
)

// LLMStatsCategory is one category in the llm-stats.com leaderboard index.
// The top-level response is a JSON object keyed by category id
// (e.g. "reasoning", "code", "general"), each value shaped like this.
type LLMStatsCategory struct {
	CategoryID string          `json:"category_id"`
	Models     []LLMStatsModel `json:"models"`
}

// LLMStatsModel is a single TrueSkill leaderboard entry.
type LLMStatsModel struct {
	ModelID          string  `json:"model_id"`
	ModelName        string  `json:"model_name"`
	OrganizationID   string  `json:"organization_id"`
	OrganizationName string  `json:"organization_name"`
	Conservative     float64 `json:"conservative"` // mu - 3*sigma, what ranks models
	Mu               float64 `json:"mu"`
	Sigma            float64 `json:"sigma"`
	Rank             int     `json:"rank"`
	RankDelta14D     *int    `json:"rank_delta_14d"` // null when there is no 14-day history
	GamesPlayed      int     `json:"games_played"`
}

// FetchLLMStats fetches the llm-stats.com overall ("general") leaderboard.
// Model IDs become "org/model" (e.g. "anthropic/claude-opus-5") so they merge
// with the catalog sources. If url is empty it's skipped (graceful
// degradation).
func FetchLLMStats(url string) ([]model.Model, error) {
	if url == "" {
		return nil, nil
	}

	var index map[string]LLMStatsCategory
	if err := FetchJSON(url, "", &index); err != nil {
		return nil, err
	}

	cat, ok := index["general"]
	if !ok {
		// No overall leaderboard in the payload — nothing to add.
		return nil, nil
	}

	seen := make(map[string]bool)
	var result []model.Model
	for _, m := range cat.Models {
		mid := strings.ToLower(strings.TrimSpace(m.ModelID))
		if mid == "" {
			continue
		}
		org := strings.ToLower(strings.TrimSpace(m.OrganizationID))
		if org == "" {
			org = "unknown"
		}
		id := mid
		if !strings.Contains(mid, "/") {
			id = org + "/" + mid
		}
		if seen[id] {
			continue
		}
		seen[id] = true

		trend := 0
		if m.RankDelta14D != nil {
			trend = *m.RankDelta14D
		}

		result = append(result, model.Model{
			ID:            id,
			Name:          m.ModelName,
			Provider:      org,
			LLMStatsRank:  m.Rank,
			LLMStatsScore: m.Conservative,
			LLMStatsMu:    m.Mu,
			LLMStatsTrend: trend,
			Sources:       []string{"llmstats"},
		})
	}
	return result, nil
}
