package fetch

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jelloeater-agent/modelhub/internal/model"
)

// ── LLMStats ──

func TestFetchLLMStats(t *testing.T) {
	trendUp := 2 // dropped 2 places in 14 days
	trendDown := -3
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]LLMStatsCategory{
			"general": {
				CategoryID: "general",
				Models: []LLMStatsModel{
					{
						ModelID:          "claude-opus-5",
						ModelName:        "Claude Opus 5",
						OrganizationID:   "anthropic",
						OrganizationName: "Anthropic",
						Conservative:     56.54,
						Mu:               61.4,
						Sigma:            1.62,
						Rank:             2,
						RankDelta14D:     &trendUp,
						GamesPlayed:      28,
					},
					{
						ModelID:          "gpt-5.6-sol",
						ModelName:        "GPT-5.6 Sol",
						OrganizationID:   "openai",
						OrganizationName: "OpenAI",
						Conservative:     57.22,
						Mu:               60.2,
						Sigma:            0.99,
						Rank:             1,
						RankDelta14D:     &trendDown,
						GamesPlayed:      28,
					},
					{
						// No 14-day history: trend must decode to 0.
						ModelID:          "qwen3.7-max",
						ModelName:        "Qwen3.7 Max",
						OrganizationID:   "qwen",
						OrganizationName: "Alibaba",
						Conservative:     50.1,
						Mu:               52.0,
						Rank:             30,
						RankDelta14D:     nil,
					},
					{
						// Already qualified ID: org prefix not duplicated.
						ModelID:          "google/gemini-3.6-flash",
						ModelName:        "Gemini 3.6 Flash",
						OrganizationID:   "google",
						OrganizationName: "Google",
						Conservative:     49.0,
						Mu:               51.0,
						Rank:             40,
					},
				},
			},
			"reasoning": {
				CategoryID: "reasoning",
				Models:     []LLMStatsModel{{ModelID: "ignored", OrganizationID: "x", Rank: 1}},
			},
		})
	}))
	defer ts.Close()

	models, err := FetchLLMStats(ts.URL)
	if err != nil {
		t.Fatalf("FetchLLMStats: %v", err)
	}
	if len(models) != 4 {
		t.Fatalf("got %d models, want 4 (only general category)", len(models))
	}

	// ID should merge with the catalog: org/model, lowercase.
	var opus *model.Model
	for _, m := range models {
		if m.ID == "anthropic/claude-opus-5" {
			opus = &m
			break
		}
	}
	if opus == nil {
		t.Fatal("anthropic/claude-opus-5 not found")
	}
	if opus.LLMStatsRank != 2 {
		t.Errorf("LLMStatsRank = %d, want 2", opus.LLMStatsRank)
	}
	if opus.LLMStatsScore != 56.54 {
		t.Errorf("LLMStatsScore = %f, want 56.54", opus.LLMStatsScore)
	}
	if opus.LLMStatsMu != 61.4 {
		t.Errorf("LLMStatsMu = %f, want 61.4", opus.LLMStatsMu)
	}
	if opus.LLMStatsTrend != 2 {
		t.Errorf("LLMStatsTrend = %d, want 2", opus.LLMStatsTrend)
	}
	if opus.Provider != "anthropic" {
		t.Errorf("Provider = %q, want anthropic", opus.Provider)
	}
	if len(opus.Sources) != 1 || opus.Sources[0] != "llmstats" {
		t.Errorf("Sources = %v, want [llmstats]", opus.Sources)
	}

	// Null trend decodes to 0.
	var qwen *model.Model
	for _, m := range models {
		if m.ID == "qwen/qwen3.7-max" {
			qwen = &m
			break
		}
	}
	if qwen == nil {
		t.Fatal("qwen/qwen3.7-max not found")
	}
	if qwen.LLMStatsTrend != 0 {
		t.Errorf("LLMStatsTrend = %d, want 0 for null delta", qwen.LLMStatsTrend)
	}

	// Already-qualified IDs are kept as-is.
	var gem *model.Model
	for _, m := range models {
		if m.ID == "google/gemini-3.6-flash" {
			gem = &m
			break
		}
	}
	if gem == nil {
		t.Fatal("google/gemini-3.6-flash not found")
	}
}

func TestFetchLLMStats_EmptyURL(t *testing.T) {
	models, err := FetchLLMStats("")
	if err != nil {
		t.Fatalf("FetchLLMStats with empty URL: %v", err)
	}
	if models != nil {
		t.Error("expected nil models when URL is empty")
	}
}

func TestFetchLLMStats_NoGeneralCategory(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]LLMStatsCategory{
			"code": {CategoryID: "code", Models: []LLMStatsModel{{ModelID: "x/y", Rank: 1}}},
		})
	}))
	defer ts.Close()

	models, err := FetchLLMStats(ts.URL)
	if err != nil {
		t.Fatalf("FetchLLMStats: %v", err)
	}
	if len(models) != 0 {
		t.Errorf("got %d models, want 0 without a general category", len(models))
	}
}

func TestFetchLLMStats_MissingOrg(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]LLMStatsCategory{
			"general": {CategoryID: "general", Models: []LLMStatsModel{
				{ModelID: "some-model", ModelName: "Some Model", Rank: 7},
			}},
		})
	}))
	defer ts.Close()

	models, err := FetchLLMStats(ts.URL)
	if err != nil {
		t.Fatalf("FetchLLMStats: %v", err)
	}
	if len(models) != 1 {
		t.Fatalf("got %d models, want 1", len(models))
	}
	if models[0].ID != "unknown/some-model" {
		t.Errorf("ID = %q, want unknown/some-model", models[0].ID)
	}
}
