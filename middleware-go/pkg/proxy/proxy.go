package proxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/koncrete/ai-gateway/pkg/pii"
	"github.com/koncrete/ai-gateway/pkg/ratelimit"
	"github.com/koncrete/ai-gateway/pkg/telemetry"
	"github.com/koncrete/ai-gateway/pkg/tokenizer"
)

type Config struct {
	BackendServiceURL string
	OpenRouterBaseURL string
	OpenRouterAPIKey  string
	DefaultModel      string
	MockMode          bool
}

type ProxyHandler struct {
	cfg     Config
	tok     *tokenizer.Tokenizer
	scanner *pii.Scanner
	limiter ratelimit.RateLimiter
	metrics *telemetry.Metrics
	client  *http.Client
}

func NewProxyHandler(
	cfg Config,
	limiter ratelimit.RateLimiter,
	metrics *telemetry.Metrics,
) *ProxyHandler {
	if cfg.BackendServiceURL == "" && cfg.OpenRouterBaseURL == "" {
		cfg.OpenRouterBaseURL = "https://openrouter.ai/api/v1"
	}
	if cfg.DefaultModel == "" {
		cfg.DefaultModel = ""
	}
	return &ProxyHandler{
		cfg:     cfg,
		tok:     tokenizer.GetDefaultTokenizer(),
		scanner: pii.NewScanner(),
		limiter: limiter,
		metrics: metrics,
		client: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

func (p *ProxyHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	startTime := time.Now()
	requestID := r.Header.Get("X-Request-ID")
	if requestID == "" {
		requestID = uuid.New().String()
	}
	w.Header().Set("X-Request-ID", requestID)

	apiKey := extractAPIKey(r)
	if apiKey == "" {
		http.Error(w, `{"error":{"message":"Missing API Key. Provide Authorization: Bearer <key>","type":"authentication_error"}}`, http.StatusUnauthorized)
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, `{"error":{"message":"Failed to read request body","type":"invalid_request_error"}}`, http.StatusBadRequest)
		return
	}
	_ = r.Body.Close()

	var compReq tokenizer.CompletionRequest
	if err := json.Unmarshal(bodyBytes, &compReq); err != nil {
		http.Error(w, `{"error":{"message":"Invalid JSON payload","type":"invalid_request_error"}}`, http.StatusBadRequest)
		return
	}

	if compReq.Model == "" {
		compReq.Model = p.cfg.DefaultModel
	}

	piiAction := pii.ActionRedact
	headerPII := r.Header.Get("X-PII-Policy")
	if headerPII == string(pii.ActionBlock) || headerPII == string(pii.ActionAudit) {
		piiAction = pii.ActionType(headerPII)
	}

	hasPII, piiMatches, modifiedReq, modifiedBytes := p.processPII(&compReq, bodyBytes, piiAction)
	if hasPII {
		for _, m := range piiMatches {
			p.metrics.PIIDetectedTotal.WithLabelValues(string(m.Type), string(piiAction)).Inc()
		}
		if piiAction == pii.ActionBlock {
			p.metrics.RequestsTotal.WithLabelValues(compReq.Model, "422", "free").Inc()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"error": map[string]interface{}{
					"message": "Request contains sensitive Personally Identifiable Information (PII) and was blocked by policy.",
					"type":    "pii_violation_error",
					"details": piiMatches,
				},
			})
			return
		}
		compReq = *modifiedReq
		bodyBytes = modifiedBytes
	}

	estPromptTokens := p.tok.EstimatePromptTokens(&compReq)
	maxTokens := compReq.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 500
	}
	totalEstimated := int64(estPromptTokens + maxTokens)

	policy := ratelimit.Policy{
		MaxTPM:        60000,
		MonthlyBudget: 1000000,
	}

	res, err := p.limiter.CheckAndReserve(r.Context(), apiKey, totalEstimated, policy)
	if err != nil {
		p.metrics.RateLimitExceededTotal.WithLabelValues(apiKey, "quota_exceeded").Inc()
		p.metrics.RequestsTotal.WithLabelValues(compReq.Model, "429", "free").Inc()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"error": map[string]interface{}{
				"message": err.Error(),
				"type":    "rate_limit_error",
				"code":    "token_budget_exceeded",
			},
		})
		return
	}

	var promptTokens, completionTokens int
	var statusCode int

	if p.cfg.MockMode || p.cfg.OpenRouterAPIKey == "" {
		promptTokens, completionTokens, statusCode = p.handleMockResponse(w, r, &compReq)
	} else if compReq.Stream {
		promptTokens, completionTokens, statusCode = p.handleStreamProxy(w, r, bodyBytes, &compReq)
	} else {
		promptTokens, completionTokens, statusCode = p.handleStandardProxy(w, r, bodyBytes, &compReq)
	}

	if promptTokens == 0 {
		promptTokens = estPromptTokens
	}
	actualTotal := int64(promptTokens + completionTokens)

	_ = p.limiter.Settle(r.Context(), res, actualTotal)

	duration := time.Since(startTime)
	statusStr := fmt.Sprintf("%d", statusCode)
	p.metrics.RequestsTotal.WithLabelValues(compReq.Model, statusStr, "free").Inc()
	p.metrics.RequestDurationSeconds.WithLabelValues(compReq.Model, statusStr).Observe(duration.Seconds())
	p.metrics.TokensConsumedTotal.WithLabelValues("prompt", compReq.Model, apiKey).Add(float64(promptTokens))
	p.metrics.TokensConsumedTotal.WithLabelValues("completion", compReq.Model, apiKey).Add(float64(completionTokens))
}

