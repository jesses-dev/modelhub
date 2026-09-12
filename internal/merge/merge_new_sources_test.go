package merge

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jelloeater-agent/modelhub/internal/fetch"
	"github.com/jelloeater-agent/modelhub/internal/model"
)

// ── OpenRouter + BenchLM source merging ──

func TestMerge_OpenRouterFillsGaps(t *testing.T) {
	litellm := []model.Model{
		{
			ID:              "openai/gpt-5.6-sol",
			Name:            "gpt-5.6-sol",
			Provider:        "openai",
			Mode:            "chat",
			InputPricePer1M: 2.50,
			Sources:         []string{"litellm"},
		},
	}
	openrouter := []model.Model{
		{
			ID:              "openai/gpt-5.6-sol",
			Name:            "OpenAI: GPT-5.6 Sol",
			Provider:        "openai",
			Mode:            "chat",
			InputPricePer1M: 2.50,
			ContextWindow:   400000,
			MaxOutput:       64000,
			Sources:         []string{"openrouter"},
		},
	}

	merged := Merge(litellm, openrouter)
	if len(merged) != 1 {
		t.Fatalf("expected 1 model, got %d", len(merged))
	}
	m := merged[0]
	if m.ContextWindow != 400000 {
		t.Errorf("ContextWindow = %d, want 400000 (openrouter fills gap)", m.ContextWindow)
	}
	if m.MaxOutput != 64000 {
		t.Errorf("MaxOutput = %d, want 64000", m.MaxOutput)
	}
	// Higher-priority litellm price must be preserved.
	if m.InputPricePer1M != 2.50 {
		t.Errorf("InputPricePer1M = %f, want 2.50", m.InputPricePer1M)
	}
	if len(m.Sources) != 2 {
		t.Errorf("expected 2 sources, got %d: %v", len(m.Sources), m.Sources)
	}
}

func TestMerge_BenchLMLeaderboardFields(t *testing.T) {
	openrouter := []model.Model{
		{
			ID:              "anthropic/claude-opus-5",
			Name:            "Claude Opus 5",
			Provider:        "anthropic",
			Mode:            "chat",
			InputPricePer1M: 5,
			ContextWindow:   200000,
			Sources:         []string{"openrouter"},
		},
	}
	benchlm := []model.Model{
		{
			ID:                "anthropic/claude-opus-5",
			Name:              "Claude Opus 5",
			Provider:          "Anthropic",
			Mode:              "chat",
			InputPricePer1M:   4.5, // lower priority: must NOT override 5
			LeaderboardRank:   3,
			BenchAlignScore:   82.59,
			AgenticScore:      80.65,
			KnowledgeScore:    93.5,
			MathBenchScore:    97.1,
			MultilingualScore: 0, // unset category stays 0
			Sources:           []string{"benchlm"},
		},
	}

	merged := Merge(openrouter, benchlm)
	if len(merged) != 1 {
		t.Fatalf("expected 1 model, got %d", len(merged))
	}
	m := merged[0]
	// Price from higher-priority source wins.
	if m.InputPricePer1M != 5 {
		t.Errorf("InputPricePer1M = %f, want 5 (openrouter wins)", m.InputPricePer1M)
	}
	// Leaderboard fields fill in at lowest priority.
	if m.LeaderboardRank != 3 {
		t.Errorf("LeaderboardRank = %d, want 3", m.LeaderboardRank)
	}
	if m.BenchAlignScore != 82.59 {
		t.Errorf("BenchAlignScore = %f, want 82.59", m.BenchAlignScore)
	}
	if m.AgenticScore != 80.65 {
		t.Errorf("AgenticScore = %f, want 80.65", m.AgenticScore)
	}
	if m.MathBenchScore != 97.1 {
		t.Errorf("MathBenchScore = %f, want 97.1", m.MathBenchScore)
	}
	if len(m.Sources) != 2 {
		t.Errorf("expected 2 sources, got %d: %v", len(m.Sources), m.Sources)
	}
}

