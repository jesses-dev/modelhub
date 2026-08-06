package fetch

import (
	"strings"

	"github.com/jelloeater-agent/modelhub/internal/model"
)

// BenchLMResponse is the top-level leaderboard response from benchlm.ai.
type BenchLMResponse struct {
	LastUpdated string         `json:"lastUpdated"`
	Mode        string         `json:"mode"`
	Models      []BenchLMModel `json:"models"`
}

// BenchLMModel is a single leaderboard entry.
type BenchLMModel struct {
	Rank           int             `json:"rank"`
	Model          string          `json:"model"`
	Creator        string          `json:"creator"`
	SourceType     string          `json:"sourceType"` // Proprietary | Open Weight | Pending
	OverallScore   float64         `json:"overallScore"`
	CategoryScores BenchLMCategory `json:"categoryScores"`
	InputPrice     float64         `json:"inputPrice"`  // $ per 1M input tokens
	OutputPrice    float64         `json:"outputPrice"` // $ per 1M output tokens
	EvidenceStatus string          `json:"evidenceStatus"`
}

// BenchLMCategory holds the per-category benchmark scores. Missing scores are
// null in the API and decode to 0 (treated as unset by the merge).
type BenchLMCategory struct {
	Agentic              float64 `json:"agentic"`
	Coding               float64 `json:"coding"`
	Reasoning            float64 `json:"reasoning"`
	MultimodalGrounded   float64 `json:"multimodalGrounded"`
	Knowledge            float64 `json:"knowledge"`
	Multilingual         float64 `json:"multilingual"`
	InstructionFollowing float64 `json:"instructionFollowing"`
	Math                 float64 `json:"math"`
}

// benchLMCreatorSlugs maps leaderboard creator names to the provider slugs
// used by catalog sources (OpenRouter, models.dev) so IDs merge cleanly.
var benchLMCreatorSlugs = map[string]string{
	"Anthropic":             "anthropic",
	"OpenAI":                "openai",
	"Moonshot AI":           "moonshotai",
	"Meta":                  "meta",
	"xAI":                   "x-ai",
	"Google":                "google",
	"Alibaba":               "qwen",
	"Xiaomi":                "xiaomi",
	"MiniMax":               "minimax",
	"Tencent":               "tencent",
	"Z.AI":                  "z-ai",
	"Thinking Machines Lab": "thinkingmachines",
	"DeepSeek":              "deepseek",
}

// FetchBenchLM fetches and parses the BenchLM leaderboard. If url is empty
// it's skipped (graceful degradation).
func FetchBenchLM(url string) ([]model.Model, error) {
	if url == "" {
		return nil, nil
	}

	var resp BenchLMResponse
	if err := FetchJSON(url, "", &resp); err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var result []model.Model

	for _, entry := range resp.Models {
		if entry.Model == "" {
			continue
		}
		provider := entry.Creator
		if provider == "" {
			provider = "unknown"
		}
		providerSlug := benchLMCreatorSlugs[provider]
		if providerSlug == "" {
			providerSlug = slugifyName(provider)
			if providerSlug == "" {
				providerSlug = "unknown"
			}
		}

		id := providerSlug + "/" + slugifyName(entry.Model)
		if seen[id] {
			continue
		}
		seen[id] = true

		result = append(result, model.Model{
			ID:                id,
			Name:              entry.Model,
			Provider:          provider,
			Mode:              "chat",
			InputPricePer1M:   entry.InputPrice,
			OutputPricePer1M:  entry.OutputPrice,
			OpenWeights:       entry.SourceType == "Open Weight",
			LeaderboardRank:   entry.Rank,
			BenchAlignScore:   entry.OverallScore,
			AgenticScore:      entry.CategoryScores.Agentic,
			CodingBenchScore:  entry.CategoryScores.Coding,
			ReasoningScore:    entry.CategoryScores.Reasoning,
			MultimodalScore:   entry.CategoryScores.MultimodalGrounded,
			KnowledgeScore:    entry.CategoryScores.Knowledge,
			MultilingualScore: entry.CategoryScores.Multilingual,
			InstructionScore:  entry.CategoryScores.InstructionFollowing,
			MathBenchScore:    entry.CategoryScores.Math,
			Sources:           []string{"benchlm"},
		})
	}
	return result, nil
}

// slugifyName turns a human model name into a stable ID slug, keeping dots
// and hyphens (e.g. "GPT-5.6 Sol" -> "gpt-5.6-sol") so catalog IDs match.
func slugifyName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastSep := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == ':':
			b.WriteRune(r)
			lastSep = false
		default:
			// spaces and punctuation become a single separator
			if !lastSep {
				b.WriteByte('-')
				lastSep = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// ponytail: benchlm creator->slug is a hardcoded best-effort map for matching.
// New leaders appear on the roster; unknown creators fall back to a slugified
// name. Upgrade path: fetch the creator roster endpoint and build the map live.
