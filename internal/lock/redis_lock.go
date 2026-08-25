package lock

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Locker provides distributed locking on Redis with safety tokens and TTL
type Locker interface {
	Acquire(ctx context.Context, key string, ttl time.Duration) (string, bool, error)
	Release(ctx context.Context, key, token string) error
}

type RedisLocker struct {
	client *redis.Client
}

func NewRedisLocker(client *redis.Client) *RedisLocker {
	return &RedisLocker{client: client}
}

// Acquire acquires a lock on the given key using SET NX with a unique token and TTL
func (l *RedisLocker) Acquire(ctx context.Context, key string, ttl time.Duration) (string, bool, error) {
	token := uuid.New().String()
	lockKey := fmt.Sprintf("lock:%s", key)

	ok, err := l.client.SetNX(ctx, lockKey, token, ttl).Result()
	if err != nil {
		return "", false, err
	}

	return token, ok, nil
}

// Release safely releases the lock only if the token matches (atomic Lua script)
func (l *RedisLocker) Release(ctx context.Context, key, token string) error {
	lockKey := fmt.Sprintf("lock:%s", key)

	luaScript := `
		if redis.call("get", KEYS[1]) == ARGV[1] then
			return redis.call("del", KEYS[1])
		else
			return 0
		end
	`

	return l.client.Eval(ctx, luaScript, []string{lockKey}, token).Err()
}
