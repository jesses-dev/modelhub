package fetch

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jelloeater-agent/modelhub/internal/model"
)

// ── OpenRouter ──

func TestFetchOpenRouter(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := OpenRouterResponse{
			Data: []OpenRouterModel{
				{
					ID:            "meta/muse-spark-1.2",
					Name:          "Meta: Muse Spark 1.2",
					Description:   "reasoning model, 1M context",
					ContextLength: 1048576,
					Architecture: OpenRouterArchitecture{
						InputModalities:  []string{"text", "image", "video", "file", "audio"},
						OutputModalities: []string{"text"},
					},
					Pricing: OpenRouterPricing{
						Prompt:         "0.00000125",
						Completion:     "0.00000425",
						InputCacheRead: "0.00000015",
					},
					TopProvider: OpenRouterTopProvider{MaxCompletionTokens: 64000},
					SupportedParameters: []string{
						"tools", "structured_outputs", "reasoning", "max_tokens",
					},
					Reasoning: map[string]any{"mandatory": true},
				},
				{
					ID:   "google/gemini-3.1-flash-image",
					Name: "Google: Nano Banana 2",
					Architecture: OpenRouterArchitecture{
						InputModalities:  []string{"text", "image"},
						OutputModalities: []string{"image", "text"},
					},
					Pricing: OpenRouterPricing{
						Prompt:     "0.000002",
						Completion: "0.000008",
					},
					SupportedParameters: []string{"max_tokens"},
				},
				{
					// Alias entry: "~" prefix, no pricing fields at all.
					ID:   "~deepseek/deepseek-v4-flash-latest",
					Name: "DeepSeek V4 Flash Latest",
					Architecture: OpenRouterArchitecture{
						InputModalities:  []string{"text"},
						OutputModalities: []string{"text"},
					},
					Pricing:             OpenRouterPricing{},
					SupportedParameters: []string{"tools"},
				},
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()

	models, err := FetchOpenRouter(ts.URL)
	if err != nil {
		t.Fatalf("FetchOpenRouter: %v", err)
	}
	if len(models) != 3 {
		t.Fatalf("got %d models, want 3", len(models))
	}

	var muse *model.Model
	for _, m := range models {
		if m.ID == "meta/muse-spark-1.2" {
			muse = &m
			break
		}
	}
	if muse == nil {
		t.Fatal("meta/muse-spark-1.2 not found")
	}
	if muse.Provider != "meta" {
		t.Errorf("Provider = %q, want meta", muse.Provider)
	}
	if muse.InputPricePer1M != 1.25 {
		t.Errorf("InputPricePer1M = %f, want 1.25", muse.InputPricePer1M)
	}
	if muse.OutputPricePer1M != 4.25 {
		t.Errorf("OutputPricePer1M = %f, want 4.25", muse.OutputPricePer1M)
	}
	if muse.CacheReadPrice != 0.15 {
		t.Errorf("CacheReadPrice = %f, want 0.15", muse.CacheReadPrice)
	}
	if muse.ContextWindow != 1048576 {
		t.Errorf("ContextWindow = %d", muse.ContextWindow)
	}
	if muse.MaxOutput != 64000 {
		t.Errorf("MaxOutput = %d", muse.MaxOutput)
	}
	if !muse.SupportsVision {
		t.Error("SupportsVision should be true")
	}
	if !muse.SupportsFunctionCalling {
		t.Error("SupportsFunctionCalling should be true")
	}
	if !muse.SupportsStructuredOutput {
		t.Error("SupportsStructuredOutput should be true")
	}
	if !muse.SupportsReasoning {
		t.Error("SupportsReasoning should be true (reasoning object + param)")
	}
	if muse.Mode != "chat" {
		t.Errorf("Mode = %q, want chat", muse.Mode)
	}
	if len(muse.Sources) != 1 || muse.Sources[0] != "openrouter" {
		t.Errorf("Sources = %v, want [openrouter]", muse.Sources)
	}

	// Image output model should be image_generation.
	var banana *model.Model
	for _, m := range models {
		if m.ID == "google/gemini-3.1-flash-image" {
			banana = &m
			break
		}
	}
	if banana == nil {
		t.Fatal("google/gemini-3.1-flash-image not found")
	}
	if banana.Mode != "image_generation" {
		t.Errorf("Mode = %q, want image_generation", banana.Mode)
	}
	if banana.SupportsStructuredOutput {
		t.Error("SupportsStructuredOutput should be false")
	}

	// Alias entry: provider stripped, missing pricing is 0, tools -> FC.
	var alias *model.Model
	for _, m := range models {
		if m.ID == "~deepseek/deepseek-v4-flash-latest" {
			alias = &m
			break
		}
	}
	if alias == nil {
		t.Fatal("~deepseek/deepseek-v4-flash-latest not found")
	}
	if alias.Provider != "deepseek" {
		t.Errorf("Provider = %q, want deepseek (tilde stripped)", alias.Provider)
	}
	if alias.InputPricePer1M != 0 {
		t.Errorf("InputPricePer1M = %f, want 0 for empty pricing", alias.InputPricePer1M)
	}
	if !alias.SupportsFunctionCalling {
		t.Error("SupportsFunctionCalling should be true via tools param")
	}
}

func TestFetchOpenRouter_EmptyURL(t *testing.T) {
	models, err := FetchOpenRouter("")
	if err != nil {
		t.Fatalf("FetchOpenRouter with empty URL: %v", err)
	}
	if models != nil {
		t.Error("expected nil models when URL is empty")
	}
}

func TestParseTokenPrice(t *testing.T) {
	tests := []struct {
		in   string
		want float64
	}{
		{"0.00000125", 1.25},
		{"0.000000083", 0.083},
		{"", 0},
		{"not-a-number", 0},
		{"-1", 0},
	}
	for _, tt := range tests {
		if got := parseTokenPrice(tt.in); got != tt.want {
			t.Errorf("parseTokenPrice(%q) = %f, want %f", tt.in, got, tt.want)
		}
	}
}

func TestFetchOpenRouter_DedupesIDs(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(OpenRouterResponse{
			Data: []OpenRouterModel{
				{ID: "openai/gpt-5.4", Architecture: OpenRouterArchitecture{OutputModalities: []string{"text"}}},
				{ID: "openai/gpt-5.4", Architecture: OpenRouterArchitecture{OutputModalities: []string{"text"}}},
			},
		})
	}))
	defer ts.Close()

	models, err := FetchOpenRouter(ts.URL)
	if err != nil {
		t.Fatalf("FetchOpenRouter: %v", err)
	}
	if len(models) != 1 {
		t.Fatalf("got %d models, want 1 (duplicate IDs dropped)", len(models))
	}
}