func (p *ProxyHandler) processPII(req *tokenizer.CompletionRequest, originalBytes []byte, action pii.ActionType) (bool, []pii.DetectionMatch, *tokenizer.CompletionRequest, []byte) {
	hasPII := false
	var allMatches []pii.DetectionMatch

	for i := range req.Messages {
		if contentStr, ok := req.Messages[i].Content.(string); ok {
			res := p.scanner.ScanAndProcess(contentStr, action)
			if res.HasPII {
				hasPII = true
				allMatches = append(allMatches, res.Matches...)
				req.Messages[i].Content = res.CleanedText
			}
		}
	}

	if promptStr, ok := req.Prompt.(string); ok {
		res := p.scanner.ScanAndProcess(promptStr, action)
		if res.HasPII {
			hasPII = true
			allMatches = append(allMatches, res.Matches...)
			req.Prompt = res.CleanedText
		}
	}

	if hasPII && action == pii.ActionRedact {
		newBytes, _ := json.Marshal(req)
		return true, allMatches, req, newBytes
	}

	return hasPII, allMatches, req, originalBytes
}

func (p *ProxyHandler) handleStandardProxy(w http.ResponseWriter, r *http.Request, body []byte, req *tokenizer.CompletionRequest) (int, int, int) {
	baseURL := p.cfg.BackendServiceURL
	if baseURL == "" {
		baseURL = p.cfg.OpenRouterBaseURL
	}
	targetURL := baseURL + r.URL.Path
	if !strings.HasPrefix(r.URL.Path, "/v1/") && !strings.HasPrefix(r.URL.Path, "/chat/") && !strings.HasPrefix(r.URL.Path, "/completions") {
		targetURL = baseURL + "/chat/completions"
	}

	outReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":{"message":"%s"}}`, err.Error()), http.StatusInternalServerError)
		return 0, 0, 500
	}

	outReq.Header.Set("Content-Type", "application/json")
	if p.cfg.BackendServiceURL != "" {
		outReq.Header.Set("Authorization", r.Header.Get("Authorization"))
		outReq.Header.Set("X-API-Key", extractAPIKey(r))
	} else {
		outReq.Header.Set("Authorization", "Bearer "+p.cfg.OpenRouterAPIKey)
		outReq.Header.Set("HTTP-Referer", "https://koncrete.ai")
		outReq.Header.Set("X-Title", "Koncrete AI Gateway")
	}

	resp, err := p.client.Do(outReq)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":{"message":"Upstream error: %s"}}`, err.Error()), http.StatusBadGateway)
		return 0, 0, 502
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, `{"error":{"message":"Failed to read upstream response"}}`, http.StatusBadGateway)
		return 0, 0, 502
	}

	for k, vv := range resp.Header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBody)

	var parsed struct {
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	_ = json.Unmarshal(respBody, &parsed)

	return parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens, resp.StatusCode
}

