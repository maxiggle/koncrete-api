package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"

	"github.com/koncrete/ai-gateway/pkg/proxy"
	"github.com/koncrete/ai-gateway/pkg/ratelimit"
	"github.com/koncrete/ai-gateway/pkg/telemetry"
)

func main() {
	log.Println("🚀 Initializing Koncrete AI Developer Gateway Middleware...")

	port := getEnv("PORT", "8080")
	redisURL := getEnv("REDIS_URL", "redis://localhost:6379/0")
	openRouterKey := getEnv("OPENROUTER_API_KEY", "")
	mockModeStr := getEnv("MOCK_MODE", "false")
	mockMode, _ := strconv.ParseBool(mockModeStr)
	metrics := telemetry.InitMetrics(prometheus.DefaultRegisterer)

	var limiter ratelimit.RateLimiter
	opt, err := redis.ParseURL(redisURL)
	if err == nil {
		rdb := redis.NewClient(opt)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if pingErr := rdb.Ping(ctx).Err(); pingErr != nil {
			log.Printf("⚠️ Redis unreachable at %s, falling back to in-memory rate limiter: %v", redisURL, pingErr)
			limiter = ratelimit.NewMemoryRateLimiter()
		} else {
			log.Printf("✅ Connected to Redis at %s", opt.Addr)
			limiter = ratelimit.NewRedisRateLimiter(rdb)
		}
		cancel()
	} else {
		log.Printf("⚠️ Invalid REDIS_URL, using in-memory rate limiter")
		limiter = ratelimit.NewMemoryRateLimiter()
	}

	proxyCfg := proxy.Config{
		BackendServiceURL: getEnv("BACKEND_SERVICE_URL", ""),
		OpenRouterBaseURL: getEnv("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"),
		OpenRouterAPIKey:  openRouterKey,
		DefaultModel:      getEnv("DEFAULT_MODEL", "nvidia/nemotron-3.5-lightning:free"),
		MockMode:          mockMode,
	}
	proxyHandler := proxy.NewProxyHandler(proxyCfg, limiter, metrics)
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"healthy","service":"koncrete-ai-gateway"}`))
	})
	mux.HandleFunc("/api/v1/budget", func(w http.ResponseWriter, r *http.Request) {
		apiKey := r.Header.Get("Authorization")
		if apiKey == "" {
			http.Error(w, `{"error":"Missing Authorization header"}`, http.StatusUnauthorized)
			return
		}
		rem, err := limiter.GetRemainingBudget(r.Context(), apiKey, 1000000)
		if err != nil {
			http.Error(w, `{"error":"Failed to query budget"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"monthly_budget":   1000000,
			"remaining_tokens": rem,
			"tpm_limit":        60000,
		})
	})

	// LLM Endpoints
	mux.Handle("/v1/chat/completions", proxyHandler)
	mux.Handle("/v1/completions", proxyHandler)
	mux.Handle("/chat/completions", proxyHandler)
	mux.Handle("/completions", proxyHandler)

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 120 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("⚡ AI Gateway Middleware listening on http://0.0.0.0:%s", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	<-stop
	log.Println("🛑 Shutting down AI Gateway...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Printf("Server shutdown error: %v", err)
	}
	log.Println("👋 AI Gateway gracefully stopped")
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
