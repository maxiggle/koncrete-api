package ratelimit

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type Policy struct {
	MaxTPM          int64 
	MonthlyBudget   int64 
	RemainingBudget int64
}

type TokenReservation struct {
	Key             string
	EstimatedTokens int64
	ReservedAt      time.Time
	Active          bool
}

type RateLimiter interface {
	CheckAndReserve(ctx context.Context, apiKey string, estimatedTokens int64, policy Policy) (*TokenReservation, error)
	Settle(ctx context.Context, res *TokenReservation, actualTokens int64) error
	GetRemainingBudget(ctx context.Context, apiKey string, defaultBudget int64) (int64, error)
}

type RedisRateLimiter struct {
	rdb       *redis.Client
	memBackup *MemoryRateLimiter
}

func NewRedisRateLimiter(rdb *redis.Client) *RedisRateLimiter {
	return &RedisRateLimiter{
		rdb:       rdb,
		memBackup: NewMemoryRateLimiter(),
	}
}

func (r *RedisRateLimiter) CheckAndReserve(ctx context.Context, apiKey string, estimatedTokens int64, policy Policy) (*TokenReservation, error) {
	if r.rdb == nil {
		return r.memBackup.CheckAndReserve(ctx, apiKey, estimatedTokens, policy)
	}

	now := time.Now()
	minuteWindow := now.Format("2006-01-02-15-04")
	monthWindow := now.Format("2006-01")

	tpmKey := fmt.Sprintf("ratelimit:tpm:%s:%s", apiKey, minuteWindow)
	budgetKey := fmt.Sprintf("budget:month:%s:%s", apiKey, monthWindow)

	pipe := r.rdb.TxPipeline()
	tpmIncr := pipe.IncrBy(ctx, tpmKey, estimatedTokens)
	pipe.Expire(ctx, tpmKey, 2*time.Minute)

	budgetIncr := pipe.IncrBy(ctx, budgetKey, estimatedTokens)
	pipe.Expire(ctx, budgetKey, 35*24*time.Hour)

	_, err := pipe.Exec(ctx)
	if err != nil {
		return r.memBackup.CheckAndReserve(ctx, apiKey, estimatedTokens, policy)
	}

	if policy.MaxTPM > 0 && tpmIncr.Val() > policy.MaxTPM {
		r.rdb.DecrBy(ctx, tpmKey, estimatedTokens)
		r.rdb.DecrBy(ctx, budgetKey, estimatedTokens)
		return nil, fmt.Errorf("token rate limit exceeded: %d tokens requested, limit is %d TPM (current usage %d)",
			estimatedTokens, policy.MaxTPM, tpmIncr.Val())
	}

	if policy.MonthlyBudget > 0 && budgetIncr.Val() > policy.MonthlyBudget {
		r.rdb.DecrBy(ctx, tpmKey, estimatedTokens)
		r.rdb.DecrBy(ctx, budgetKey, estimatedTokens)
		return nil, fmt.Errorf("token budget exceeded: current monthly consumption %d tokens exceeds budget %d",
			budgetIncr.Val(), policy.MonthlyBudget)
	}

	return &TokenReservation{
		Key:             apiKey,
		EstimatedTokens: estimatedTokens,
		ReservedAt:      now,
		Active:          true,
	}, nil
}

func (r *RedisRateLimiter) Settle(ctx context.Context, res *TokenReservation, actualTokens int64) error {
	if res == nil || !res.Active {
		return nil
	}
	res.Active = false

	if r.rdb == nil {
		return r.memBackup.Settle(ctx, res, actualTokens)
	}

	diff := actualTokens - res.EstimatedTokens
	if diff == 0 {
		return nil
	}

	minuteWindow := res.ReservedAt.Format("2006-01-02-15-04")
	monthWindow := res.ReservedAt.Format("2006-01")

	tpmKey := fmt.Sprintf("ratelimit:tpm:%s:%s", res.Key, minuteWindow)
	budgetKey := fmt.Sprintf("budget:month:%s:%s", res.Key, monthWindow)

	pipe := r.rdb.TxPipeline()
	if diff > 0 {
		pipe.IncrBy(ctx, tpmKey, diff)
		pipe.IncrBy(ctx, budgetKey, diff)
	} else {
		pipe.DecrBy(ctx, tpmKey, -diff)
		pipe.DecrBy(ctx, budgetKey, -diff)
	}
	_, err := pipe.Exec(ctx)
	return err
}

