package fetch

import (
	"strings"

	"github.com/jelloeater-agent/modelhub/internal/model"
)

// LLMPriceRoot is the top-level llmprice.gitlab.io catalog: a daily-refreshed
// catalog derived from models.dev.
type LLMPriceRoot struct {
	Meta   LLMPriceMeta    `json:"meta"`
	Models []LLMPriceModel `json:"models"`
}

// LLMPriceMeta carries catalog metadata (only needed for the root shape).
type LLMPriceMeta struct {
	GeneratedAt string `json:"generated_at"`
	Rows        int    `json:"rows"`
}

// LLMPriceModel is a single model entry. Capabilities and context/output
// limits live at the MODEL level; pricing lives in the offers per provider.
type LLMPriceModel struct {
	Key         string          `json:"key"`
	Slug        string          `json:"slug"`
	Name        string          `json:"name"`
	Family      string          `json:"family"` // nullable -> "" when null
	Context     int             `json:"context"`
	MaxOutput   int             `json:"maxOutput"`
	OpenWeights bool            `json:"openWeights"`
	Reasoning   bool            `json:"reasoning"`
	ToolCall    bool            `json:"toolCall"`
	Modalities  []string        `json:"modalities"`
	ReleaseDate string          `json:"releaseDate"` // nullable -> "" when null
	ProviderIds []string        `json:"providerIds"`
	Offers      []LLMPriceOffer `json:"offers"`
}

// LLMPriceOffer is one provider's pricing for a model. Only input, output,
// cacheRead, free and planBased are mapped; the rest (cacheWrite, tiers,
// region, context, ...) are ignored.
type LLMPriceOffer struct {
	ProviderId string  `json:"providerId"`
	ModelId    string  `json:"modelId"`
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cacheRead"` // null -> 0
	Free       bool    `json:"free"`
	PlanBased  bool    `json:"planBased"`
}

// FetchLLMPrice fetches and parses the llmprice.gitlab.io catalog.json.
// Model IDs become "provider/slug" (e.g. "openai/gpt-5-6-sol") so they merge
// with the catalog sources; the "key" field is NEVER used as the ID because it
// contains spaces/case ("GPT-5.6 Sol"). If url is empty it's skipped (graceful
// degradation).
func FetchLLMPrice(url string) ([]model.Model, error) {
	if url == "" {
		return nil, nil
	}

	var root LLMPriceRoot
	if err := FetchJSON(url, "", &root); err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var result []model.Model
	for _, m := range root.Models {
		slug := strings.ToLower(strings.TrimSpace(m.Slug))
		if slug == "" {
			continue
		}
		provider := ""
		if len(m.ProviderIds) > 0 {
			provider = strings.ToLower(strings.TrimSpace(m.ProviderIds[0]))
		}
		if provider == "" {
			provider = "unknown"
		}
		id := provider + "/" + slug
		if seen[id] {
			continue
		}
		seen[id] = true

		hasVision := false
		for _, mod := range m.Modalities {
			if mod == "image" || mod == "video" || mod == "pdf" {
				hasVision = true
				break
			}
		}

		// Pricing comes only from the ORIGIN offer: the first offer whose
		// providerId matches providerIds[0]. Offers from other providers
		// (gateways, mirrors) are ignored, and no offer is picked when there
		// is no provider to match.
		var in, out, cacheRead float64
		var free, planBased bool
		if len(m.ProviderIds) > 0 {
			for _, o := range m.Offers {
				if o.ProviderId != m.ProviderIds[0] {
					continue
				}
				in, out, cacheRead = o.Input, o.Output, o.CacheRead
				free, planBased = o.Free, o.PlanBased
				break
			}
		}

		result = append(result, model.Model{
			ID:                      id,
			Name:                    m.Name,
			Provider:                provider,
			Mode:                    "chat",
			InputPricePer1M:         in,
			OutputPricePer1M:        out,
			CacheReadPrice:          cacheRead,
			ContextWindow:           m.Context,
			MaxOutput:               m.MaxOutput,
			SupportsVision:          hasVision,
			SupportsFunctionCalling: m.ToolCall,
			SupportsReasoning:       m.Reasoning,
			OpenWeights:             m.OpenWeights,
			SupportsFreeTier:        free,
			PlanBased:               planBased,
			Family:                  m.Family,
			ReleaseDate:             m.ReleaseDate,
			Sources:                 []string{"llmprice"},
		})
	}
	return result, nil
}

// ponytail: Mode is always "chat" for llmprice since it mirrors models.dev's
// router registry. Capabilities/limits are model-level on purpose: offer-level
// context/tiers are ignored.
