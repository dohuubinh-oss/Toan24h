package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/modeptrai/exam-model-backend/internal/models"
	"github.com/modeptrai/exam-model-backend/internal/utils"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

const (
	FAQEmbeddingDimension  = 768
	FAQMinHybridSimilarity = 0.65
	defaultEmbedBaseURL    = "https://generativelanguage.googleapis.com"
)

type faqEmbedCacheClient interface {
	Get(ctx context.Context, key string) *redis.StringCmd
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd
}

var (
	testFAQEmbedCacheMu sync.RWMutex
	testFAQEmbedCache   faqEmbedCacheClient
)

// SetFAQEmbedCacheClientForTest overrides the Redis client used to cache FAQ embeddings in tests.
func SetFAQEmbedCacheClientForTest(client faqEmbedCacheClient) {
	testFAQEmbedCacheMu.Lock()
	defer testFAQEmbedCacheMu.Unlock()
	testFAQEmbedCache = client
}

func getFAQEmbedCacheClient() faqEmbedCacheClient {
	testFAQEmbedCacheMu.RLock()
	c := testFAQEmbedCache
	testFAQEmbedCacheMu.RUnlock()
	if c != nil {
		return c
	}
	if config.RedisClient != nil {
		return config.RedisClient
	}
	return nil
}

type FAQRagService struct {
	db               *gorm.DB
	client           *http.Client
	embeddingBaseURL string
	embedder         func(ctx context.Context, text string, taskType string) ([]float32, error)
}

func NewFAQRagService(db *gorm.DB) *FAQRagService {
	return &FAQRagService{
		db: db,
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
		embeddingBaseURL: defaultEmbedBaseURL,
	}
}

// SetEmbeddingBaseURLForTest overrides the Gemini embedding endpoint base URL in tests.
func (s *FAQRagService) SetEmbeddingBaseURLForTest(baseURL string) {
	s.embeddingBaseURL = strings.TrimRight(baseURL, "/")
}

// SetEmbedderForTest overrides embedding generation cleanly in unit tests.
func (s *FAQRagService) SetEmbedderForTest(fn func(ctx context.Context, text string, taskType string) ([]float32, error)) {
	s.embedder = fn
}