func (r *RedisRateLimiter) GetRemainingBudget(ctx context.Context, apiKey string, defaultBudget int64) (int64, error) {
	if r.rdb == nil {
		return r.memBackup.GetRemainingBudget(ctx, apiKey, defaultBudget)
	}
	monthWindow := time.Now().Format("2006-01")
	budgetKey := fmt.Sprintf("budget:month:%s:%s", apiKey, monthWindow)

	valStr, err := r.rdb.Get(ctx, budgetKey).Result()
	if err == redis.Nil {
		return defaultBudget, nil
	}
	if err != nil {
		return defaultBudget, err
	}
	used, _ := strconv.ParseInt(valStr, 10, 64)
	rem := defaultBudget - used
	if rem < 0 {
		rem = 0
	}
	return rem, nil
}

type MemoryRateLimiter struct {
	mu           sync.Mutex
	minuteTokens map[string]int64
	monthlyUsage map[string]int64
	lastMinute   string
}

func NewMemoryRateLimiter() *MemoryRateLimiter {
	return &MemoryRateLimiter{
		minuteTokens: make(map[string]int64),
		monthlyUsage: make(map[string]int64),
	}
}

func (m *MemoryRateLimiter) CheckAndReserve(ctx context.Context, apiKey string, estimatedTokens int64, policy Policy) (*TokenReservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	curMin := now.Format("2006-01-02-15-04")
	curMonth := now.Format("2006-01")

	if m.lastMinute != curMin {
		m.minuteTokens = make(map[string]int64)
		m.lastMinute = curMin
	}

	keyMin := apiKey + ":" + curMin
	keyMonth := apiKey + ":" + curMonth

	curTpm := m.minuteTokens[keyMin] + estimatedTokens
	if policy.MaxTPM > 0 && curTpm > policy.MaxTPM {
		return nil, fmt.Errorf("token rate limit exceeded: %d TPM limit reached", policy.MaxTPM)
	}

	curMonthUsage := m.monthlyUsage[keyMonth] + estimatedTokens
	if policy.MonthlyBudget > 0 && curMonthUsage > policy.MonthlyBudget {
		return nil, fmt.Errorf("monthly token budget exceeded: %d tokens limit reached", policy.MonthlyBudget)
	}

	m.minuteTokens[keyMin] = curTpm
	m.monthlyUsage[keyMonth] = curMonthUsage

	return &TokenReservation{
		Key:             apiKey,
		EstimatedTokens: estimatedTokens,
		ReservedAt:      now,
		Active:          true,
	}, nil
}

func (m *MemoryRateLimiter) Settle(ctx context.Context, res *TokenReservation, actualTokens int64) error {
	if res == nil || !res.Active {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	diff := actualTokens - res.EstimatedTokens
	curMin := res.ReservedAt.Format("2006-01-02-15-04")
	curMonth := res.ReservedAt.Format("2006-01")

	keyMin := res.Key + ":" + curMin
	keyMonth := res.Key + ":" + curMonth

	m.minuteTokens[keyMin] += diff
	m.monthlyUsage[keyMonth] += diff
	res.Active = false
	return nil
}

func (m *MemoryRateLimiter) GetRemainingBudget(ctx context.Context, apiKey string, defaultBudget int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	curMonth := time.Now().Format("2006-01")
	used := m.monthlyUsage[apiKey+":"+curMonth]
	rem := defaultBudget - used
	if rem < 0 {
		rem = 0
	}
	return rem, nil
}
