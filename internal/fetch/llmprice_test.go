package fetch

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jelloeater-agent/modelhub/internal/model"
)

// ── LLMPrice ──

func TestFetchLLMPrice(t *testing.T) {
	tests := []struct {
		name    string
		root    LLMPriceRoot
		wantLen int
		check   func(t *testing.T, models []model.Model)
	}{
		{
			name: "id from providerIds+slug, origin offer pricing, model-level caps",
			root: LLMPriceRoot{Meta: LLMPriceMeta{GeneratedAt: "2026-09-12", Rows: 1},
				Models: []LLMPriceModel{
					{
						Key:         "GPT-5.6 Sol",
						Slug:        "gpt-5-6-sol", // lowercased, spaces/case in "Key" must NOT leak in
						Name:        "OpenAI: GPT-5.6 Sol",
						Family:      "gpt-5.6",
						Context:     128000,
						MaxOutput:   32768,
						OpenWeights: false,
						Reasoning:   true,
						ToolCall:    true,
						Modalities:  []string{"text"},
						ReleaseDate: "2026-08-20",
						ProviderIds: []string{"openai"},
						Offers: []LLMPriceOffer{
							// Origin offer: openai matches providerIds[0].
							{ProviderId: "openai", ModelId: "gpt-5.6-sol", Input: 1.5, Output: 10, CacheRead: 0.75, Free: true, PlanBased: false},
							// Gateway offer must be ignored.
							{ProviderId: "azure", ModelId: "gpt-5.6-sol", Input: 2.0, Output: 12, CacheRead: 1.0, Free: false, PlanBased: true},
						},
					},
				}},
			wantLen: 1,
			check: func(t *testing.T, models []model.Model) {
				m := models[0]
				if m.ID != "openai/gpt-5-6-sol" {
					t.Errorf("ID = %q, want openai/gpt-5-6-sol (slug, not key)", m.ID)
				}
				if m.Provider != "openai" {
					t.Errorf("Provider = %q, want openai", m.Provider)
				}
				if m.Name != "OpenAI: GPT-5.6 Sol" {
					t.Errorf("Name = %q", m.Name)
				}
				// Pricing from the ORIGIN offer only.
				if m.InputPricePer1M != 1.5 || m.OutputPricePer1M != 10 || m.CacheReadPrice != 0.75 {
					t.Errorf("prices = in %f out %f cache %f, want 1.5/10/0.75", m.InputPricePer1M, m.OutputPricePer1M, m.CacheReadPrice)
				}
				if !m.SupportsFreeTier {
					t.Error("SupportsFreeTier should be true from origin offer")
				}
				if m.PlanBased {
					t.Error("PlanBased should be false from origin offer (azure's true ignored)")
				}
				// Capabilities/limits are MODEL level.
				if m.ContextWindow != 128000 || m.MaxOutput != 32768 {
					t.Errorf("limits = ctx %d max %d, want 128000/32768", m.ContextWindow, m.MaxOutput)
				}
				if !m.SupportsReasoning || !m.SupportsFunctionCalling {
					t.Error("Reasoning/ToolCall should map from model flags")
				}
				if m.OpenWeights {
					t.Error("OpenWeights should be false")
				}
				if m.SupportsVision {
					t.Error("SupportsVision should be false for text-only model")
				}
				if m.Family != "gpt-5.6" || m.ReleaseDate != "2026-08-20" {
					t.Errorf("metadata = family %q release %q", m.Family, m.ReleaseDate)
				}
				if m.Mode != "chat" {
					t.Errorf("Mode = %q, want chat", m.Mode)
				}
				if len(m.Sources) != 1 || m.Sources[0] != "llmprice" {
					t.Errorf("Sources = %v, want [llmprice]", m.Sources)
				}
			},
		},
		{
			name: "first origin offer wins among same provider",
			root: LLMPriceRoot{Models: []LLMPriceModel{
				{
					Slug:        "claude-opus-5",
					Name:        "Anthropic: Claude Opus 5",
					ProviderIds: []string{"anthropic"},
					Offers: []LLMPriceOffer{
						{ProviderId: "anthropic", Input: 5.0, Output: 25, Free: false, PlanBased: true},
						{ProviderId: "anthropic", Input: 6.0, Output: 30, Free: false, PlanBased: false},
					},
				},
			}},
			wantLen: 1,
			check: func(t *testing.T, models []model.Model) {
				m := models[0]
				if m.ID != "anthropic/claude-opus-5" {
					t.Errorf("ID = %q", m.ID)
				}
				if m.InputPricePer1M != 5.0 || m.OutputPricePer1M != 25 {
					t.Errorf("prices = in %f out %f, want first origin offer 5/25", m.InputPricePer1M, m.OutputPricePer1M)
				}
				if !m.PlanBased {
					t.Error("PlanBased should be true from first origin offer")
				}
			},
		},
		{
			name: "vision from modalities, reasoning stays model-level",
			root: LLMPriceRoot{Models: []LLMPriceModel{
				{
					Slug:        "gemini-3-6-flash",
					Name:        "Google: Gemini 3.6 Flash",
					Context:     1048576,
					Reasoning:   false, // model-level: must NOT be set by offer flags
					ToolCall:    false,
					Modalities:  []string{"text", "image", "video", "pdf"},
					ProviderIds: []string{"google"},
					Offers: []LLMPriceOffer{
						{ProviderId: "google", Input: 0.1, Output: 0.4, CacheRead: 0.05, Free: false, PlanBased: true},
					},
				},
			}},
			wantLen: 1,
			check: func(t *testing.T, models []model.Model) {
				m := models[0]
				if !m.SupportsVision {
					t.Error("SupportsVision should be true via image/video/pdf modalities")
				}
				if m.SupportsReasoning {
					t.Error("SupportsReasoning should stay false: model-level flag, not offer")
				}
				if m.ContextWindow != 1048576 {
					t.Errorf("ContextWindow = %d, want 1048576 from model level", m.ContextWindow)
				}
				if m.CacheReadPrice != 0.05 {
					t.Errorf("CacheReadPrice = %f, want 0.05", m.CacheReadPrice)
				}
			},
		},
		{
			name: "missing providerIds falls back to unknown",
			root: LLMPriceRoot{Models: []LLMPriceModel{
				{
					Slug: "deepseek-r2",
					Name: "DeepSeek R2",
					Offers: []LLMPriceOffer{
						// No providerIds[0] to match: pricing is NOT picked up.
						{ProviderId: "deepseek", Input: 0.27, Output: 1.1, Free: true, PlanBased: false},
					},
				},
			}},
			wantLen: 1,
			check: func(t *testing.T, models []model.Model) {
				m := models[0]
				if m.ID != "unknown/deepseek-r2" {
					t.Errorf("ID = %q, want unknown/deepseek-r2", m.ID)
				}
				if m.Provider != "unknown" {
					t.Errorf("Provider = %q, want unknown", m.Provider)
				}
				if m.InputPricePer1M != 0 || m.OutputPricePer1M != 0 {
					t.Errorf("prices = in %f out %f, want 0 without an origin offer", m.InputPricePer1M, m.OutputPricePer1M)
				}
				if m.SupportsFreeTier || m.PlanBased {
					t.Error("free/planBased should be false without an origin offer")
				}
			},
		},
		{
			name: "empty slug skipped",
			root: LLMPriceRoot{Models: []LLMPriceModel{
				{Slug: "", Name: "Skipped", ProviderIds: []string{"openai"}},
				{Slug: "  ", Name: "Skipped blank", ProviderIds: []string{"openai"}},
			}},
			wantLen: 0,
		},
		{
			name: "duplicate ids deduped, first wins",
			root: LLMPriceRoot{Models: []LLMPriceModel{
				{Slug: "gpt-5.6-sol", Name: "First", ProviderIds: []string{"openai"},
					Offers: []LLMPriceOffer{{ProviderId: "openai", Input: 1.5, Free: true}}},
				{Slug: "GPT-5.6-Sol", Name: "Second", ProviderIds: []string{"OpenAI"},
					Offers: []LLMPriceOffer{{ProviderId: "OpenAI", Input: 99.0, Free: false}}},
			}},
			wantLen: 1,
			check: func(t *testing.T, models []model.Model) {
				m := models[0]
				if m.Name != "First" {
					t.Errorf("Name = %q, want First (first occurrence wins)", m.Name)
				}
				if m.InputPricePer1M != 1.5 {
					t.Errorf("InputPricePer1M = %f, want 1.5", m.InputPricePer1M)
				}
				if !m.SupportsFreeTier {
					t.Error("SupportsFreeTier should be true from first occurrence")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(tt.root)
			}))
			defer ts.Close()

			models, err := FetchLLMPrice(ts.URL)
			if err != nil {
				t.Fatalf("FetchLLMPrice: %v", err)
			}
			if len(models) != tt.wantLen {
				t.Fatalf("got %d models, want %d", len(models), tt.wantLen)
			}
			if tt.check != nil {
				tt.check(t, models)
			}
		})
	}
}

func TestFetchLLMPrice_EmptyURL(t *testing.T) {
	models, err := FetchLLMPrice("")
	if err != nil {
		t.Fatalf("FetchLLMPrice with empty URL: %v", err)
	}
	if models != nil {
		t.Error("expected nil models when URL is empty")
	}
}
