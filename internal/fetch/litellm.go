package fetch

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jelloeater-agent/modelhub/internal/model"
)

// LiteLLMModel maps a single entry in LiteLLM's model_prices_and_context_window.json.
type LiteLLMModel struct {
	Provider      string  `json:"litellm_provider"`
	Mode          string  `json:"mode"`
	InputCost     float64 `json:"input_cost_per_token"`
	OutputCost    float64 `json:"output_cost_per_token"`
	CacheReadCost float64 `json:"cache_read_input_token_cost"`
	MaxInput      float64 `json:"max_input_tokens"`
	MaxOutput     float64 `json:"max_output_tokens"`
	MaxTokens     float64 `json:"max_tokens"`

	SupportsVision          bool `json:"supports_vision"`
	SupportsFunctionCalling bool `json:"supports_function_calling"`
	SupportsPromptCaching   bool `json:"supports_prompt_caching"`
	SupportsReasoning       bool `json:"supports_reasoning"`
	SupportsResponseSchema  bool `json:"supports_response_schema"`
}

// FetchLiteLLM fetches and parses the LiteLLM model pricing JSON that powers
// models.litellm.ai. If url is empty it's skipped (graceful degradation).
func FetchLiteLLM(url string) ([]model.Model, error) {
	if url == "" {
		return nil, nil
	}

	raw := make(map[string]json.RawMessage)
	if err := FetchJSON(url, "", &raw); err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var result []model.Model

	for key, msg := range raw {
		// Skip documentation / special entries (sample_spec holds string
		// placeholder values that would fail to unmarshal)
		if key == "sample_spec" || key == "fallback_generalizations" {
			continue
		}
		// Skip resolution-prefixed image entries like 1024-x-1024/50-steps/...
		if hasResolutionSegment(key) {
			continue
		}

		var entry LiteLLMModel
		if err := json.Unmarshal(msg, &entry); err != nil {
			return nil, fmt.Errorf("litellm %s: decode: %w", key, err)
		}
		if entry.Mode == "" {
			continue
		}

		provider := entry.Provider
		if provider == "" {
			provider = inferProviderFromKey(key)
		}

		// Keys without a slash are bedrock-style and get a provider prefix.
		id := key
		if !stringsContainsRune(key, '/') {
			id = provider + "/" + key
		}
		if seen[id] {
			continue
		}
		seen[id] = true

		name := key
		if idx := strings.LastIndex(key, "/"); idx >= 0 {
			name = key[idx+1:]
		}

		m := model.Model{
			ID:                       id,
			Name:                     name,
			Provider:                 provider,
			Mode:                     entry.Mode,
			InputPricePer1M:          entry.InputCost * 1_000_000,
			OutputPricePer1M:         entry.OutputCost * 1_000_000,
			CacheReadPrice:           entry.CacheReadCost * 1_000_000,
			SupportsVision:           entry.SupportsVision,
			SupportsFunctionCalling:  entry.SupportsFunctionCalling,
			SupportsPromptCaching:    entry.SupportsPromptCaching,
			SupportsReasoning:        entry.SupportsReasoning,
			SupportsStructuredOutput: entry.SupportsResponseSchema,
			Sources:                  []string{"litellm"},
		}
		if entry.MaxInput > 0 {
			m.ContextWindow = int(entry.MaxInput)
		} else {
			m.ContextWindow = int(entry.MaxTokens)
		}
		if entry.MaxOutput > 0 {
			m.MaxOutput = int(entry.MaxOutput)
		} else if entry.MaxTokens > 0 && entry.Mode == "chat" {
			m.MaxOutput = int(entry.MaxTokens)
		}
		result = append(result, m)
	}
	return result, nil
}

// hasResolutionSegment reports whether any path segment looks like an image
// size (e.g. 1024-x-1024), which marks dimension-specific variants to skip.
func hasResolutionSegment(key string) bool {
	for _, part := range strings.Split(key, "/") {
		if isResolution(part) {
			return true
		}
	}
	return false
}

// ponytail: Costs are only mapped for per-token fields (input/output/cache read).
// Per-image, per-pixel, per-character, and per-second pricing aren't representable
// in the unified Model struct. Upgrade path: extend Model with a per-unit cost field.
