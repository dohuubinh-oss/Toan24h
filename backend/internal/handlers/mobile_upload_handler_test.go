package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/handlers"
	"github.com/modeptrai/exam-model-backend/internal/middleware"
	"github.com/modeptrai/exam-model-backend/internal/services"
	"github.com/stretchr/testify/assert"
)

func mockExtractor(text string) handlers.TextExtractorFunc {
	return func(fileBytes []byte, mimeType string) (*services.OCRResult, error) {
		return &services.OCRResult{Text: text}, nil
	}
}

var validJpegHeader = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46, 0x00, 0x01}

func setupMobileUploadRouter(h *handlers.MobileUploadHandler, currentUserID string) *gin.Engine {
	r := gin.New()
	authMW := func(c *gin.Context) {
		uid := currentUserID
		if hdr := c.GetHeader("X-Test-User-ID"); hdr != "" {
			uid = hdr
		}
		if uid == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
			return
		}
		c.Set("userID", uid)
		c.Next()
	}

	r.POST("/api/v1/mobile-upload/sessions", authMW, h.CreateUploadSession)
	r.POST("/api/v1/mobile-upload/:sessionId", middleware.RateLimiter(5, time.Minute, "test-mobile-upload-ip"), h.UploadFromMobile)
	r.GET("/api/v1/mobile-upload/:sessionId", authMW, h.CheckUploadStatus)
	return r
}

func createSessionViaAPI(t *testing.T, r *gin.Engine, userID string, uploadType string) string {
	t.Helper()
	payload := `{}`
	if uploadType != "" {
		payload = `{"uploadType":"` + uploadType + `"}`
	}
	req, _ := http.NewRequest("POST", "/api/v1/mobile-upload/sessions", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if userID != "" {
		req.Header.Set("X-Test-User-ID", userID)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusCreated, w.Code)

	var res map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &res)
	assert.NoError(t, err)
	sid, _ := res["sessionId"].(string)
	assert.NotEmpty(t, sid)
	return sid
}

func buildMultipartImageRequest(t *testing.T, url string, content []byte) *http.Request {
	t.Helper()
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("file", "photo.jpg")
	_, _ = part.Write(content)
	_ = writer.Close()

	req, _ := http.NewRequest("POST", url, body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.RemoteAddr = "203.0.113.10:12345"
	return req
}

func TestMobileUpload_CreateSessionRequiresAuthAndValidType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	middleware.ResetLocalRateStoreForTest()
	h := handlers.NewMobileUploadHandlerWithStore(services.NewInMemoryMobileUploadStore())
	r := setupMobileUploadRouter(h, "")

	// 1. Unauthenticated -> 401
	reqUnauth, _ := http.NewRequest("POST", "/api/v1/mobile-upload/sessions", strings.NewReader(`{}`))
	wUnauth := httptest.NewRecorder()
	r.ServeHTTP(wUnauth, reqUnauth)
	assert.Equal(t, http.StatusUnauthorized, wUnauth.Code)

	// 2. Invalid uploadType -> 400
	userID := uuid.NewString()
	reqBadType, _ := http.NewRequest("POST", "/api/v1/mobile-upload/sessions", strings.NewReader(`{"uploadType":"evil"}`))
	reqBadType.Header.Set("Content-Type", "application/json")
	reqBadType.Header.Set("X-Test-User-ID", userID)
	wBadType := httptest.NewRecorder()
	r.ServeHTTP(wBadType, reqBadType)
	assert.Equal(t, http.StatusBadRequest, wBadType.Code)

	// 3. Valid creation defaults to ocr
	sid := createSessionViaAPI(t, r, userID, "")
	assert.GreaterOrEqual(t, len(sid), 32)
}

func TestMobileUpload_RejectsUnknownSessionWithoutCallingOCR(t *testing.T) {
	gin.SetMode(gin.TestMode)
	middleware.ResetLocalRateStoreForTest()
	h := handlers.NewMobileUploadHandlerWithStore(services.NewInMemoryMobileUploadStore())

	ocrCalled := false
	h.SetExtractor(func(fileBytes []byte, mimeType string) (*services.OCRResult, error) {
		ocrCalled = true
		return &services.OCRResult{Text: "should never run"}, nil
	})

	r := setupMobileUploadRouter(h, uuid.NewString())
	req := buildMultipartImageRequest(t, "/api/v1/mobile-upload/attacker-forged-session-123", validJpegHeader)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.False(t, ocrCalled, "OCR extractor must NEVER be called for uncreated sessionId")
}