func TestMerge_BenchLMHighestPriorityFieldKept(t *testing.T) {
	// When benchlm provides the only copy of a field, it's kept even though it
	// is the lowest-priority source.
	aa := []model.Model{
		{
			ID:                "openai/gpt-5.6-sol",
			Name:              "GPT-5.6 Sol",
			Provider:          "OpenAI",
			IntelligenceIndex: 88,
			Sources:           []string{"aa"},
		},
	}
	benchlm := []model.Model{
		{
			ID:              "openai/gpt-5.6-sol",
			Name:            "GPT-5.6 Sol",
			Provider:        "OpenAI",
			LeaderboardRank: 4,
			BenchAlignScore: 81.48,
			Sources:         []string{"benchlm"},
		},
	}

	merged := Merge(aa, benchlm)
	if len(merged) != 1 {
		t.Fatalf("expected 1 model, got %d", len(merged))
	}
	m := merged[0]
	if m.LeaderboardRank != 4 {
		t.Errorf("LeaderboardRank = %d, want 4", m.LeaderboardRank)
	}
	if m.BenchAlignScore != 81.48 {
		t.Errorf("BenchAlignScore = %f, want 81.48", m.BenchAlignScore)
	}
	if m.IntelligenceIndex != 88 {
		t.Errorf("IntelligenceIndex = %f, want 88 (aa preserved)", m.IntelligenceIndex)
	}
}

func TestMerge_LLMStatsFillsLeaderboard(t *testing.T) {
	// llm-stats is the lowest-priority source: it fills rank/score but must
	// never clobber pricing or capabilities from the catalogs.
	openrouter := []model.Model{
		{
			ID:                "anthropic/claude-opus-5",
			Name:              "Anthropic: Claude Opus 5",
			Provider:          "anthropic",
			Mode:              "chat",
			InputPricePer1M:   5,
			OutputPricePer1M:  25,
			ContextWindow:     1000000,
			SupportsReasoning: true,
			Sources:           []string{"openrouter"},
		},
	}
	llmstats := []model.Model{
		{
			ID:            "anthropic/claude-opus-5",
			Name:          "Claude Opus 5",
			Provider:      "anthropic",
			LLMStatsRank:  2,
			LLMStatsScore: 56.54,
			LLMStatsMu:    61.4,
			LLMStatsTrend: 1,
			Sources:       []string{"llmstats"},
		},
	}

	merged := Merge(openrouter, llmstats)
	if len(merged) != 1 {
		t.Fatalf("expected 1 model, got %d", len(merged))
	}
	m := merged[0]
	if m.LLMStatsRank != 2 {
		t.Errorf("LLMStatsRank = %d, want 2", m.LLMStatsRank)
	}
	if m.LLMStatsScore != 56.54 {
		t.Errorf("LLMStatsScore = %f, want 56.54", m.LLMStatsScore)
	}
	if m.LLMStatsMu != 61.4 {
		t.Errorf("LLMStatsMu = %f, want 61.4", m.LLMStatsMu)
	}
	if m.LLMStatsTrend != 1 {
		t.Errorf("LLMStatsTrend = %d, want 1", m.LLMStatsTrend)
	}
	// Catalog fields untouched by the fill-only source.
	if m.InputPricePer1M != 5 || m.OutputPricePer1M != 25 {
		t.Errorf("prices changed: in=%f out=%f", m.InputPricePer1M, m.OutputPricePer1M)
	}
	if m.ContextWindow != 1000000 || !m.SupportsReasoning {
		t.Error("catalog limits/capabilities changed by llmstats fill")
	}
	if m.Provider != "anthropic" {
		t.Errorf("Provider = %q, want anthropic", m.Provider)
	}
	if len(m.Sources) != 2 {
		t.Errorf("expected 2 sources, got %d: %v", len(m.Sources), m.Sources)
	}
}

func TestMerge_LLMStatsOnlyModelAppears(t *testing.T) {
	// Models only ranked by llm-stats still appear as standalone entries.
	llmstats := []model.Model{
		{
			ID:            "openai/gpt-5.6-sol",
			Name:          "GPT-5.6 Sol",
			Provider:      "openai",
			LLMStatsRank:  1,
			LLMStatsScore: 57.22,
			Sources:       []string{"llmstats"},
		},
	}

	merged := Merge(llmstats)
	if len(merged) != 1 {
		t.Fatalf("expected 1 model, got %d", len(merged))
	}
	m := merged[0]
	if m.ID != "openai/gpt-5.6-sol" {
		t.Errorf("ID = %q", m.ID)
	}
	if m.LLMStatsRank != 1 {
		t.Errorf("LLMStatsRank = %d, want 1", m.LLMStatsRank)
	}
}

