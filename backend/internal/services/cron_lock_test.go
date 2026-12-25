package services

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

type fakeRedisLockClient struct {
	mu          sync.Mutex
	store       map[string]string
	setNXErr    error
	evalErr     error
	lastEvalKey string
	lastEvalArg string
	evalCalls   int
}

func newFakeRedisLockClient() *fakeRedisLockClient {
	return &fakeRedisLockClient{
		store: make(map[string]string),
	}
}

func (f *fakeRedisLockClient) SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.BoolCmd {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.setNXErr != nil {
		return redis.NewBoolResult(false, f.setNXErr)
	}
	if _, exists := f.store[key]; exists {
		return redis.NewBoolResult(false, nil)
	}
	strVal, _ := value.(string)
	f.store[key] = strVal
	return redis.NewBoolResult(true, nil)
}

func (f *fakeRedisLockClient) Eval(ctx context.Context, script string, keys []string, args ...interface{}) *redis.Cmd {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.evalCalls++
	if len(keys) > 0 {
		f.lastEvalKey = keys[0]
	}
	if len(args) > 0 {
		if token, ok := args[0].(string); ok {
			f.lastEvalArg = token
		}
	}

	if f.evalErr != nil {
		cmd := redis.NewCmd(ctx)
		cmd.SetErr(f.evalErr)
		return cmd
	}

	cmd := redis.NewCmd(ctx)
	if len(keys) > 0 && len(args) > 0 {
		if token, ok := args[0].(string); ok && f.store[keys[0]] == token {
			delete(f.store, keys[0])
			cmd.SetVal(int64(1))
			return cmd
		}
	}
	cmd.SetVal(int64(0))
	return cmd
}

type threadSafeMemoryLocker struct {
	mu    sync.Mutex
	locks map[string]string
}

func newThreadSafeMemoryLocker() *threadSafeMemoryLocker {
	return &threadSafeMemoryLocker{locks: make(map[string]string)}
}

func (m *threadSafeMemoryLocker) TryAcquire(ctx context.Context, key string, token string, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.locks[key]; exists {
		return false, nil
	}
	m.locks[key] = token
	return true, nil
}

func (m *threadSafeMemoryLocker) Release(ctx context.Context, key string, token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cur, exists := m.locks[key]; exists && cur == token {
		delete(m.locks, key)
	}
	return nil
}

func TestRedisCronLocker_AcquireAndReleaseRespectsToken(t *testing.T) {
	client := newFakeRedisLockClient()
	locker := NewRedisCronLocker(client)
	ctx := context.Background()

	acquired1, err := locker.TryAcquire(ctx, "lock:cron:test", "token-1", time.Minute)
	assert.NoError(t, err)
	assert.True(t, acquired1)

	// Second caller cannot acquire same lock
	acquired2, err := locker.TryAcquire(ctx, "lock:cron:test", "token-2", time.Minute)
	assert.NoError(t, err)
	assert.False(t, acquired2)

	// Releasing with wrong token must NOT remove lock
	err = locker.Release(ctx, "lock:cron:test", "wrong-token")
	assert.NoError(t, err)
	assert.Equal(t, 1, client.evalCalls)

	acquiredAfterWrong, err := locker.TryAcquire(ctx, "lock:cron:test", "token-3", time.Minute)
	assert.NoError(t, err)
	assert.False(t, acquiredAfterWrong)

	// Releasing with matching token frees the lock
	err = locker.Release(ctx, "lock:cron:test", "token-1")
	assert.NoError(t, err)

	acquiredAfterRight, err := locker.TryAcquire(ctx, "lock:cron:test", "token-3", time.Minute)
	assert.NoError(t, err)
	assert.True(t, acquiredAfterRight)
}

func TestRunWithPeriodLock_PreventsDuplicateAcrossInstances(t *testing.T) {
	locker := newThreadSafeMemoryLocker()
	ctx := context.Background()
	var runs atomic.Int32

	const workers = 5
	var wg sync.WaitGroup
	wg.Add(workers)

	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			_, err := RunWithPeriodLock(ctx, locker, "lock:cron:grade_promotion:2027", 48*time.Hour, func() error {
				runs.Add(1)
				return nil
			})
			assert.NoError(t, err)
		}()
	}
	wg.Wait()

	assert.Equal(t, int32(1), runs.Load(), "Exactly one instance should execute for the same period key")

	// Even after completion, another late-waking instance in the same period should skip
	executed, err := RunWithPeriodLock(ctx, locker, "lock:cron:grade_promotion:2027", 48*time.Hour, func() error {
		runs.Add(1)
		return nil
	})
	assert.NoError(t, err)
	assert.False(t, executed)
	assert.Equal(t, int32(1), runs.Load())
}

