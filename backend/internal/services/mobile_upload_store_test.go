package services

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

type fakeRedisSessionClient struct {
	mu       sync.Mutex
	store    map[string]string
	ttls     map[string]time.Duration
	setErr   error
	getErr   error
	delErr   error
}

func newFakeRedisSessionClient() *fakeRedisSessionClient {
	return &fakeRedisSessionClient{
		store: make(map[string]string),
		ttls:  make(map[string]time.Duration),
	}
}

func (f *fakeRedisSessionClient) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.setErr != nil {
		return redis.NewStatusResult("", f.setErr)
	}
	switch v := value.(type) {
	case string:
		f.store[key] = v
	case []byte:
		f.store[key] = string(v)
	}
	f.ttls[key] = expiration
	return redis.NewStatusResult("OK", nil)
}

func (f *fakeRedisSessionClient) Get(ctx context.Context, key string) *redis.StringCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getErr != nil {
		return redis.NewStringResult("", f.getErr)
	}
	val, ok := f.store[key]
	if !ok {
		return redis.NewStringResult("", redis.Nil)
	}
	return redis.NewStringResult(val, nil)
}

func (f *fakeRedisSessionClient) Del(ctx context.Context, keys ...string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.delErr != nil {
		return redis.NewIntResult(0, f.delErr)
	}
	var count int64
	for _, k := range keys {
		if _, ok := f.store[k]; ok {
			delete(f.store, k)
			delete(f.ttls, k)
			count++
		}
	}
	return redis.NewIntResult(count, nil)
}

func TestRedisMobileUploadStore_LifecycleAndTTL(t *testing.T) {
	client := newFakeRedisSessionClient()
	store := NewRedisMobileUploadStore(client)
	ctx := context.Background()

	now := time.Now()
	sess := MobileUploadSession{
		SessionID:  "sess-abc",
		UserID:     "user-1",
		UploadType: "ocr",
		Status:     "waiting",
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	err := store.Save(ctx, sess, 10*time.Minute)
	assert.NoError(t, err)
	assert.Equal(t, 10*time.Minute, client.ttls["mobile_upload:session:sess-abc"])

	got, found, err := store.Get(ctx, "sess-abc")
	assert.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "user-1", got.UserID)
	assert.Equal(t, "ocr", got.UploadType)
	assert.Equal(t, "waiting", got.Status)

	// Update session preserves explicit TTL passed in
	got.Status = "completed"
	got.Text = "x = 2"
	err = store.Save(ctx, got, 5*time.Minute)
	assert.NoError(t, err)
	assert.Equal(t, 5*time.Minute, client.ttls["mobile_upload:session:sess-abc"])

	got2, found2, err := store.Get(ctx, "sess-abc")
	assert.NoError(t, err)
	assert.True(t, found2)
	assert.Equal(t, "x = 2", got2.Text)

	// Delete removes key
	err = store.Delete(ctx, "sess-abc")
	assert.NoError(t, err)

	_, found3, err := store.Get(ctx, "sess-abc")
	assert.NoError(t, err)
	assert.False(t, found3)
}

func TestRedisMobileUploadStore_PropagatesRedisErrors(t *testing.T) {
	client := newFakeRedisSessionClient()
	client.getErr = errors.New("redis down")
	store := NewRedisMobileUploadStore(client)

	_, found, err := store.Get(context.Background(), "sess-abc")
	assert.Error(t, err)
	assert.False(t, found)
}

func TestInMemoryMobileUploadStore_ExpiresAfterTTL(t *testing.T) {
	store := NewInMemoryMobileUploadStore()
	ctx := context.Background()

	sess := MobileUploadSession{
		SessionID:  "sess-mem",
		UserID:     "user-1",
		UploadType: "diagram",
		Status:     "waiting",
		CreatedAt:  time.Now().Add(-11 * time.Minute),
		UpdatedAt:  time.Now().Add(-11 * time.Minute),
	}

	err := store.Save(ctx, sess, 10*time.Minute)
	assert.NoError(t, err)

	_, found, err := store.Get(ctx, "sess-mem")
	assert.NoError(t, err)
	assert.False(t, found, "Session created >10m ago should be treated as expired")
}

func TestGenerateMobileUploadSessionID_HighEntropyAndUnique(t *testing.T) {
	id1, err := GenerateMobileUploadSessionID()
	assert.NoError(t, err)
	id2, err := GenerateMobileUploadSessionID()
	assert.NoError(t, err)

	assert.GreaterOrEqual(t, len(id1), 32)
	assert.LessOrEqual(t, len(id1), 64)
	assert.NotEqual(t, id1, id2)
}
