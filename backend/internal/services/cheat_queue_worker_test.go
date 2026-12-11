package services

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/models"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

type fakeCheatRedisClient struct {
	mu    sync.Mutex
	kv    map[string]string
	lists map[string][]string
}

func newFakeCheatRedisClient() *fakeCheatRedisClient {
	return &fakeCheatRedisClient{
		kv:    make(map[string]string),
		lists: make(map[string][]string),
	}
}

func (f *fakeCheatRedisClient) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s, ok := value.(string); ok {
		f.kv[key] = s
	}
	return redis.NewStatusResult("OK", nil)
}

func (f *fakeCheatRedisClient) SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.BoolCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.kv[key]; exists {
		return redis.NewBoolResult(false, nil)
	}
	if s, ok := value.(string); ok {
		f.kv[key] = s
	} else {
		f.kv[key] = "1"
	}
	return redis.NewBoolResult(true, nil)
}

func (f *fakeCheatRedisClient) Exists(ctx context.Context, keys ...string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for _, k := range keys {
		if _, exists := f.kv[k]; exists {
			n++
		}
	}
	return redis.NewIntResult(n, nil)
}

func (f *fakeCheatRedisClient) LPush(ctx context.Context, key string, values ...interface{}) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, v := range values {
		var s string
		switch val := v.(type) {
		case []byte:
			s = string(val)
		case string:
			s = val
		}
		f.lists[key] = append([]string{s}, f.lists[key]...)
	}
	return redis.NewIntResult(int64(len(f.lists[key])), nil)
}

func (f *fakeCheatRedisClient) RPopCount(ctx context.Context, key string, count int) *redis.StringSliceCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.lists[key]
	if len(list) == 0 {
		return redis.NewStringSliceResult(nil, redis.Nil)
	}
	if count > len(list) {
		count = len(list)
	}
	// Pop from tail (FIFO relative to LPush)
	start := len(list) - count
	popped := make([]string, 0, count)
	for i := len(list) - 1; i >= start; i-- {
		popped = append(popped, list[i])
	}
	f.lists[key] = list[:start]
	return redis.NewStringSliceResult(popped, nil)
}

func TestCheatQueue_DedupPreventsRepeatedSpam(t *testing.T) {
	client := newFakeCheatRedisClient()
	SetCheatQueueClientForTest(client)
	defer SetCheatQueueClientForTest(nil)

	ctx := context.Background()
	userID := uuid.New()
	examID := uuid.New()

	allowed1, err := TryAcquireCheatDedup(ctx, userID, &examID, 2, 5*time.Minute)
	assert.NoError(t, err)
	assert.True(t, allowed1)

	// Repeated level 2 event for same user+exam within window must be deduplicated
	allowed2, err := TryAcquireCheatDedup(ctx, userID, &examID, 2, 5*time.Minute)
	assert.NoError(t, err)
	assert.False(t, allowed2)

	// Level 3 is tracked independently
	allowed3, err := TryAcquireCheatDedup(ctx, userID, &examID, 3, 5*time.Minute)
	assert.NoError(t, err)
	assert.True(t, allowed3)
}

func TestCheatQueue_VoidFlagAndBatchPopFIFO(t *testing.T) {
	client := newFakeCheatRedisClient()
	SetCheatQueueClientForTest(client)
	defer SetCheatQueueClientForTest(nil)

	ctx := context.Background()
	userID := uuid.New()
	examID := uuid.New()

	assert.False(t, IsExamVoidInRedis(ctx, userID, examID))
	assert.NoError(t, MarkExamVoidInRedis(ctx, userID, examID))
	assert.True(t, IsExamVoidInRedis(ctx, userID, examID))

	// Push 3 cheat events
	for i := 0; i < 3; i++ {
		evt := CheatEvent{
			UserID:    userID,
			ExamID:    &examID,
			Level:     2,
			Title:     "Warn",
			Message:   "Msg",
			CreatedAt: time.Now(),
		}
		assert.NoError(t, QueueCheatEvent(ctx, evt))
	}

	// Pop batch of 2
	batch1, err := PopCheatEventBatch(ctx, 2)
	assert.NoError(t, err)
	assert.Len(t, batch1, 2)

	// Remaining 1
	batch2, err := PopCheatEventBatch(ctx, 10)
	assert.NoError(t, err)
	assert.Len(t, batch2, 1)

	// Queue empty now
	batch3, err := PopCheatEventBatch(ctx, 10)
	assert.NoError(t, err)
	assert.Empty(t, batch3)

	// Verify AuditLog model schema exists
	logModel := models.AuditLog{
		UserID:    userID,
		ExamID:    &examID,
		EventType: "cheat_level_2",
		Level:     2,
	}
	raw, _ := json.Marshal(logModel)
	assert.Contains(t, string(raw), "cheat_level_2")
}
