package ratelimit

import (
	"context"
	"testing"
)

func TestMemoryRateLimiter_TPMAndBudget(t *testing.T) {
	ctx := context.Background()
	limiter := NewMemoryRateLimiter()

	policy := Policy{
		MaxTPM:        1000,
		MonthlyBudget: 5000,
	}
	apiKey := "dev_test_key_123"

	res1, err := limiter.CheckAndReserve(ctx, apiKey, 600, policy)
	if err != nil {
		t.Fatalf("Expected reservation 1 to succeed, got %v", err)
	}
	if res1 == nil || res1.EstimatedTokens != 600 {
		t.Fatalf("Expected reservation with 600 tokens, got %v", res1)
	}

	err = limiter.Settle(ctx, res1, 500)
	if err != nil {
		t.Fatalf("Settle failed: %v", err)
	}

	res2, err := limiter.CheckAndReserve(ctx, apiKey, 400, policy)
	if err != nil {
		t.Fatalf("Expected reservation 2 to succeed, got %v", err)
	}

	_, err = limiter.CheckAndReserve(ctx, apiKey, 200, policy)
	if err == nil {
		t.Fatalf("Expected TPM rate limit error, got nil")
	}

	_ = limiter.Settle(ctx, res2, 400)

	// Check remaining monthly budget (5000 - 900 = 4100)
	rem, err := limiter.GetRemainingBudget(ctx, apiKey, policy.MonthlyBudget)
	if err != nil {
		t.Fatalf("GetRemainingBudget failed: %v", err)
	}
	if rem != 4100 {
		t.Errorf("Expected remaining budget 4100, got %d", rem)
	}
}
