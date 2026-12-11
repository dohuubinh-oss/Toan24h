package services

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/models"
	"github.com/modeptrai/exam-model-backend/internal/utils"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeFAQEmbedRedis struct {
	mu sync.Mutex
	kv map[string]string
}

func newFakeFAQEmbedRedis() *fakeFAQEmbedRedis {
	return &fakeFAQEmbedRedis{kv: make(map[string]string)}
}

func (f *fakeFAQEmbedRedis) Get(ctx context.Context, key string) *redis.StringCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	val, ok := f.kv[key]
	if !ok {
		return redis.NewStringResult("", redis.Nil)
	}
	return redis.NewStringResult(val, nil)
}

func (f *fakeFAQEmbedRedis) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch v := value.(type) {
	case string:
		f.kv[key] = v
	case []byte:
		f.kv[key] = string(v)
	}
	return redis.NewStatusResult("OK", nil)
}

func TestFAQRag_FormatVectorLiteral(t *testing.T) {
	assert.Equal(t, "", FormatVectorLiteral(nil))
	assert.Equal(t, "", FormatVectorLiteral([]float32{}))
	assert.Equal(t, "[0.5,-0.25,1]", FormatVectorLiteral([]float32{0.5, -0.25, 1.0}))
}

type faqRoundTripFunc func(*http.Request) (*http.Response, error)

func (f faqRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestFAQRag_GenerateEmbeddingWith768DimAndRedisCache(t *testing.T) {
	var apiCalls int32

	prevPool := utils.GlobalGeminiPool
	utils.GlobalGeminiPool = utils.NewGeminiPoolManager("test-gemini-embed-key", time.Minute)
	defer func() {
		utils.GlobalGeminiPool = prevPool
	}()

	cache := newFakeFAQEmbedRedis()
	SetFAQEmbedCacheClientForTest(cache)
	defer SetFAQEmbedCacheClientForTest(nil)

	svc := NewFAQRagService(nil)
	svc.SetEmbeddingBaseURLForTest("https://mock.gemini.local")
	svc.client = &http.Client{
		Transport: faqRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			atomic.AddInt32(&apiCalls, 1)
			var reqBody map[string]interface{}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
			assert.Equal(t, float64(768), reqBody["outputDimensionality"])
			assert.Equal(t, "RETRIEVAL_QUERY", reqBody["taskType"])

			vals := make([]float32, 768)
			vals[0] = 0.75
			vals[767] = 0.25
			body, err := json.Marshal(map[string]interface{}{
				"embedding": map[string]interface{}{
					"values": vals,
				},
			})
			require.NoError(t, err)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(bytes.NewReader(body)),
			}, nil
		}),
	}

	ctx := context.Background()
	vec1, err := svc.GenerateEmbedding(ctx, "Học phí gói năm bao nhiêu tiền?", "RETRIEVAL_QUERY")
	require.NoError(t, err)
	require.Len(t, vec1, 768)
	assert.InDelta(t, 0.75, vec1[0], 0.0001)
	assert.Equal(t, int32(1), atomic.LoadInt32(&apiCalls))

	// Second call with normalized identical text hits Redis cache without calling Gemini API again
	vec2, err := svc.GenerateEmbedding(ctx, "  Học phí gói năm bao nhiêu tiền?  ", "RETRIEVAL_QUERY")
	require.NoError(t, err)
	require.Len(t, vec2, 768)
	assert.Equal(t, int32(1), atomic.LoadInt32(&apiCalls))
}

func TestFAQRag_HybridScoreAndThresholdFiltering(t *testing.T) {
	vipDoc := models.FAQDocument{
		ID:       uuid.New(),
		Category: "pricing",
		Question: "Bảng giá gói VIP là bao nhiêu?",
		Keywords: "vip, gia, thanh toan, payos",
		Answer:   "Gói VIP theo tháng hoặc theo năm kích hoạt tự động qua PayOS.",
	}
	examDoc := models.FAQDocument{
		ID:       uuid.New(),
		Category: "exam_rules",
		Question: "Quy định chống gian lận phòng thi như thế nào?",
		Keywords: "chuyen tab, gian lan, thu bai",
		Answer:   "Rời màn hình bài thi 3 lần sẽ bị hủy bài.",
	}

	// Paraphrased synonym query ("học phí gói năm bao nhiêu tiền?")
	// Strong vector similarity (0.72) keeps vipDoc above threshold and ranks it #1.
	ranked := RankHybridFAQDocuments("học phí gói năm bao nhiêu tiền?", []ScoredFAQ{
		{Document: examDoc, VectorSimilarity: 0.22},
		{Document: vipDoc, VectorSimilarity: 0.72},
	}, 3, FAQMinHybridSimilarity)

	require.Len(t, ranked, 1)
	assert.Equal(t, vipDoc.ID, ranked[0].ID)

	// Hybrid tie-break: exact keyword match boosts score above a similar vector score
	hybridRanked := RankHybridFAQDocuments("thanh toán payos", []ScoredFAQ{
		{Document: examDoc, VectorSimilarity: 0.68},
		{Document: vipDoc, VectorSimilarity: 0.64},
	}, 3, FAQMinHybridSimilarity)
	require.Len(t, hybridRanked, 2)
	assert.Equal(t, vipDoc.ID, hybridRanked[0].ID)

	// Unrelated query below threshold returns empty slice (no random 3-doc fallback!)
	unrelated := RankHybridFAQDocuments("cách nấu phở bò", []ScoredFAQ{
		{Document: examDoc, VectorSimilarity: 0.18},
		{Document: vipDoc, VectorSimilarity: 0.21},
	}, 3, FAQMinHybridSimilarity)
	assert.Empty(t, unrelated)

	// Nil DB backfill returns error safely
	svc := NewFAQRagService(nil)
	updated, err := svc.BackfillMissingFAQEmbeddings(context.Background())
	assert.Error(t, err)
	assert.Equal(t, 0, updated)
}