func TestMobileUpload_IPRateLimitCannotBeBypassedByRotatingSessionID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	middleware.ResetLocalRateStoreForTest()
	h := handlers.NewMobileUploadHandlerWithStore(services.NewInMemoryMobileUploadStore())
	h.SetExtractor(mockExtractor("test ocr result"))

	userID := uuid.NewString()
	r := setupMobileUploadRouter(h, userID)

	// 5 uploads across 5 DIFFERENT valid sessions from the same IP -> allowed
	for i := 0; i < 5; i++ {
		sid := createSessionViaAPI(t, r, userID, "ocr")
		req := buildMultipartImageRequest(t, "/api/v1/mobile-upload/"+sid, validJpegHeader)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code, "Request %d should succeed", i+1)
	}

	// 6th upload with a BRAND NEW sessionId from the SAME IP -> blocked (429)
	sid6 := createSessionViaAPI(t, r, userID, "ocr")
	req6 := buildMultipartImageRequest(t, "/api/v1/mobile-upload/"+sid6, validJpegHeader)
	w6 := httptest.NewRecorder()
	r.ServeHTTP(w6, req6)

	assert.Equal(t, http.StatusTooManyRequests, w6.Code)
}

func TestMobileUpload_EnforcesServerSessionUploadType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	middleware.ResetLocalRateStoreForTest()
	h := handlers.NewMobileUploadHandlerWithStore(services.NewInMemoryMobileUploadStore())

	ocrCalled := false
	h.SetExtractor(func(fileBytes []byte, mimeType string) (*services.OCRResult, error) {
		ocrCalled = true
		return &services.OCRResult{Text: "ocr text"}, nil
	})

	userID := uuid.NewString()
	r := setupMobileUploadRouter(h, userID)

	// Session created strictly as "diagram"
	sid := createSessionViaAPI(t, r, userID, "diagram")

	// Even if attacker tries to force ?type=ocr, server enforces session.UploadType ("diagram")
	req := buildMultipartImageRequest(t, "/api/v1/mobile-upload/"+sid+"?type=ocr", []byte("not-a-valid-image-for-diagram"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Rejects invalid image bytes as diagram and NEVER runs OCR
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.False(t, ocrCalled, "diagram session must never execute OCR even if ?type=ocr is passed")
}

func TestMobileUpload_EnforcesMaxUploadsPerSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	middleware.ResetLocalRateStoreForTest()
	h := handlers.NewMobileUploadHandlerWithStore(services.NewInMemoryMobileUploadStore())
	h.SetExtractor(mockExtractor("page"))

	// Setup router without IP rate limit to isolate per-session upload cap
	r := gin.New()
	userID := uuid.NewString()
	authMW := func(c *gin.Context) {
		c.Set("userID", userID)
		c.Next()
	}
	r.POST("/api/v1/mobile-upload/sessions", authMW, h.CreateUploadSession)
	r.POST("/api/v1/mobile-upload/:sessionId", h.UploadFromMobile)

	sid := createSessionViaAPI(t, r, userID, "ocr")
	for i := 0; i < 5; i++ {
		req := buildMultipartImageRequest(t, "/api/v1/mobile-upload/"+sid, validJpegHeader)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	}

	// 6th upload on same session must be blocked
	req6 := buildMultipartImageRequest(t, "/api/v1/mobile-upload/"+sid, validJpegHeader)
	w6 := httptest.NewRecorder()
	r.ServeHTTP(w6, req6)
	assert.Equal(t, http.StatusTooManyRequests, w6.Code)
}

func TestMobileUpload_CheckStatusEnforcesOwnership(t *testing.T) {
	gin.SetMode(gin.TestMode)
	middleware.ResetLocalRateStoreForTest()
	h := handlers.NewMobileUploadHandlerWithStore(services.NewInMemoryMobileUploadStore())
	h.SetExtractor(mockExtractor("secret student solution"))

	ownerID := uuid.NewString()
	attackerID := uuid.NewString()
	r := setupMobileUploadRouter(h, "")

	sid := createSessionViaAPI(t, r, ownerID, "ocr")

	// Upload happens from mobile
	reqUpload := buildMultipartImageRequest(t, "/api/v1/mobile-upload/"+sid, validJpegHeader)
	wUpload := httptest.NewRecorder()
	r.ServeHTTP(wUpload, reqUpload)
	assert.Equal(t, http.StatusOK, wUpload.Code)

	// Unauthenticated GET -> 401
	reqUnauth, _ := http.NewRequest("GET", "/api/v1/mobile-upload/"+sid, nil)
	wUnauth := httptest.NewRecorder()
	r.ServeHTTP(wUnauth, reqUnauth)
	assert.Equal(t, http.StatusUnauthorized, wUnauth.Code)

	// Different authenticated user -> 403 Forbidden (cannot steal or delete session!)
	reqOther, _ := http.NewRequest("GET", "/api/v1/mobile-upload/"+sid, nil)
	reqOther.Header.Set("X-Test-User-ID", attackerID)
	wOther := httptest.NewRecorder()
	r.ServeHTTP(wOther, reqOther)
	assert.Equal(t, http.StatusForbidden, wOther.Code)

	// Legitimate owner -> 200 completed with solution text
	reqOwner, _ := http.NewRequest("GET", "/api/v1/mobile-upload/"+sid, nil)
	reqOwner.Header.Set("X-Test-User-ID", ownerID)
	wOwner := httptest.NewRecorder()
	r.ServeHTTP(wOwner, reqOwner)
	assert.Equal(t, http.StatusOK, wOwner.Code)

	var res map[string]interface{}
	_ = json.Unmarshal(wOwner.Body.Bytes(), &res)
	assert.Equal(t, "completed", res["status"])
	assert.Equal(t, "secret student solution", res["text"])
}