func TestMerge_CompareFieldRankFallsBackToLLMStats(t *testing.T) {
	// rank compare uses BenchLM rank when present, otherwise llm-stats rank.
	benchlm := model.Model{ID: "a/one", LeaderboardRank: 3}
	llmstats := model.Model{ID: "b/two", LLMStatsRank: 10}
	unranked := model.Model{ID: "c/three"}

	if got := compareField(benchlm, llmstats, "rank"); got >= 0 {
		t.Errorf("benchlm rank 3 vs llmstats rank 10 should be negative, got %f", got)
	}
	if got := compareField(llmstats, unranked, "rank"); got <= 0 {
		t.Errorf("llmstats rank 10 vs unranked should be positive, got %f", got)
	}
}

func TestMerge_OpenRouterProviderBeatsModelsDevGateway(t *testing.T) {
	// models.dev re-exports models under gateway providers with odd casing;
	// OpenRouter's canonical identity must win since it has higher priority.
	modelsdev := []model.Model{
		{
			ID:              "moonshotai/Kimi-K3",
			Name:            "Kimi K3",
			Provider:        "Pioneer",
			Mode:            "chat",
			InputPricePer1M: 3,
			ContextWindow:   1048576,
			Family:          "kimi-k3",
			ReleaseDate:     "2026-07-16",
			SupportsVision:  true,
			Sources:         []string{"modelsdev"},
		},
	}
	openrouter := []model.Model{
		{
			ID:                "moonshotai/kimi-k3",
			Name:              "MoonshotAI: Kimi K3",
			Provider:          "moonshotai",
			Mode:              "chat",
			InputPricePer1M:   3,
			ContextWindow:     1048576,
			MaxOutput:         1048576,
			SupportsReasoning: true,
			Sources:           []string{"openrouter"},
		},
	}

	merged := Merge(openrouter, modelsdev)
	if len(merged) != 1 {
		t.Fatalf("expected 1 model, got %d", len(merged))
	}
	m := merged[0]
	if m.ID != "moonshotai/kimi-k3" {
		t.Errorf("ID = %q, want openrouter's clean slug", m.ID)
	}
	if m.Provider != "moonshotai" {
		t.Errorf("Provider = %q, want moonshotai (openrouter wins over gateway)", m.Provider)
	}
	// models.dev fills the metadata gaps at lower priority.
	if m.Family != "kimi-k3" {
		t.Errorf("Family = %q, want kimi-k3 from modelsdev", m.Family)
	}
	if m.ReleaseDate != "2026-07-16" {
		t.Errorf("ReleaseDate = %q, want from modelsdev", m.ReleaseDate)
	}
	if !m.SupportsReasoning {
		t.Error("SupportsReasoning should be true from openrouter")
	}
	if !m.SupportsVision {
		t.Error("SupportsVision should be true from modelsdev fill")
	}
	if len(m.Sources) != 2 {
		t.Errorf("expected 2 sources, got %d: %v", len(m.Sources), m.Sources)
	}
}

func TestMerge_CompareFieldRank(t *testing.T) {
	ranked := model.Model{ID: "a/one", LeaderboardRank: 1}
	unranked := model.Model{ID: "b/two"}
	higher := model.Model{ID: "c/three", LeaderboardRank: 10}

	// Generic numeric compare: rank 1 beats rank 10, unranked (0) sorts first.
	if got := compareField(ranked, unranked, "rank"); got <= 0 {
		t.Errorf("ranked vs unranked should be positive (1>0), got %f", got)
	}
	if got := compareField(ranked, higher, "rank"); got >= 0 {
		t.Errorf("rank 1 vs rank 10 should be negative, got %f", got)
	}
	if got := compareField(unranked, ranked, "rank"); got >= 0 {
		t.Errorf("unranked vs ranked should be negative, got %f", got)
	}
}

