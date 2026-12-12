package routes_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/routes"
	"github.com/modeptrai/exam-model-backend/internal/utils"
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

func TestSetupRouter_VoucherRoutesRequireStaffRole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := routes.SetupRouter()

	studentToken, err := utils.GenerateAccessToken(uuid.New(), "student", "9")
	assert.NoError(t, err)

	for _, tc := range []struct {
		method string
		path   string
	}{
		{"GET", "/api/v1/vouchers"},
		{"POST", "/api/v1/vouchers"},
	} {
		// Unauthenticated -> 401
		reqUnauth, _ := http.NewRequest(tc.method, tc.path, nil)
		wUnauth := httptest.NewRecorder()
		r.ServeHTTP(wUnauth, reqUnauth)
		assert.Equal(t, http.StatusUnauthorized, wUnauth.Code, tc.method+" "+tc.path)

		// Student role -> 403
		reqStudent, _ := http.NewRequest(tc.method, tc.path, nil)
		reqStudent.Header.Set("Authorization", "Bearer "+studentToken)
		wStudent := httptest.NewRecorder()
		r.ServeHTTP(wStudent, reqStudent)
		assert.Equal(t, http.StatusForbidden, wStudent.Code, tc.method+" "+tc.path)
	}
}