func (p *ProxyHandler) handleStreamProxy(w http.ResponseWriter, r *http.Request, body []byte, req *tokenizer.CompletionRequest) (int, int, int) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return p.handleStandardProxy(w, r, body, req)
	}

	baseURL := p.cfg.BackendServiceURL
	if baseURL == "" {
		baseURL = p.cfg.OpenRouterBaseURL
	}
	targetURL := baseURL + r.URL.Path
	if !strings.HasPrefix(r.URL.Path, "/v1/") && !strings.HasPrefix(r.URL.Path, "/chat/") && !strings.HasPrefix(r.URL.Path, "/completions") {
		targetURL = baseURL + "/chat/completions"
	}

	outReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":{"message":"%s"}}`, err.Error()), http.StatusInternalServerError)
		return 0, 0, 500
	}

	outReq.Header.Set("Content-Type", "application/json")
	if p.cfg.BackendServiceURL != "" {
		outReq.Header.Set("Authorization", r.Header.Get("Authorization"))
		outReq.Header.Set("X-API-Key", extractAPIKey(r))
	} else {
		outReq.Header.Set("Authorization", "Bearer "+p.cfg.OpenRouterAPIKey)
		outReq.Header.Set("HTTP-Referer", "https://koncrete.ai")
		outReq.Header.Set("X-Title", "Koncrete AI Gateway")
	}

	resp, err := p.client.Do(outReq)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":{"message":"Upstream streaming error: %s"}}`, err.Error()), http.StatusBadGateway)
		return 0, 0, 502
	}
	defer resp.Body.Close()

	for k, vv := range resp.Header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(resp.StatusCode)
	flusher.Flush()

	scanner := bufio.NewScanner(resp.Body)
	completionTokens := 0
	var promptTokens int

	for scanner.Scan() {
		line := scanner.Text()
		_, _ = fmt.Fprintf(w, "%s\n", line)
		flusher.Flush()

		if strings.HasPrefix(line, "data: ") && !strings.Contains(line, "[DONE]") {
			completionTokens++ // count stream chunks as tokens
			var chunk struct {
				Usage *struct {
					PromptTokens     int `json:"prompt_tokens"`
					CompletionTokens int `json:"completion_tokens"`
				} `json:"usage,omitempty"`
			}
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &chunk); err == nil && chunk.Usage != nil {
				promptTokens = chunk.Usage.PromptTokens
				completionTokens = chunk.Usage.CompletionTokens
			}
		}
	}

	return promptTokens, completionTokens, resp.StatusCode
}

func (p *ProxyHandler) handleMockResponse(w http.ResponseWriter, r *http.Request, req *tokenizer.CompletionRequest) (int, int, int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	mockAnswer := "Hello! This is a response from the Koncrete AI Gateway simulated mock engine. Your token-aware rate limit and PII sanitization pipeline worked successfully."
	promptTokens := p.tok.EstimatePromptTokens(req)
	compTokens := 28

	resPayload := map[string]interface{}{
		"id":      "chatcmpl-" + uuid.New().String()[:8],
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   req.Model,
		"choices": []map[string]interface{}{
			{
				"index": 0,
				"message": map[string]interface{}{
					"role":    "assistant",
					"content": mockAnswer,
				},
				"finish_reason": "stop",
			},
		},
		"usage": map[string]interface{}{
			"prompt_tokens":     promptTokens,
			"completion_tokens": compTokens,
			"total_tokens":      promptTokens + compTokens,
		},
	}

	_ = json.NewEncoder(w).Encode(resPayload)
	return promptTokens, compTokens, http.StatusOK
}

func extractAPIKey(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	}
	if key := r.Header.Get("X-API-Key"); key != "" {
		return key
	}
	return ""
}
