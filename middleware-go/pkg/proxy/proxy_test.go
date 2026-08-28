package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/koncrete/ai-gateway/pkg/ratelimit"
	"github.com/koncrete/ai-gateway/pkg/telemetry"
	"github.com/koncrete/ai-gateway/pkg/tokenizer"
)

func TestProxyHandler_MockFlows(t *testing.T) {
	reg := prometheus.NewRegistry()
	metrics := telemetry.InitMetrics(reg)
	limiter := ratelimit.NewMemoryRateLimiter()

	handler := NewProxyHandler(Config{
		MockMode:     true,
		DefaultModel: "nvidia/nemotron-3.5-lightning:free",
	}, limiter, metrics)

	// Unauthorized when missing API key
	{
		reqBody := `{"model":"nvidia/nemotron-3.5-lightning:free","messages":[{"role":"user","content":"hello"}]}`
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(reqBody))
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("Expected 401 Unauthorized, got %d", w.Code)
		}
	}

	// Successful mock response with PII redaction
	{
		reqPayload := tokenizer.CompletionRequest{
			Model: "nvidia/nemotron-3.5-lightning:free",
			Messages: []tokenizer.ChatMessage{
				{Role: "user", Content: "Hello my email is alice@company.org and phone is 555-123-4567"},
			},
		}
		body, _ := json.Marshal(reqPayload)
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBuffer(body))
		req.Header.Set("Authorization", "Bearer koc_test_key_abc")
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200 OK, got %d: %s", w.Code, w.Body.String())
		}

		var res struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("Failed to parse JSON response: %v", err)
		}

		if len(res.Choices) == 0 || res.Choices[0].Message.Content == "" {
			t.Fatalf("Expected non-empty choice content, got %+v", res)
		}
		if res.Usage.TotalTokens <= 0 {
			t.Fatalf("Expected positive total tokens, got %d", res.Usage.TotalTokens)
		}
	}

	// PII blocking policy (Nigerian NIN)
	{
		reqPayload := tokenizer.CompletionRequest{
			Model: "nvidia/nemotron-3.5-lightning:free",
			Messages: []tokenizer.ChatMessage{
				{Role: "user", Content: "My Nigerian NIN is 58493021948"},
			},
		}
		body, _ := json.Marshal(reqPayload)
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBuffer(body))
		req.Header.Set("Authorization", "Bearer koc_test_key_abc")
		req.Header.Set("X-PII-Policy", "BLOCK")
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("Expected 422 Unprocessable Entity on PII block, got %d: %s", w.Code, w.Body.String())
		}
	}
}
