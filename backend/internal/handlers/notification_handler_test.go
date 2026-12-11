package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/handlers"
	"github.com/modeptrai/exam-model-backend/internal/services"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

type stubHandlerCheatRedis struct {
	mu    sync.Mutex
	kv    map[string]string
	lists map[string][]string
}

func newStubHandlerCheatRedis() *stubHandlerCheatRedis {
	return &stubHandlerCheatRedis{
		kv:    make(map[string]string),
		lists: make(map[string][]string),
	}
}

func (s *stubHandlerCheatRedis) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := value.(string); ok {
		s.kv[key] = v
	}
	return redis.NewStatusResult("OK", nil)
}

func (s *stubHandlerCheatRedis) SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.BoolCmd {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.kv[key]; exists {
		return redis.NewBoolResult(false, nil)
	}
	s.kv[key] = "1"
	return redis.NewBoolResult(true, nil)
}

func (s *stubHandlerCheatRedis) Exists(ctx context.Context, keys ...string) *redis.IntCmd {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, k := range keys {
		if _, exists := s.kv[k]; exists {
			n++
		}
	}
	return redis.NewIntResult(n, nil)
}

func (s *stubHandlerCheatRedis) LPush(ctx context.Context, key string, values ...interface{}) *redis.IntCmd {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range values {
		if b, ok := v.([]byte); ok {
			s.lists[key] = append([]string{string(b)}, s.lists[key]...)
		} else if str, ok := v.(string); ok {
			s.lists[key] = append([]string{str}, s.lists[key]...)
		}
	}
	return redis.NewIntResult(int64(len(s.lists[key])), nil)
}

func (s *stubHandlerCheatRedis) RPopCount(ctx context.Context, key string, count int) *redis.StringSliceCmd {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.lists[key]
	if len(list) == 0 {
		return redis.NewStringSliceResult(nil, redis.Nil)
	}
	if count > len(list) {
		count = len(list)
	}
	start := len(list) - count
	popped := append([]string{}, list[start:]...)
	s.lists[key] = list[:start]
	return redis.NewStringSliceResult(popped, nil)
}

func TestCreateCheatNotification_QueuesInRedisAndDeduplicatesWithoutDB(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stubRedis := newStubHandlerCheatRedis()
	services.SetCheatQueueClientForTest(stubRedis)
	defer services.SetCheatQueueClientForTest(nil)

	r := gin.New()
	userID := uuid.New()
	examID := uuid.New()

	r.POST("/api/v1/notifications/cheat", func(c *gin.Context) {
		c.Set("userID", userID)
		c.Next()
	}, handlers.CreateCheatNotification)

	// 1st Level 2 event -> queued into Redis (even with nil config.DB!)
	body1, _ := json.Marshal(map[string]interface{}{"examId": examID.String(), "level": 2})
	req1, _ := http.NewRequest("POST", "/api/v1/notifications/cheat", bytes.NewReader(body1))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	assert.Equal(t, http.StatusOK, w1.Code)
	assert.Len(t, stubRedis.lists[services.CheatEventsQueueKey], 1)

	// 2nd Level 2 event for same user+exam -> deduplicated (still 1 item in queue)
	req2, _ := http.NewRequest("POST", "/api/v1/notifications/cheat", bytes.NewReader(body1))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusOK, w2.Code)
	assert.Contains(t, w2.Body.String(), "deduplicated")
	assert.Len(t, stubRedis.lists[services.CheatEventsQueueKey], 1)

	// Level 3 event -> queued AND sets Redis void flag immediately
	body3, _ := json.Marshal(map[string]interface{}{"examId": examID.String(), "level": 3})
	req3, _ := http.NewRequest("POST", "/api/v1/notifications/cheat", bytes.NewReader(body3))
	req3.Header.Set("Content-Type", "application/json")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	assert.Equal(t, http.StatusOK, w3.Code)
	assert.Len(t, stubRedis.lists[services.CheatEventsQueueKey], 2)
	assert.True(t, services.IsExamVoidInRedis(context.Background(), userID, examID))
}

func TestSubmitExam_RejectsVoidedExamInRedis(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stubRedis := newStubHandlerCheatRedis()
	services.SetCheatQueueClientForTest(stubRedis)
	defer services.SetCheatQueueClientForTest(nil)

	userID := uuid.New()
	examID := uuid.New()
	assert.NoError(t, services.MarkExamVoidInRedis(context.Background(), userID, examID))

	r := gin.New()
	r.POST("/api/v1/exams/:id/submit", func(c *gin.Context) {
		c.Set("userID", userID)
		c.Next()
	}, handlers.SubmitExam)

	body, _ := json.Marshal(map[string]interface{}{"answers": []interface{}{}})
	req, _ := http.NewRequest("POST", "/api/v1/exams/"+examID.String()+"/submit", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "vi phạm quy chế thi")
}
