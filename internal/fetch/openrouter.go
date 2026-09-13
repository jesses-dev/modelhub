package fetch

import (
	"strconv"
	"strings"

	"github.com/jelloeater-agent/modelhub/internal/model"
)

// OpenRouterResponse wraps the OpenRouter /api/v1/models response.
type OpenRouterResponse struct {
	Data []OpenRouterModel `json:"data"`
}

// OpenRouterModel is a single model in the OpenRouter catalog.
type OpenRouterModel struct {
	ID                  string                 `json:"id"`
	Name                string                 `json:"name"`
	Description         string                 `json:"description"`
	ContextLength       int                    `json:"context_length"`
	Architecture        OpenRouterArchitecture `json:"architecture"`
	Pricing             OpenRouterPricing      `json:"pricing"`
	TopProvider         OpenRouterTopProvider  `json:"top_provider"`
	SupportedParameters []string               `json:"supported_parameters"`
	Reasoning           map[string]any         `json:"reasoning"` // present for reasoning models
}

// OpenRouterArchitecture describes input/output modalities.
type OpenRouterArchitecture struct {
	Modality         string   `json:"modality"`
	InputModalities  []string `json:"input_modalities"`
	OutputModalities []string `json:"output_modalities"`
}

// OpenRouterPricing holds per-token prices as decimal strings.
type OpenRouterPricing struct {
	Prompt         string `json:"prompt"`
	Completion     string `json:"completion"`
	InputCacheRead string `json:"input_cache_read"`
}

// OpenRouterTopProvider carries the fastest provider's limits.
type OpenRouterTopProvider struct {
	ContextLength       int `json:"context_length"`
	MaxCompletionTokens int `json:"max_completion_tokens"`
}

// FetchOpenRouter fetches and parses the OpenRouter model catalog.
// If url is empty it's skipped (graceful degradation).
func FetchOpenRouter(url string) ([]model.Model, error) {
	if url == "" {
		return nil, nil
	}

	var resp OpenRouterResponse
	if err := FetchJSON(url, "", &resp); err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var result []model.Model

	for _, m := range resp.Data {
		if m.ID == "" || seen[m.ID] {
			continue
		}
		seen[m.ID] = true

		provider := m.ID
		if idx := strings.IndexByte(m.ID, '/'); idx >= 0 {
			provider = m.ID[:idx]
		}
		// "~" prefixes alias IDs (e.g. ~deepseek/...); strip for the provider name.
		provider = strings.TrimPrefix(provider, "~")

		name := m.Name
		if name == "" {
			if idx := strings.LastIndex(m.ID, "/"); idx >= 0 {
				name = m.ID[idx+1:]
			} else {
				name = m.ID
			}
		}

		mode := "chat"
		for _, om := range m.Architecture.OutputModalities {
			switch om {
			case "image":
				mode = "image_generation"
			case "audio":
				mode = "audio"
			}
			if mode != "chat" {
				break
			}
		}

		supportsFC, supportsSO, supportsReasoning := false, false, false
		for _, p := range m.SupportedParameters {
			switch p {
			case "tools":
				supportsFC = true
			case "structured_outputs", "response_format":
				supportsSO = true
			case "reasoning", "reasoning_effort":
				supportsReasoning = true
			}
		}
		if m.Reasoning != nil {
			supportsReasoning = true
		}

		hasVision := false
		for _, im := range m.Architecture.InputModalities {
			if im == "image" || im == "video" || im == "pdf" {
				hasVision = true
				break
			}
		}

		ctx := m.ContextLength
		if ctx == 0 {
			ctx = m.TopProvider.ContextLength
		}

		result = append(result, model.Model{
			ID:                       m.ID,
			Name:                     name,
			Provider:                 provider,
			Mode:                     mode,
			InputPricePer1M:          parseTokenPrice(m.Pricing.Prompt),
			OutputPricePer1M:         parseTokenPrice(m.Pricing.Completion),
			CacheReadPrice:           parseTokenPrice(m.Pricing.InputCacheRead),
			ContextWindow:            ctx,
			MaxOutput:                m.TopProvider.MaxCompletionTokens,
			SupportsVision:           hasVision,
			SupportsFunctionCalling:  supportsFC,
			SupportsStructuredOutput: supportsSO,
			SupportsReasoning:        supportsReasoning,
			Description:              m.Description,
			Sources:                  []string{"openrouter"},
		})
	}
	return result, nil
}

// parseTokenPrice converts an OpenRouter per-token price string (e.g.
// "0.000000083") into $ per 1M tokens. Unparseable, empty, or negative
// (not-available sentinel "-1") values are 0.
func parseTokenPrice(s string) float64 {
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	if v < 0 {
		return 0
	}
	return v * 1_000_000
}

// ponytail: OpenRouter prices are strings, so this parser needs ParseFloat.
// The cache read price covers the "input_cache_read" tier only; OpenRouter also
// exposes write/1h tiers that don't map to the unified Model struct.
