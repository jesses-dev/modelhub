package fetch

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jelloeater-agent/modelhub/internal/model"
)

// ── BenchLM ──

func TestFetchBenchLM(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := BenchLMResponse{
			LastUpdated: "2026-08-05",
			Mode:        "bench-align-v5",
			Models: []BenchLMModel{
				{
					Rank:         1,
					Model:        "Claude Opus 5",
					Creator:      "Anthropic",
					SourceType:   "Proprietary",
					OverallScore: 82.59,
					CategoryScores: BenchLMCategory{
						Agentic:            80.65,
						Coding:             77.25,
						Reasoning:          91.3,
						MultimodalGrounded: 88.5,
						Knowledge:          93.5,
					},
					InputPrice:  5,
					OutputPrice: 25,
				},
				{
					Rank:         2,
					Model:        "GPT-5.6 Sol",
					Creator:      "OpenAI",
					SourceType:   "Proprietary",
					OverallScore: 81.48,
					CategoryScores: BenchLMCategory{
						Agentic: 68.02,
						Math:    97.1,
					},
					InputPrice:  5,
					OutputPrice: 30,
				},
				{
					Rank:         3,
					Model:        "Kimi K3",
					Creator:      "Moonshot AI",
					SourceType:   "Open Weight",
					OverallScore: 79.89,
					InputPrice:   3,
					OutputPrice:  15,
				},
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()

	models, err := FetchBenchLM(ts.URL)
	if err != nil {
		t.Fatalf("FetchBenchLM: %v", err)
	}
	if len(models) != 3 {
		t.Fatalf("got %d models, want 3", len(models))
	}

	// Leaderboard ID should merge with the OpenRouter catalog ID.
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
	if opus.LeaderboardRank != 1 {
		t.Errorf("LeaderboardRank = %d, want 1", opus.LeaderboardRank)
	}
	if opus.BenchAlignScore != 82.59 {
		t.Errorf("BenchAlignScore = %f, want 82.59", opus.BenchAlignScore)
	}
	if opus.AgenticScore != 80.65 {
		t.Errorf("AgenticScore = %f, want 80.65", opus.AgenticScore)
	}
	if opus.KnowledgeScore != 93.5 {
		t.Errorf("KnowledgeScore = %f, want 93.5", opus.KnowledgeScore)
	}
	if opus.InputPricePer1M != 5 {
		t.Errorf("InputPricePer1M = %f, want 5", opus.InputPricePer1M)
	}
	if opus.OutputPricePer1M != 25 {
		t.Errorf("OutputPricePer1M = %f, want 25", opus.OutputPricePer1M)
	}
	if opus.OpenWeights {
		t.Error("OpenWeights should be false for Proprietary")
	}
	if len(opus.Sources) != 1 || opus.Sources[0] != "benchlm" {
		t.Errorf("Sources = %v, want [benchlm]", opus.Sources)
	}

	// Creator slug mapping: Moonshot AI -> moonshotai (matches OpenRouter).
	var kimi *model.Model
	for _, m := range models {
		if m.ID == "moonshotai/kimi-k3" {
			kimi = &m
			break
		}
	}
	if kimi == nil {
		t.Fatal("moonshotai/kimi-k3 not found")
	}
	if !kimi.OpenWeights {
		t.Error("OpenWeights should be true for Open Weight sourceType")
	}

	// Missing category scores decode to 0 (unset).
	if kimi.AgenticScore != 0 {
		t.Errorf("AgenticScore = %f, want 0 for missing category", kimi.AgenticScore)
	}
	if kimi.MathBenchScore != 0 {
		t.Errorf("MathBenchScore = %f, want 0 for missing category", kimi.MathBenchScore)
	}
}

func TestFetchBenchLM_EmptyURL(t *testing.T) {
	models, err := FetchBenchLM("")
	if err != nil {
		t.Fatalf("FetchBenchLM with empty URL: %v", err)
	}
	if models != nil {
		t.Error("expected nil models when URL is empty")
	}
}

func TestSlugifyName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"Claude Opus 5", "claude-opus-5"},
		{"GPT-5.6 Sol", "gpt-5.6-sol"},
		{"Claude Opus 4.7 (Adaptive)", "claude-opus-4.7-adaptive"},
		{"MiMo-V2.5-Pro", "mimo-v2.5-pro"},
		{"GLM-5.1", "glm-5.1"},
		{"DeepSeek V4 Pro", "deepseek-v4-pro"},
		{"  Leading & Trailing  ", "leading-trailing"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := slugifyName(tt.in); got != tt.want {
			t.Errorf("slugifyName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestFetchBenchLM_UnknownCreatorFallback(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(BenchLMResponse{
			Models: []BenchLMModel{
				{Rank: 1, Model: "Some Model", Creator: "Acme Labs", OverallScore: 70},
			},
		})
	}))
	defer ts.Close()

	models, err := FetchBenchLM(ts.URL)
	if err != nil {
		t.Fatalf("FetchBenchLM: %v", err)
	}
	if len(models) != 1 {
		t.Fatalf("got %d models", len(models))
	}
	if models[0].ID != "acme-labs/some-model" {
		t.Errorf("ID = %q, want acme-labs/some-model", models[0].ID)
	}
}
