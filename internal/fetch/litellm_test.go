package fetch

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jelloeater-agent/modelhub/internal/model"
)

// ── LiteLLM ──

func TestFetchLiteLLM(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data := map[string]LiteLLMModel{
			"openai/gpt-4o": {
				Provider:                "openai",
				Mode:                    "chat",
				InputCost:               0.0000025,
				OutputCost:              0.00001,
				CacheReadCost:           0.00000125,
				MaxInput:                128000,
				MaxOutput:               16384,
				SupportsVision:          true,
				SupportsFunctionCalling: true,
				SupportsPromptCaching:   true,
				SupportsReasoning:       true,
				SupportsResponseSchema:  true,
			},
			"anthropic/claude-3-5-sonnet-20241022": {
				Provider:   "anthropic",
				Mode:       "chat",
				InputCost:  0.000003,
				OutputCost: 0.000015,
				MaxTokens:  200000,
			},
			// Resolution-prefixed entry should be skipped
			"1024-x-1024/dall-e-2": {
				Provider: "openai",
				Mode:     "image_generation",
			},
			// Documentation / special entries should be skipped
			"sample_spec":              {Mode: "chat"},
			"fallback_generalizations": {Mode: "chat"},
			// No-slash bedrock key gets a provider prefix
			"amazon.nova-lite-v1:0": {
				Provider:  "bedrock",
				Mode:      "chat",
				InputCost: 0.00000035,
				MaxTokens: 128000,
			},
		}
		json.NewEncoder(w).Encode(data)
	}))
	defer ts.Close()

	models, err := FetchLiteLLM(ts.URL)
	if err != nil {
		t.Fatalf("FetchLiteLLM: %v", err)
	}
	if len(models) != 3 {
		t.Fatalf("got %d models, want 3", len(models))
	}

	var gpt4o *model.Model
	for _, m := range models {
		if m.ID == "openai/gpt-4o" {
			gpt4o = &m
			break
		}
	}
	if gpt4o == nil {
		t.Fatal("openai/gpt-4o not found")
	}
	if gpt4o.InputPricePer1M != 2.5 {
		t.Errorf("InputPricePer1M = %f, want 2.5", gpt4o.InputPricePer1M)
	}
	if gpt4o.OutputPricePer1M != 10.0 {
		t.Errorf("OutputPricePer1M = %f, want 10.0", gpt4o.OutputPricePer1M)
	}
	if gpt4o.CacheReadPrice != 1.25 {
		t.Errorf("CacheReadPrice = %f, want 1.25", gpt4o.CacheReadPrice)
	}
	if gpt4o.ContextWindow != 128000 {
		t.Errorf("ContextWindow = %d, want 128000", gpt4o.ContextWindow)
	}
	if gpt4o.MaxOutput != 16384 {
		t.Errorf("MaxOutput = %d, want 16384", gpt4o.MaxOutput)
	}
	if !gpt4o.SupportsVision {
		t.Error("SupportsVision should be true")
	}
	if !gpt4o.SupportsFunctionCalling {
		t.Error("SupportsFunctionCalling should be true")
	}
	if !gpt4o.SupportsPromptCaching {
		t.Error("SupportsPromptCaching should be true")
	}
	if !gpt4o.SupportsReasoning {
		t.Error("SupportsReasoning should be true")
	}
	if !gpt4o.SupportsStructuredOutput {
		t.Error("SupportsStructuredOutput should be true")
	}
	if len(gpt4o.Sources) != 1 || gpt4o.Sources[0] != "litellm" {
		t.Errorf("Sources = %v, want [litellm]", gpt4o.Sources)
	}

	// max_tokens fallback for context/output on chat models
	var claude *model.Model
	for _, m := range models {
		if m.ID == "anthropic/claude-3-5-sonnet-20241022" {
			claude = &m
			break
		}
	}
	if claude == nil {
		t.Fatal("anthropic/claude-3-5-sonnet-20241022 not found")
	}
	if claude.ContextWindow != 200000 {
		t.Errorf("ContextWindow = %d, want 200000 (max_tokens fallback)", claude.ContextWindow)
	}
	if claude.MaxOutput != 200000 {
		t.Errorf("MaxOutput = %d, want 200000 (chat max_tokens fallback)", claude.MaxOutput)
	}

	// No-slash key gets provider prefix
	var nova *model.Model
	for _, m := range models {
		if m.ID == "bedrock/amazon.nova-lite-v1:0" {
			nova = &m
			break
		}
	}
	if nova == nil {
		t.Fatal("bedrock/amazon.nova-lite-v1:0 not found")
	}
	if nova.Provider != "bedrock" {
		t.Errorf("Provider = %q, want bedrock", nova.Provider)
	}
	if nova.Name != "amazon.nova-lite-v1:0" {
		t.Errorf("Name = %q, want amazon.nova-lite-v1:0", nova.Name)
	}
}

func TestFetchLiteLLM_EmptyURL(t *testing.T) {
	models, err := FetchLiteLLM("")
	if err != nil {
		t.Fatalf("FetchLiteLLM with empty URL: %v", err)
	}
	if models != nil {
		t.Error("expected nil models when URL is empty")
	}
}

func TestHasResolutionSegment(t *testing.T) {
	if !hasResolutionSegment("1024-x-1024/dall-e-2") {
		t.Error("expected resolution prefix to be detected")
	}
	if !hasResolutionSegment("azure/hd/1024-x-1024/dall-e-3") {
		t.Error("expected resolution segment to be detected anywhere in key")
	}
	if hasResolutionSegment("openai/gpt-4o") {
		t.Error("expected normal key to NOT be resolution")
	}
	if hasResolutionSegment("aiml/flux-pro/v1.1") {
		t.Error("expected 'v1.1' to NOT be resolution")
	}
}