func TestRunWithPeriodLock_ReleasesOnFailureForRetry(t *testing.T) {
	locker := newThreadSafeMemoryLocker()
	ctx := context.Background()
	attempts := 0

	executed, err := RunWithPeriodLock(ctx, locker, "lock:cron:weekly_xp_reset:2026-W50", 48*time.Hour, func() error {
		attempts++
		return errors.New("temporary db failure")
	})
	assert.Error(t, err)
	assert.True(t, executed)

	// Lock should be released after error so retry can acquire and succeed
	executed, err = RunWithPeriodLock(ctx, locker, "lock:cron:weekly_xp_reset:2026-W50", 48*time.Hour, func() error {
		attempts++
		return nil
	})
	assert.NoError(t, err)
	assert.True(t, executed)
	assert.Equal(t, 2, attempts)
}

func TestRunWithPeriodLock_FailClosedOnRedisError(t *testing.T) {
	client := newFakeRedisLockClient()
	client.setNXErr = errors.New("redis connection timeout")
	locker := NewRedisCronLocker(client)

	called := false
	executed, err := RunWithPeriodLock(context.Background(), locker, "lock:cron:grade_promotion:2027", 48*time.Hour, func() error {
		called = true
		return nil
	})

	assert.Error(t, err)
	assert.False(t, executed)
	assert.False(t, called, "Job must not execute when Redis lock check returns an error")
}

func TestRunWithPeriodLock_NilLockerExecutesFallback(t *testing.T) {
	called := false
	executed, err := RunWithPeriodLock(context.Background(), nil, "lock:cron:test", time.Hour, func() error {
		called = true
		return nil
	})

	assert.NoError(t, err)
	assert.True(t, executed)
	assert.True(t, called)
}

func TestPeriodLockKeys_UseExpectedFormatsInVietnamTime(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		loc = time.FixedZone("ICT", 7*3600)
	}

	// Monday 2026-12-14 00:00:00 +0700 (ISO week 51)
	monday := time.Date(2026, 12, 14, 0, 0, 0, 0, loc)
	assert.Equal(t, "lock:cron:weekly_xp_reset:2026-W51", WeeklyXPResetLockKey(monday, loc))

	// May 25, 2027 00:00:00 +0700
	may25 := time.Date(2027, 5, 25, 0, 0, 0, 0, loc)
	assert.Equal(t, "lock:cron:grade_promotion:2027", AnnualGradePromotionLockKey(may25, loc))
}

func TestStartCronJobs_NilDBDoesNotPanic(t *testing.T) {
	assert.NotPanics(t, func() {
		StartCronJobs(context.Background(), nil, nil)
	})
}

func TestRunAnnualGradePromotionJob_DeduplicatesConcurrentRuns(t *testing.T) {
	locker := newThreadSafeMemoryLocker()
	loc := time.FixedZone("ICT", 7*3600)
	now := time.Date(2027, 5, 25, 0, 0, 1, 0, loc)

	executed1, err1 := RunAnnualGradePromotionJob(context.Background(), nil, locker, now)
	assert.NoError(t, err1)
	assert.True(t, executed1)

	executed2, err2 := RunAnnualGradePromotionJob(context.Background(), nil, locker, now)
	assert.NoError(t, err2)
	assert.False(t, executed2)
}

func TestRunWeeklyXPResetJob_DeduplicatesConcurrentRuns(t *testing.T) {
	locker := newThreadSafeMemoryLocker()
	loc := time.FixedZone("ICT", 7*3600)
	now := time.Date(2026, 12, 14, 0, 0, 1, 0, loc)

	executed1, err1 := RunWeeklyXPResetJob(context.Background(), nil, locker, now)
	assert.NoError(t, err1)
	assert.True(t, executed1)

	executed2, err2 := RunWeeklyXPResetJob(context.Background(), nil, locker, now)
	assert.NoError(t, err2)
	assert.False(t, executed2)
}
