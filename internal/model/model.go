// Package model defines the unified data model for all AI model sources.
package model

import (
	"os"
	"path/filepath"
	"time"
)

// xdgPath returns $XDG_<env>/modelhub/<file> if the env var is set,
// otherwise ~/.modelhub/<file>. Always respects XDG when configured.
func xdgPath(env, file string) string {
	if d := os.Getenv("XDG_" + env + "_HOME"); d != "" {
		return filepath.Join(d, "modelhub", file)
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".modelhub", file)
}

// ConfigPath returns the default config path following XDG.
func ConfigPath() string { return xdgPath("CONFIG", "config.json") }

// CachePath returns the default cache path following XDG.
func CachePath() string { return xdgPath("CACHE", "cache.json") }

// Model is the unified representation merging data from all sources.
type Model struct {
	// Identity
	ID       string `json:"id"`       // Normalized unique ID e.g. "openai/gpt-4o"
	Name     string `json:"name"`     // Human-readable name
	Provider string `json:"provider"` // Provider name
	Mode     string `json:"mode"`     // chat, image_generation, embedding, audio, etc.

	// Pricing (per 1M tokens where applicable)
	InputPricePer1M  float64 `json:"input_price_per_1m"`
	OutputPricePer1M float64 `json:"output_price_per_1m"`
	CacheReadPrice   float64 `json:"cache_read_price"`

	// Limits
	ContextWindow int `json:"context_window"`
	MaxOutput     int `json:"max_output"`

	// Capabilities
	SupportsVision           bool `json:"supports_vision"`
	SupportsFunctionCalling  bool `json:"supports_function_calling"`
	SupportsPromptCaching    bool `json:"supports_prompt_caching"`
	SupportsReasoning        bool `json:"supports_reasoning"`
	SupportsStructuredOutput bool `json:"supports_structured_output"`
	OpenWeights              bool `json:"open_weights"`
	SupportsFreeTier         bool `json:"supports_free_tier"` // provider offers a free tier for this model
	PlanBased                bool `json:"plan_based"`         // only available via a paid plan, no pay-as-you-go

	// Performance (Artificial Analysis)
	IntelligenceIndex     float64 `json:"intelligence_index"`
	CodingIndex           float64 `json:"coding_index"`
	MathIndex             float64 `json:"math_index"`
	MedianTokensPerSecond float64 `json:"median_tokens_per_second"`
	MedianTTFTSeconds     float64 `json:"median_ttft_seconds"`

	// Benchmarks (Artificial Analysis)
	MMLUPro       float64 `json:"mmlu_pro"`
	GPQA          float64 `json:"gpqa"`
	LiveCodeBench float64 `json:"live_code_bench"`
	AIME25        float64 `json:"aime_25"`

	// Benchmarks (BenchLM leaderboard)
	LeaderboardRank   int     `json:"leaderboard_rank"`
	BenchAlignScore   float64 `json:"bench_align_score"`
	AgenticScore      float64 `json:"agentic_score"`
	CodingBenchScore  float64 `json:"coding_bench_score"`
	ReasoningScore    float64 `json:"reasoning_score"`
	MultimodalScore   float64 `json:"multimodal_grounded_score"`
	KnowledgeScore    float64 `json:"knowledge_score"`
	MultilingualScore float64 `json:"multilingual_score"`
	InstructionScore  float64 `json:"instruction_following_score"`
	MathBenchScore    float64 `json:"math_bench_score"`

	// Leaderboard (llm-stats.com general index, TrueSkill)
	LLMStatsRank  int     `json:"llmstats_rank"`  // position on the general leaderboard
	LLMStatsScore float64 `json:"llmstats_score"` // conservative TrueSkill (mu - 3*sigma)
	LLMStatsMu    float64 `json:"llmstats_mu"`    // TrueSkill mean rating
	LLMStatsTrend int     `json:"llmstats_trend"` // 14-day rank change (+ = dropped, - = climbed)

	// Metadata
	Family      string `json:"family"`
	ReleaseDate string `json:"release_date"`
	Description string `json:"description"`

	// Source tracking
	Sources []string `json:"sources"` // Which sources contributed data
}

// Cache holds the full app state for persistence.
type Cache struct {
	Models    []Model           `json:"models"`
	FetchedAt map[string]string `json:"fetched_at"` // source -> ISO timestamp
	Version   int               `json:"version"`
}

// Config holds user configuration.
type Config struct {
	AAAPIKey           string `json:"aa_api_key"`
	RefreshIntervalMin int    `json:"refresh_interval_minutes"`
	CachePath          string `json:"cache_path"`
	BifrostURL         string `json:"bifrost_url"`
	LiteLLMURL         string `json:"litellm_url"`
	ModelsDevURL       string `json:"models_dev_url"`
	AAURL              string `json:"aa_url"`
	BenchLMURL         string `json:"benchlm_url"`
	OpenRouterURL      string `json:"openrouter_url"`
	LLMStatsIndexURL   string `json:"llmstats_index_url"`
	LLMPriceURL        string `json:"llmprice_url"`
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		RefreshIntervalMin: 60,
		CachePath:          CachePath(),
		BifrostURL:         "https://getbifrost.ai/datasheet",
		LiteLLMURL:         "https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json",
		ModelsDevURL:       "https://models.dev/api.json",
		AAURL:              "https://artificialanalysis.ai/api/v2/data/llms/models",
		BenchLMURL:         "https://benchlm.ai/api/data/leaderboard?mode=bench-align-v5",
		OpenRouterURL:      "https://openrouter.ai/api/v1/models",
		LLMStatsIndexURL:   "https://api.llm-stats.com/leaderboard/indexes/compact",
		LLMPriceURL:        "https://llmprice.gitlab.io/data/catalog.json",
	}
}

// Stats returns quick statistics about a model collection.
type Stats struct {
	Total      int            `json:"total"`
	BySource   map[string]int `json:"by_source"`
	ByMode     map[string]int `json:"by_mode"`
	ByProvider map[string]int `json:"by_provider"`
	LastUpdate string         `json:"last_update"`
	Version    int            `json:"version"`
}

func ComputeStats(models []Model, fetchedAt map[string]string) Stats {
	s := Stats{
		Total:      len(models),
		BySource:   make(map[string]int),
		ByMode:     make(map[string]int),
		ByProvider: make(map[string]int),
		LastUpdate: fetchedAt["_merged"],
	}
	for _, m := range models {
		for _, src := range m.Sources {
			s.BySource[src]++
		}
		if m.Mode != "" {
			s.ByMode[m.Mode]++
		}
		if m.Provider != "" {
			s.ByProvider[m.Provider]++
		}
	}
	// Compute version as unix timestamp of last update for change detection
	if t, err := time.Parse(time.RFC3339, s.LastUpdate); err == nil {
		s.Version = int(t.Unix())
	}
	return s
}