// ── DoRefresh with all seven sources ──

func TestDoRefresh_AllSevenSources(t *testing.T) {
	bf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]fetch.RawBifrostEntry{})
	}))
	defer bf.Close()
	ll := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]fetch.LiteLLMModel{})
	}))
	defer ll.Close()
	md := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]fetch.ModelsDevProvider{})
	}))
	defer md.Close()
	or := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, fetch.OpenRouterResponse{Data: []fetch.OpenRouterModel{
			{
				ID:                  "openai/gpt-5.6-sol",
				Name:                "OpenAI: GPT-5.6 Sol",
				Architecture:        fetch.OpenRouterArchitecture{InputModalities: []string{"text"}, OutputModalities: []string{"text"}},
				Pricing:             fetch.OpenRouterPricing{Prompt: "0.000005", Completion: "0.00003"},
				SupportedParameters: []string{"tools"},
			},
		}})
	}))
	defer or.Close()
	aa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, fetch.AAResponse{Status: 200, Data: []fetch.AAModel{}})
	}))
	defer aa.Close()
	bl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, fetch.BenchLMResponse{Models: []fetch.BenchLMModel{
			{Rank: 4, Model: "GPT-5.6 Sol", Creator: "OpenAI", OverallScore: 81.48, InputPrice: 5, OutputPrice: 30},
		}})
	}))
	defer bl.Close()
	ls := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]fetch.LLMStatsCategory{
			"general": {CategoryID: "general", Models: []fetch.LLMStatsModel{
				{
					ModelID:        "gpt-5.6-sol",
					ModelName:      "GPT-5.6 Sol",
					OrganizationID: "openai",
					Conservative:   57.22,
					Mu:             60.2,
					Rank:           1,
				},
			}},
		})
	}))
	defer ls.Close()

	cfg := model.Config{
		BifrostURL:       bf.URL,
		LiteLLMURL:       ll.URL,
		ModelsDevURL:     md.URL,
		OpenRouterURL:    or.URL,
		AAURL:            aa.URL,
		AAAPIKey:         "test-key",
		BenchLMURL:       bl.URL,
		LLMStatsIndexURL: ls.URL,
	}

	result := DoRefresh(cfg)

	if len(result.Models) != 1 {
		t.Fatalf("expected 1 merged model, got %d", len(result.Models))
	}
	m := result.Models[0]
	if m.ID != "openai/gpt-5.6-sol" {
		t.Errorf("ID = %q", m.ID)
	}
	if m.LeaderboardRank != 4 {
		t.Errorf("LeaderboardRank = %d, want 4", m.LeaderboardRank)
	}
	if m.BenchAlignScore != 81.48 {
		t.Errorf("BenchAlignScore = %f, want 81.48", m.BenchAlignScore)
	}
	if m.LLMStatsRank != 1 {
		t.Errorf("LLMStatsRank = %d, want 1", m.LLMStatsRank)
	}
	if m.LLMStatsScore != 57.22 {
		t.Errorf("LLMStatsScore = %f, want 57.22", m.LLMStatsScore)
	}
	if !m.SupportsFunctionCalling {
		t.Error("SupportsFunctionCalling should be true from openrouter")
	}
	for _, src := range []string{"openrouter", "benchlm", "llmstats"} {
		if result.FetchedAt[src] == "" {
			t.Errorf("expected fetched_at for %q", src)
		}
	}
	// AA with zero models returns nil (no models to merge, no timestamp).
	if _, ok := result.Errors["aa"]; ok {
		t.Error("AA should not error")
	}
	if len(result.Errors) != 0 {
		t.Errorf("expected no errors, got %v", result.Errors)
	}
}

// ── DoRefresh with all eight sources ──