type FAQSearchResult struct {
	ID       string `json:"id"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Category string `json:"category"`
}

type FAQAnswerResponse struct {
	Answer  string            `json:"answer"`
	Sources []FAQSearchResult `json:"sources"`
}

// ScoredFAQ holds a candidate FAQ document alongside its vector similarity and hybrid score.
type ScoredFAQ struct {
	Document         models.FAQDocument
	VectorSimilarity float64
	KeywordBoost     float64
	HybridScore      float64
}

// FormatVectorLiteral converts a float32 slice into a pgvector literal string like "[0.5,-0.25,1]".
func FormatVectorLiteral(vec []float32) string {
	if len(vec) == 0 {
		return ""
	}
	parts := make([]string, len(vec))
	for i, v := range vec {
		parts[i] = strconv.FormatFloat(float64(v), 'f', -1, 32)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func cleanFAQTextTokens(text string) string {
	cleaned := strings.Map(func(r rune) rune {
		if strings.ContainsRune("?!.,;:\"'()[]{}/-~", r) {
			return ' '
		}
		return r
	}, text)
	return strings.TrimSpace(cleaned)
}

var faqStopWords = map[string]bool{
	"là": true, "gì": true, "và": true, "các": true, "cho": true,
	"của": true, "như": true, "thế": true, "nào": true, "bao": true,
	"nhiêu": true, "tiền": true, "có": true, "không": true, "được": true,
	"thì": true, "khi": true, "vậy": true, "ạ": true,
}

// ComputeKeywordBoost returns a bounded [0, 0.25] lexical relevance boost for hybrid vector reranking.
func ComputeKeywordBoost(query string, doc models.FAQDocument) float64 {
	cleaned := strings.ToLower(cleanFAQTextTokens(query))
	if cleaned == "" {
		return 0
	}

	qLow := strings.ToLower(doc.Question)
	kLow := strings.ToLower(doc.Keywords)
	aLow := strings.ToLower(doc.Answer)

	boost := 0.0
	if strings.Contains(qLow, cleaned) || strings.Contains(kLow, cleaned) {
		boost += 0.15
	}

	tokens := strings.Fields(cleaned)
	var totalWeight, matchedWeight float64
	for _, tok := range tokens {
		if len([]rune(tok)) < 2 || faqStopWords[tok] {
			continue
		}
		totalWeight += 1.0
		if strings.Contains(qLow, tok) || strings.Contains(kLow, tok) {
			matchedWeight += 1.0
		} else if strings.Contains(aLow, tok) {
			matchedWeight += 0.6
		}
	}

	if totalWeight > 0 && matchedWeight > 0 {
		boost += 0.20 * (matchedWeight / totalWeight)
	}
	if boost > 0.25 {
		boost = 0.25
	}
	return boost
}

// ComputeHybridFAQScore combines cosine similarity [0,1] and normalized lexical boost [0,0.25].
func ComputeHybridFAQScore(query string, doc models.FAQDocument, vectorSimilarity float64) float64 {
	sim := vectorSimilarity
	if sim < 0 {
		sim = 0
	}
	if sim > 1 {
		sim = 1
	}
	return sim + ComputeKeywordBoost(query, doc)
}

// RankHybridFAQDocuments filters below-threshold candidates and sorts top limit matches by HybridScore descending.
func RankHybridFAQDocuments(query string, candidates []ScoredFAQ, limit int, minScore float64) []models.FAQDocument {
	if limit <= 0 {
		limit = 3
	}
	filtered := make([]ScoredFAQ, 0, len(candidates))
	for _, c := range candidates {
		boost := ComputeKeywordBoost(query, c.Document)
		hybrid := ComputeHybridFAQScore(query, c.Document, c.VectorSimilarity)
		if hybrid < minScore {
			continue
		}
		c.KeywordBoost = boost
		c.HybridScore = hybrid
		filtered = append(filtered, c)
	}

	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].HybridScore != filtered[j].HybridScore {
			return filtered[i].HybridScore > filtered[j].HybridScore
		}
		return filtered[i].VectorSimilarity > filtered[j].VectorSimilarity
	})

	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	results := make([]models.FAQDocument, len(filtered))
	for i := range filtered {
		results[i] = filtered[i].Document
	}
	return results
}

// GenerateEmbedding creates a 768-dim vector embedding via Gemini API with Redis caching.
func (s *FAQRagService) GenerateEmbedding(ctx context.Context, text string, taskType string) ([]float32, error) {
	normalized := strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
	if normalized == "" {
		return nil, fmt.Errorf("empty text for embedding")
	}
	if taskType == "" {
		taskType = "RETRIEVAL_QUERY"
	}

	if s.embedder != nil {
		return s.embedder(ctx, normalized, taskType)
	}

	sum := sha256.Sum256([]byte(strings.ToLower(normalized)))
	cacheKey := fmt.Sprintf("faq_embed:%s:%s", taskType, hex.EncodeToString(sum[:]))
	if cacheClient := getFAQEmbedCacheClient(); cacheClient != nil {
		if cached, err := cacheClient.Get(ctx, cacheKey).Result(); err == nil && cached != "" {
			var vec []float32
			if jsonErr := json.Unmarshal([]byte(cached), &vec); jsonErr == nil && len(vec) == FAQEmbeddingDimension {
				return vec, nil
			}
		}
	}

	if utils.GlobalGeminiPool == nil || utils.GlobalGeminiPool.KeyCount() == 0 {
		utils.InitGlobalGeminiPool()
	}
	if utils.GlobalGeminiPool == nil || utils.GlobalGeminiPool.KeyCount() == 0 {
		return nil, fmt.Errorf("no Gemini API keys available for embedding")
	}

	baseURL := s.embeddingBaseURL
	if baseURL == "" {
		baseURL = defaultEmbedBaseURL
	}
	baseURL = strings.TrimRight(baseURL, "/")

	embedModels := []string{"gemini-embedding-001", "text-embedding-004"}
	var lastErr error

	for _, modelName := range embedModels {
		reqPayload := map[string]interface{}{
			"model": "models/" + modelName,
			"content": map[string]interface{}{
				"parts": []map[string]string{{"text": normalized}},
			},
			"taskType":             taskType,
			"outputDimensionality": FAQEmbeddingDimension,
		}
		payloadBytes, err := json.Marshal(reqPayload)
		if err != nil {
			return nil, err
		}

		resp, execErr := utils.GlobalGeminiPool.ExecuteWithRetry(func(apiKey string) (*http.Response, error) {
			endpoint := fmt.Sprintf("%s/v1beta/models/%s:embedContent?key=%s", baseURL, modelName, apiKey)
			req, reqErr := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(payloadBytes))
			if reqErr != nil {
				return nil, reqErr
			}
			req.Header.Set("Content-Type", "application/json")
			return s.client.Do(req)
		})
		if execErr != nil {
			lastErr = execErr
			continue
		}

		bodyBytes, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("gemini embed %s returned %d: %s", modelName, resp.StatusCode, string(bodyBytes))
			continue
		}

		var embedResp struct {
			Embedding struct {
				Values []float32 `json:"values"`
			} `json:"embedding"`
		}
		if unmarshalErr := json.Unmarshal(bodyBytes, &embedResp); unmarshalErr != nil {
			lastErr = unmarshalErr
			continue
		}
		if len(embedResp.Embedding.Values) != FAQEmbeddingDimension {
			lastErr = fmt.Errorf("expected %d dimensions from %s, got %d", FAQEmbeddingDimension, modelName, len(embedResp.Embedding.Values))
			continue
		}

		if cacheClient := getFAQEmbedCacheClient(); cacheClient != nil {
			if encoded, marshalErr := json.Marshal(embedResp.Embedding.Values); marshalErr == nil {
				_ = cacheClient.Set(ctx, cacheKey, string(encoded), 24*time.Hour).Err()
			}
		}
		return embedResp.Embedding.Values, nil
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("failed to generate FAQ embedding")
	}
	return nil, lastErr
}

// UpsertDocumentEmbedding generates and stores a 768-dim pgvector embedding for an FAQDocument.
func (s *FAQRagService) UpsertDocumentEmbedding(ctx context.Context, doc *models.FAQDocument) error {
	if s.db == nil || doc == nil || doc.ID == uuid.Nil {
		return fmt.Errorf("invalid database or document for embedding")
	}
	content := fmt.Sprintf("%s\nTừ khóa: %s\n%s", doc.Question, doc.Keywords, doc.Answer)
	vec, err := s.GenerateEmbedding(ctx, content, "RETRIEVAL_DOCUMENT")
	if err != nil {
		return err
	}
	literal := FormatVectorLiteral(vec)
	return s.db.WithContext(ctx).
		Exec("UPDATE faq_documents SET embedding = ?::vector, updated_at = NOW() WHERE id = ?", literal, doc.ID).
		Error
}

// BackfillMissingFAQEmbeddings populates NULL pgvector embeddings on active FAQ documents.
func (s *FAQRagService) BackfillMissingFAQEmbeddings(ctx context.Context) (int, error) {
	if s.db == nil {
		return 0, fmt.Errorf("database is not initialized")
	}
	if !s.db.Migrator().HasTable(&models.FAQDocument{}) || !s.db.Migrator().HasColumn(&models.FAQDocument{}, "embedding") {
		return 0, nil
	}

	var docs []models.FAQDocument
	if err := s.db.WithContext(ctx).
		Select("id, question, answer, category, keywords, is_active, created_at, updated_at").
		Where("is_active = ? AND embedding IS NULL", true).
		Find(&docs).Error; err != nil {
		return 0, err
	}

	if len(docs) == 0 {
		return 0, nil
	}

	updated := 0
	for i := range docs {
		if err := s.UpsertDocumentEmbedding(ctx, &docs[i]); err != nil {
			log.Printf("[FAQ RAG] backfill embedding skipped for doc %s: %v", docs[i].ID, err)
			continue
		}
		updated++
	}
	if updated > 0 {
		log.Printf("[FAQ RAG] backfilled embeddings for %d/%d FAQ documents", updated, len(docs))
	}
	return updated, nil
}

type faqVectorRow struct {
	ID               uuid.UUID `gorm:"column:id"`
	Question         string    `gorm:"column:question"`
	Answer           string    `gorm:"column:answer"`
	Category         string    `gorm:"column:category"`
	Keywords         string    `gorm:"column:keywords"`
	IsActive         bool      `gorm:"column:is_active"`
	CreatedAt        time.Time `gorm:"column:created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at"`
	VectorSimilarity float64   `gorm:"column:vector_similarity"`
}

func (s *FAQRagService) searchByVector(ctx context.Context, query string, limit int) ([]models.FAQDocument, bool) {
	if !s.db.Migrator().HasColumn(&models.FAQDocument{}, "embedding") {
		return nil, false
	}

	vec, err := s.GenerateEmbedding(ctx, query, "RETRIEVAL_QUERY")
	if err != nil || len(vec) != FAQEmbeddingDimension {
		if err != nil {
			log.Printf("[FAQ RAG] vector embedding fallback to keyword search: %v", err)
		}
		return nil, false
	}

	vecLiteral := FormatVectorLiteral(vec)
	topK := limit * 3
	if topK < 10 {
		topK = 10
	}

	var rows []faqVectorRow
	queryErr := s.db.WithContext(ctx).Raw(`
		SELECT id, question, answer, category, keywords, is_active, created_at, updated_at,
		       GREATEST(0, 1 - (embedding <=> ?::vector)) AS vector_similarity
		FROM faq_documents
		WHERE deleted_at IS NULL AND is_active = true AND embedding IS NOT NULL
		ORDER BY embedding <=> ?::vector ASC
		LIMIT ?
	`, vecLiteral, vecLiteral, topK).Scan(&rows).Error

	if queryErr != nil || len(rows) == 0 {
		if queryErr != nil {
			log.Printf("[FAQ RAG] pgvector similarity query fallback to keyword search: %v", queryErr)
		}
		return nil, false
	}

	candidates := make([]ScoredFAQ, 0, len(rows))
	for _, r := range rows {
		candidates = append(candidates, ScoredFAQ{
			Document: models.FAQDocument{
				ID:        r.ID,
				Question:  r.Question,
				Answer:    r.Answer,
				Category:  r.Category,
				Keywords:  r.Keywords,
				IsActive:  r.IsActive,
				CreatedAt: r.CreatedAt,
				UpdatedAt: r.UpdatedAt,
			},
			VectorSimilarity: r.VectorSimilarity,
		})
	}
	return RankHybridFAQDocuments(query, candidates, limit, FAQMinHybridSimilarity), true
}

// SearchRelevantDocuments finds the most relevant FAQs using pgvector hybrid search with keyword fallback.
func (s *FAQRagService) SearchRelevantDocuments(query string, limit int) ([]models.FAQDocument, error) {
	if s.db == nil || !s.db.Migrator().HasTable(&models.FAQDocument{}) {
		return nil, nil
	}

	if limit <= 0 {
		limit = 3
	}

	trimmedQuery := strings.TrimSpace(query)
	if trimmedQuery == "" {
		var faqs []models.FAQDocument
		err := s.db.Where("is_active = ?", true).Limit(limit).Find(&faqs).Error
		return faqs, err
	}

	embedCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if docs, ok := s.searchByVector(embedCtx, trimmedQuery, limit); ok {
		return docs, nil
	}

	// Keyword fallback when pgvector/embedding is unavailable or embeddings are not yet backfilled
	cleanQuery := cleanFAQTextTokens(trimmedQuery)
	if cleanQuery == "" {
		return nil, nil
	}

	var matchedFAQs []models.FAQDocument
	phraseParam := "%" + cleanQuery + "%"
	_ = s.db.Where("is_active = ? AND (question ILIKE ? OR keywords ILIKE ? OR answer ILIKE ?)", true, phraseParam, phraseParam, phraseParam).
		Limit(limit).
		Find(&matchedFAQs).Error
	if len(matchedFAQs) > 0 {
		return matchedFAQs, nil
	}

	rawKeywords := strings.Fields(strings.ToLower(cleanQuery))
	if len(rawKeywords) > 0 {
		var conditions []string
		var args []interface{}
		for _, kw := range rawKeywords {
			kw = strings.TrimSpace(kw)
			if len([]rune(kw)) < 2 {
				continue
			}
			param := "%" + kw + "%"
			conditions = append(conditions, "(question ILIKE ? OR keywords ILIKE ? OR answer ILIKE ?)")
			args = append(args, param, param, param)
		}

		if len(conditions) > 0 {
			orQuery := strings.Join(conditions, " OR ")
			var candidates []models.FAQDocument
			_ = s.db.Where("is_active = ?", true).
				Where(orQuery, args...).
				Find(&candidates).Error

			if len(candidates) > 0 {
				scoredList := make([]ScoredFAQ, 0, len(candidates))
				for _, c := range candidates {
					boost := ComputeKeywordBoost(cleanQuery, c)
					if boost <= 0 {
						continue
					}
					scoredList = append(scoredList, ScoredFAQ{
						Document:     c,
						KeywordBoost: boost,
						HybridScore:  boost,
					})
				}

				sort.Slice(scoredList, func(i, j int) bool {
					return scoredList[i].HybridScore > scoredList[j].HybridScore
				})

				resCount := limit
				if len(scoredList) < resCount {
					resCount = len(scoredList)
				}
				result := make([]models.FAQDocument, resCount)
				for i := 0; i < resCount; i++ {
					result[i] = scoredList[i].Document
				}
				return result, nil
			}
		}
	}

	// Do not return random FAQ documents when no match meets relevance criteria
	return nil, nil
}

// AskFAQ generates an AI-grounded response based on system knowledge base
func (s *FAQRagService) AskFAQ(ctx context.Context, userQuestion string) (*FAQAnswerResponse, error) {
	cleanQuestion := strings.TrimSpace(userQuestion)
	if cleanQuestion == "" {
		return &FAQAnswerResponse{
			Answer:  "Dạ toan6789.vn xin chào bạn! Bạn vui lòng nhập câu hỏi để mình hỗ trợ nhé.",
			Sources: nil,
		}, nil
	}

	// 1. Retrieve relevant FAQs from knowledge base
	docs, err := s.SearchRelevantDocuments(cleanQuestion, 3)
	if err != nil {
		log.Printf("[FAQ RAG] Error searching documents: %v", err)
	}

	var sources []FAQSearchResult
	for _, doc := range docs {
		sources = append(sources, FAQSearchResult{
			ID:       doc.ID.String(),
			Question: doc.Question,
			Answer:   doc.Answer,
			Category: doc.Category,
		})
	}

	// If no documents found in knowledge base
	if len(docs) == 0 {
		return &FAQAnswerResponse{
			Answer:  "Dạ hiện tại toan6789.vn chưa tìm thấy thông tin chính thức phù hợp với câu hỏi của bạn. Bạn vui lòng liên hệ trực tiếp qua kênh hỗ trợ hoặc Telegram @toan6789_bot để được giải đáp chi tiết ạ!",
			Sources: nil,
		}, nil
	}

	// 2. Synthesize context for Gemini
	var contextBuilder strings.Builder
	for i, doc := range docs {
		contextBuilder.WriteString(fmt.Sprintf("%d. Câu hỏi thường gặp: %s\n   Nội dung giải đáp: %s\n\n", i+1, doc.Question, doc.Answer))
	}

	prompt := fmt.Sprintf(`Vai trò: Bạn là Trợ lý AI học tập thông minh và thân thiện của nền tảng toan6789.vn (Hệ thống luyện thi Toán THCS chuyên sâu Lớp 5 - 9).
Nhiệm vụ: Trả lời câu hỏi của người dùng dựa TRỰC TIẾP và CHUẨN XÁC vào các tài liệu tham khảo chính thức của toan6789.vn dưới đây.

Quy tắc ứng xử:
1. Luôn giữ thái độ lễ phép, nhã nhặn, xưng "Dạ toan6789.vn xin giải đáp..." hoặc "Dạ toan6789.vn xin gửi tới bạn thông tin...".
2. Đi thẳng vào trọng tâm, giải thích ngắn gọn, súc tích, dễ hiểu. Định dạng danh sách nếu có nhiều bước.
3. Chỉ trả lời dựa trên tài liệu được cung cấp. Không bịa đặt giá tiền hay tính năng không có. Nếu câu hỏi không có trong tài liệu, hãy lịch sự thông báo và hướng dẫn liên hệ Telegram @toan6789_bot.

TÀI LIỆU THAM KHẢO TỪ TOAN6789.VN:
%s

CÂU HỎI CỦA KHÁCH HÀNG:
%s`, contextBuilder.String(), cleanQuestion)

	// 3. Call Gemini via GlobalGeminiPool
	candidateModels := []string{"gemini-3.8-flash", "gemini-3.5-flash", "gemini-2.5-flash"}
	requestBody := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"role": "user",
				"parts": []map[string]interface{}{
					{"text": prompt},
				},
			},
		},
		"generationConfig": map[string]interface{}{
			"temperature":     0.2,
			"maxOutputTokens": 2048,
		},
	}

	bodyBytes, err := json.Marshal(requestBody)
	if err != nil {
		// Fallback to direct top answer if marshal fails
		return &FAQAnswerResponse{
			Answer:  "Dạ toan6789.vn xin gửi tới bạn thông tin liên quan nhất:\n\n" + docs[0].Answer,
			Sources: sources,
		}, nil
	}

	if utils.GlobalGeminiPool == nil || utils.GlobalGeminiPool.KeyCount() == 0 {
		utils.InitGlobalGeminiPool()
	}

	for _, currentModel := range candidateModels {
		if utils.GlobalGeminiPool == nil {
			break
		}

		resp, err := utils.GlobalGeminiPool.ExecuteWithRetry(func(currentKey string) (*http.Response, error) {
			apiUrl := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", currentModel, currentKey)
			httpReq, err := http.NewRequestWithContext(ctx, "POST", apiUrl, bytes.NewReader(bodyBytes))
			if err != nil {
				return nil, err
			}
			httpReq.Header.Set("Content-Type", "application/json")
			return s.client.Do(httpReq)
		})

		if err != nil {
			log.Printf("[FAQ RAG] Model %s failed: %v", currentModel, err)
			continue
		}

		respBody, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			log.Printf("[FAQ RAG] Model %s status %d", currentModel, resp.StatusCode)
			continue
		}

		var geminiResp struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}

		if err := json.Unmarshal(respBody, &geminiResp); err == nil && len(geminiResp.Candidates) > 0 && len(geminiResp.Candidates[0].Content.Parts) > 0 {
			aiAnswer := strings.TrimSpace(geminiResp.Candidates[0].Content.Parts[0].Text)
			if aiAnswer != "" {
				return &FAQAnswerResponse{
					Answer:  aiAnswer,
					Sources: sources,
				}, nil
			}
		}
	}

	// 4. Graceful Fallback: Return best matching FAQ direct answer
	return &FAQAnswerResponse{
		Answer:  "Dạ toan6789.vn xin gửi tới bạn thông tin liên quan nhất:\n\n" + docs[0].Answer,
		Sources: sources,
	}, nil
}
