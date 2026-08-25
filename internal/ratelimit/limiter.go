package ratelimit

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// RateLimiter controls request rates per host/registry using a Redis sliding-window counter
type RateLimiter struct {
	client *redis.Client
}

func NewRateLimiter(client *redis.Client) *RateLimiter {
	return &RateLimiter{client: client}
}

// Allow checks if a request to the specified target host is allowed under maxRequests per window
func (r *RateLimiter) Allow(ctx context.Context, targetHost string, maxRequests int, window time.Duration) (bool, error) {
	if r.client == nil {
		return true, nil
	}

	key := fmt.Sprintf("ratelimit:%s", targetHost)
	now := time.Now().UnixNano()
	windowStart := now - window.Nanoseconds()

	pipe := r.client.Pipeline()
	// Remove events older than window
	pipe.ZRemRangeByScore(ctx, key, "0", strconv.FormatInt(windowStart, 10))
	// Count elements in window
	countCmd := pipe.ZCard(ctx, key)
	// Add current event
	pipe.ZAdd(ctx, key, redis.Z{Score: float64(now), Member: strconv.FormatInt(now, 10)})
	// Expire set after window
	pipe.Expire(ctx, key, window*2)

	_, err := pipe.Exec(ctx)
	if err != nil {
		// On Redis error, fail open to avoid halting checks
		return true, nil
	}

	return countCmd.Val() < int64(maxRequests), nil
}

// WaitIfNecessary blocks until rate limit capacity is available (up to maxWait)
func (r *RateLimiter) WaitIfNecessary(ctx context.Context, targetHost string, maxRequests int, window time.Duration, maxWait time.Duration) error {
	deadline := time.Now().Add(maxWait)
	for {
		allowed, err := r.Allow(ctx, targetHost, maxRequests, window)
		if err != nil || allowed {
			return nil
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("rate limit wait timeout exceeded for %s", targetHost)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}