func TestDoRefresh_AllEightSources(t *testing.T) {
	bf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]fetch.RawBifrostEntry{})
	}))
	defer bf.Close()
	ll := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]fetch.LiteLLMModel{})
	}))
	defer ll.Close()
	md := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]fetch.ModelsDevProvider{})
	}))
	defer md.Close()
	or := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, fetch.OpenRouterResponse{Data: []fetch.OpenRouterModel{
			{
				ID:                  "openai/gpt-5.6-sol",
				Name:                "OpenAI: GPT-5.6 Sol",
				Architecture:        fetch.OpenRouterArchitecture{InputModalities: []string{"text"}, OutputModalities: []string{"text"}},
				Pricing:             fetch.OpenRouterPricing{Prompt: "0.000005", Completion: "0.00003"},
				SupportedParameters: []string{"tools"},
			},
		}})
	}))
	defer or.Close()
	aa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, fetch.AAResponse{Status: 200, Data: []fetch.AAModel{}})
	}))
	defer aa.Close()
	bl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, fetch.BenchLMResponse{Models: []fetch.BenchLMModel{
			{Rank: 4, Model: "GPT-5.6 Sol", Creator: "OpenAI", OverallScore: 81.48, InputPrice: 5, OutputPrice: 30},
		}})
	}))
	defer bl.Close()
	ls := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]fetch.LLMStatsCategory{
			"general": {CategoryID: "general", Models: []fetch.LLMStatsModel{
				{
					ModelID:        "gpt-5.6-sol",
					ModelName:      "GPT-5.6 Sol",
					OrganizationID: "openai",
					Conservative:   57.22,
					Mu:             60.2,
					Rank:           1,
				},
			}},
		})
	}))
	defer ls.Close()
	// llmprice: same model, priced lower with a free tier — bottom priority.
	lp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, fetch.LLMPriceRoot{Models: []fetch.LLMPriceModel{
			{
				Slug:        "gpt-5.6-sol",
				Name:        "OpenAI: GPT-5.6 Sol",
				Modalities:  []string{"text", "image"},
				ProviderIds: []string{"openai"},
				Offers: []fetch.LLMPriceOffer{
					{ProviderId: "openai", ModelId: "gpt-5.6-sol", Input: 2.5, Output: 10, CacheRead: 1.5, Free: true, PlanBased: true},
				},
			},
		}})
	}))
	defer lp.Close()

	cfg := model.Config{
		BifrostURL:       bf.URL,
		LiteLLMURL:       ll.URL,
		ModelsDevURL:     md.URL,
		OpenRouterURL:    or.URL,
		AAURL:            aa.URL,
		AAAPIKey:         "test-key",
		BenchLMURL:       bl.URL,
		LLMStatsIndexURL: ls.URL,
		LLMPriceURL:      lp.URL,
	}

	result := DoRefresh(cfg)

	if len(result.Models) != 1 {
		t.Fatalf("expected 1 merged model, got %d", len(result.Models))
	}
	m := result.Models[0]
	if m.ID != "openai/gpt-5.6-sol" {
		t.Errorf("ID = %q", m.ID)
	}
	// llmprice fills the new flags (true-only semantics at bottom priority)...
	if !m.SupportsFreeTier {
		t.Error("SupportsFreeTier should be true from llmprice")
	}
	if !m.PlanBased {
		t.Error("PlanBased should be true from llmprice")
	}
	// ...but never overrides higher-priority pricing or capabilities.
	if m.InputPricePer1M != 5 {
		t.Errorf("InputPricePer1M = %f, want 5 (openrouter wins over llmprice)", m.InputPricePer1M)
	}
	if m.OutputPricePer1M != 30 {
		t.Errorf("OutputPricePer1M = %f, want 30 (openrouter wins)", m.OutputPricePer1M)
	}
	if !m.SupportsFunctionCalling {
		t.Error("SupportsFunctionCalling should be true from openrouter")
	}
	// Leaderboard fields still merge from the bottom sources.
	if m.LeaderboardRank != 4 || m.LLMStatsRank != 1 {
		t.Errorf("ranks = benchlm %d llmstats %d, want 4/1", m.LeaderboardRank, m.LLMStatsRank)
	}
	for _, src := range []string{"openrouter", "benchlm", "llmstats", "llmprice"} {
		if result.FetchedAt[src] == "" {
			t.Errorf("expected fetched_at for %q", src)
		}
	}
	if len(result.Errors) != 0 {
		t.Errorf("expected no errors, got %v", result.Errors)
	}
}
