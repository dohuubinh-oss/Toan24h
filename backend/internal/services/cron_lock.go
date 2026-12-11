package services

import (
	"context"
	"fmt"
	"log"
	"reflect"
	"time"

	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/redis/go-redis/v9"
)

const releaseLockLuaScript = `
if redis.call('get', KEYS[1]) == ARGV[1] then
	return redis.call('del', KEYS[1])
else
	return 0
end
`

// CronLocker coordinates distributed periodic jobs across multiple backend instances.
type CronLocker interface {
	TryAcquire(ctx context.Context, key string, token string, ttl time.Duration) (bool, error)
	Release(ctx context.Context, key string, token string) error
}

type redisLockClient interface {
	SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.BoolCmd
	Eval(ctx context.Context, script string, keys []string, args ...interface{}) *redis.Cmd
}

// RedisCronLocker implements CronLocker using atomic Redis SET NX and Lua compare-and-delete.
type RedisCronLocker struct {
	client redisLockClient
}

// NewRedisCronLocker constructs a RedisCronLocker, returning nil if client is nil.
func NewRedisCronLocker(client redisLockClient) CronLocker {
	if client == nil {
		return nil
	}
	v := reflect.ValueOf(client)
	if v.Kind() == reflect.Ptr && v.IsNil() {
		return nil
	}
	return &RedisCronLocker{client: client}
}

// DefaultCronLocker returns a RedisCronLocker backed by config.RedisClient, or nil when Redis is unconfigured.
func DefaultCronLocker() CronLocker {
	if config.RedisClient == nil {
		return nil
	}
	return NewRedisCronLocker(config.RedisClient)
}

func (l *RedisCronLocker) TryAcquire(ctx context.Context, key string, token string, ttl time.Duration) (bool, error) {
	return l.client.SetNX(ctx, key, token, ttl).Result()
}

func (l *RedisCronLocker) Release(ctx context.Context, key string, token string) error {
	return l.client.Eval(ctx, releaseLockLuaScript, []string{key}, token).Err()
}

// VietnamLocation returns Asia/Ho_Chi_Minh timezone with ICT (+07:00) fallback.
func VietnamLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		return time.FixedZone("ICT", 7*3600)
	}
	return loc
}

// WeeklyXPResetLockKey returns a period-scoped Redis lock key for the ISO week in Vietnam timezone.
func WeeklyXPResetLockKey(now time.Time, loc *time.Location) string {
	if loc == nil {
		loc = VietnamLocation()
	}
	t := now.In(loc)
	year, week := t.ISOWeek()
	return fmt.Sprintf("lock:cron:weekly_xp_reset:%04d-W%02d", year, week)
}

// AnnualGradePromotionLockKey returns a year-scoped Redis lock key for the May 25 grade promotion.
func AnnualGradePromotionLockKey(now time.Time, loc *time.Location) string {
	if loc == nil {
		loc = VietnamLocation()
	}
	return fmt.Sprintf("lock:cron:grade_promotion:%04d", now.In(loc).Year())
}

// SubmissionsCleanupLockKey returns a date-scoped Redis lock key for old submission/diagram cleanup.
func SubmissionsCleanupLockKey(now time.Time, loc *time.Location) string {
	if loc == nil {
		loc = VietnamLocation()
	}
	t := now.In(loc)
	return fmt.Sprintf("lock:cron:cleanup_submissions:%04d-%02d-%02d", t.Year(), t.Month(), t.Day())
}

// VoucherCleanupLockKey returns the Redis lock key for expired voucher cleanup.
func VoucherCleanupLockKey() string {
	return "lock:cron:voucher_cleanup"
}

// RunWithPeriodLock executes fn only if the caller acquires the distributed period lock.
// On success, the lock is intentionally kept until ttl expires so late-waking sibling instances skip the same period.
// On error, the lock is released via token check so another instance or retry can recover.
// If locker is nil, it falls back to direct local execution for single-instance / unit test setups.
func RunWithPeriodLock(ctx context.Context, locker CronLocker, key string, ttl time.Duration, fn func() error) (bool, error) {
	if locker == nil {
		return true, fn()
	}

	token := uuid.NewString()
	acquired, err := locker.TryAcquire(ctx, key, token, ttl)
	if err != nil {
		return false, fmt.Errorf("failed to acquire cron lock %s: %w", key, err)
	}
	if !acquired {
		return false, nil
	}

	if err := fn(); err != nil {
		if relErr := locker.Release(ctx, key, token); relErr != nil {
			log.Printf("[CRON LOCK WARNING] Failed to release lock %s after error: %v", key, relErr)
		}
		return true, err
	}

	return true, nil
}
