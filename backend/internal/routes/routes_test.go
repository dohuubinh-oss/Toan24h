package routes_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/modeptrai/exam-model-backend/internal/routes"
	"github.com/stretchr/testify/assert"
)

func TestSetupRouter_DoesNotPanicAndProtectsMobileUploadRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var r *gin.Engine
	assert.NotPanics(t, func() {
		r = routes.SetupRouter()
		assert.NotNil(t, r)
	})

	// 1. Session creation endpoint requires auth (401)
	reqCreate, _ := http.NewRequest("POST", "/api/v1/mobile-upload/sessions", strings.NewReader(`{"uploadType":"ocr"}`))
	reqCreate.Header.Set("Content-Type", "application/json")
	wCreate := httptest.NewRecorder()
	r.ServeHTTP(wCreate, reqCreate)
	assert.Equal(t, http.StatusUnauthorized, wCreate.Code)

	// 2. Polling status endpoint requires auth (401)
	reqStatus, _ := http.NewRequest("GET", "/api/v1/mobile-upload/some-session-id", nil)
	wStatus := httptest.NewRecorder()
	r.ServeHTTP(wStatus, reqStatus)
	assert.Equal(t, http.StatusUnauthorized, wStatus.Code)

	// 3. Public mobile upload endpoint rejects uncreated sessionId (404)
	reqUpload, _ := http.NewRequest("POST", "/api/v1/mobile-upload/forged-session-id", nil)
	wUpload := httptest.NewRecorder()
	r.ServeHTTP(wUpload, reqUpload)
	assert.Equal(t, http.StatusNotFound, wUpload.Code)
}