func TestMobileUpload_MagicBytesValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	middleware.ResetLocalRateStoreForTest()
	h := handlers.NewMobileUploadHandlerWithStore(services.NewInMemoryMobileUploadStore())
	h.SetExtractor(mockExtractor("fake ocr"))

	userID := uuid.NewString()
	r := setupMobileUploadRouter(h, userID)
	sid := createSessionViaAPI(t, r, userID, "ocr")

	req := buildMultipartImageRequest(t, "/api/v1/mobile-upload/"+sid, []byte("not a real image"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "không hợp lệ")
}

func TestMobileUpload_MultiPageAppend(t *testing.T) {
	gin.SetMode(gin.TestMode)
	middleware.ResetLocalRateStoreForTest()
	h := handlers.NewMobileUploadHandlerWithStore(services.NewInMemoryMobileUploadStore())
	count := 0
	h.SetExtractor(func(fileBytes []byte, mimeType string) (*services.OCRResult, error) {
		count++
		if count == 1 {
			return &services.OCRResult{Text: "Nội dung trang 1"}, nil
		}
		return &services.OCRResult{Text: "Nội dung trang 2"}, nil
	})

	userID := uuid.NewString()
	r := setupMobileUploadRouter(h, userID)
	sessionID := createSessionViaAPI(t, r, userID, "ocr")

	// Upload page 1
	req1 := buildMultipartImageRequest(t, "/api/v1/mobile-upload/"+sessionID, validJpegHeader)
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, req1)
	assert.Equal(t, http.StatusOK, rec1.Code)

	// Upload page 2
	req2 := buildMultipartImageRequest(t, "/api/v1/mobile-upload/"+sessionID, validJpegHeader)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	assert.Equal(t, http.StatusOK, rec2.Code)

	// Check status as owner
	reqStatus, _ := http.NewRequest("GET", "/api/v1/mobile-upload/"+sessionID, nil)
	reqStatus.Header.Set("X-Test-User-ID", userID)
	recStatus := httptest.NewRecorder()
	r.ServeHTTP(recStatus, reqStatus)
	assert.Equal(t, http.StatusOK, recStatus.Code)

	var res map[string]interface{}
	err := json.Unmarshal(recStatus.Body.Bytes(), &res)
	assert.NoError(t, err)
	assert.Equal(t, "completed", res["status"])
	assert.Equal(t, float64(2), res["pageCount"])
	assert.Contains(t, res["text"], "Nội dung trang 1")
	assert.Contains(t, res["text"], "--- Trang 2 ---")
	assert.Contains(t, res["text"], "Nội dung trang 2")
}

func TestMobileUpload_TTL_Expiry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	middleware.ResetLocalRateStoreForTest()
	store := services.NewInMemoryMobileUploadStore()
	h := handlers.NewMobileUploadHandlerWithStore(store)

	userID := uuid.NewString()
	r := setupMobileUploadRouter(h, userID)

	sessionID := "session-expired-123456"
	_ = store.Save(context.Background(), services.MobileUploadSession{
		SessionID:  sessionID,
		UserID:     userID,
		UploadType: "ocr",
		Status:     "waiting",
		CreatedAt:  time.Now().Add(-11 * time.Minute),
		UpdatedAt:  time.Now().Add(-11 * time.Minute),
	}, 10*time.Minute)

	req, _ := http.NewRequest("GET", "/api/v1/mobile-upload/"+sessionID, nil)
	req.Header.Set("X-Test-User-ID", userID)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var res map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	assert.Equal(t, "expired", res["status"])
}

func TestMobileUpload_InvalidSessionID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	middleware.ResetLocalRateStoreForTest()
	h := handlers.NewMobileUploadHandlerWithStore(services.NewInMemoryMobileUploadStore())

	userID := uuid.NewString()
	r := setupMobileUploadRouter(h, userID)

	invalidIDs := []string{
		"session..evil",
		"invalid session with spaces",
		"session!@#$",
		"session<script>",
		"a_very_long_session_id_that_exceeds_sixty_four_characters_long_limit_123456789",
	}

	for _, badID := range invalidIDs {
		reqPost, _ := http.NewRequest("POST", "/api/v1/mobile-upload/"+badID, nil)
		wPost := httptest.NewRecorder()
		r.ServeHTTP(wPost, reqPost)
		assert.Equal(t, http.StatusBadRequest, wPost.Code, "Expected 400 for bad POST sessionId: "+badID)

		reqGet, _ := http.NewRequest("GET", "/api/v1/mobile-upload/"+badID, nil)
		reqGet.Header.Set("X-Test-User-ID", userID)
		wGet := httptest.NewRecorder()
		r.ServeHTTP(wGet, reqGet)
		assert.Equal(t, http.StatusBadRequest, wGet.Code, "Expected 400 for bad GET sessionId: "+badID)
	}
}
