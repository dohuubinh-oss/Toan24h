package handlers

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/modeptrai/exam-model-backend/internal/services"
	"github.com/modeptrai/exam-model-backend/internal/utils"
)

const (
	maxMobileUploadFilesPerReq  = 5
	maxMobileUploadsPerSession  = 5
	maxMobileOCRPagesPerSession = 10
	maxMobileUploadFileSize     = 10 * 1024 * 1024
)

var validSessionIDRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

type TextExtractorFunc func(fileBytes []byte, mimeType string) (*services.OCRResult, error)

type MobileUploadHandler struct {
	store     services.MobileUploadStore
	extractor TextExtractorFunc
}

func NewMobileUploadHandler() *MobileUploadHandler {
	return NewMobileUploadHandlerWithStore(services.DefaultMobileUploadStore())
}

// NewMobileUploadHandlerWithStore creates a MobileUploadHandler with an explicit session store.
func NewMobileUploadHandlerWithStore(store services.MobileUploadStore) *MobileUploadHandler {
	if store == nil {
		store = services.DefaultMobileUploadStore()
	}
	return &MobileUploadHandler{
		store:     store,
		extractor: services.ExtractTextFromImageWithGemini,
	}
}

func (h *MobileUploadHandler) getStore() services.MobileUploadStore {
	if h.store == nil {
		h.store = services.DefaultMobileUploadStore()
	}
	return h.store
}

// SetExtractor cho phép mock extractor phục vụ unit test
func (h *MobileUploadHandler) SetExtractor(fn TextExtractorFunc) {
	h.extractor = fn
}

type createMobileUploadSessionRequest struct {
	UploadType string `json:"uploadType"`
}

// CreateUploadSession registers a new QR upload session bound to an authenticated user.
func (h *MobileUploadHandler) CreateUploadSession(c *gin.Context) {
	userID, err := utils.GetUserIDString(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var req createMobileUploadSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dữ liệu yêu cầu không hợp lệ"})
		return
	}

	uploadType := req.UploadType
	if uploadType == "" {
		uploadType = "ocr"
	}
	if uploadType != "ocr" && uploadType != "diagram" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Loại tải lên không hợp lệ (chỉ hỗ trợ 'ocr' hoặc 'diagram')"})
		return
	}

	sessionID, err := services.GenerateMobileUploadSessionID()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không thể tạo phiên tải lên"})
		return
	}

	now := time.Now()
	session := services.MobileUploadSession{
		SessionID:  sessionID,
		UserID:     userID,
		UploadType: uploadType,
		Status:     "waiting",
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	if err := h.getStore().Save(c.Request.Context(), session, services.MobileUploadSessionTTL); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không thể lưu phiên tải lên"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"sessionId":  sessionID,
		"uploadType": uploadType,
		"expiresIn":  int(services.MobileUploadSessionTTL.Seconds()),
	})
}

func remainingSessionTTL(createdAt time.Time) time.Duration {
	rem := services.MobileUploadSessionTTL - time.Since(createdAt)
	if rem < time.Second {
		return time.Second
	}
	return rem
}

func extractUploadFiles(c *gin.Context) ([]*multipart.FileHeader, error) {
	form, err := c.MultipartForm()
	if err == nil && form != nil {
		if files, ok := form.File["files"]; ok && len(files) > 0 {
			return files, nil
		}
		if files, ok := form.File["file"]; ok && len(files) > 0 {
			return files, nil
		}
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		return nil, err
	}
	_ = file.Close()
	return []*multipart.FileHeader{header}, nil
}

func readAndValidateUploadImage(header *multipart.FileHeader) ([]byte, error) {
	if header.Size > maxMobileUploadFileSize {
		return nil, errors.New("File ảnh vượt quá dung lượng tối đa 10MB")
	}

	file, err := header.Open()
	if err != nil {
		return nil, errors.New("Lỗi khi mở file ảnh")
	}
	fileBytes, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil {
		return nil, errors.New("Lỗi khi đọc file ảnh")
	}

	if err := utils.ValidateImageBytes(fileBytes, utils.DefaultImageValidationOptions); err != nil {
		return nil, fmt.Errorf("Định dạng ảnh không hợp lệ: %w", err)
	}
	return fileBytes, nil
}

func (h *MobileUploadHandler) UploadFromMobile(c *gin.Context) {
	sessionID := c.Param("sessionId")
	if sessionID == "" || !validSessionIDRegex.MatchString(sessionID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Mã sessionId không hợp lệ"})
		return
	}

	ctx := c.Request.Context()
	store := h.getStore()

	// 1. Chỉ chấp nhận phiên đã được khởi tạo trước bởi người dùng đăng nhập
	session, found, err := store.Get(ctx, sessionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không thể kiểm tra phiên làm việc"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "Phiên làm việc không tồn tại hoặc đã hết hạn (10 phút). Vui lòng quét lại mã QR trên máy tính."})
		return
	}
	if time.Since(session.CreatedAt) > services.MobileUploadSessionTTL {
		_ = store.Delete(ctx, sessionID)
		c.JSON(http.StatusGone, gin.H{"error": "Phiên làm việc đã hết hạn (10 phút). Vui lòng quét lại mã QR trên máy tính."})
		return
	}

	// 2. Giới hạn số lượt upload trên mỗi phiên
	if session.UploadCount >= maxMobileUploadsPerSession {
		c.JSON(http.StatusTooManyRequests, gin.H{
			"error": "Phiên này đã vượt quá số lượt tải lên tối đa (5 lượt). Vui lòng tạo mã QR mới.",
		})
		return
	}

	// 3. Đọc danh sách file tải lên
	fileHeaders, err := extractUploadFiles(c)
	if err != nil || len(fileHeaders) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Không tìm thấy file ảnh"})
		return
	}
	if len(fileHeaders) > maxMobileUploadFilesPerReq {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Chỉ được gửi tối đa 5 trang ảnh cùng lúc"})
		return
	}

	// Chốt uploadType theo phiên đã lưu trên server, không cho client tự đổi sang OCR
	uploadType := session.UploadType
	if uploadType == "" {
		uploadType = "ocr"
	}

	if uploadType == "diagram" {
		fileBytes, err := readAndValidateUploadImage(fileHeaders[0])
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		tempDir := filepath.Join(".", "uploads", "temp")
		if err := os.MkdirAll(tempDir, 0755); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Không thể tạo thư mục lưu trữ ảnh tạm"})
			return
		}

		sanitizedBytes, err := utils.SanitizeAndCompressImage(fileBytes, 1920)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Dữ liệu ảnh hình vẽ không hợp lệ hoặc chứa mã độc: " + err.Error()})
			return
		}

		safeSessionID := filepath.Base(sessionID)
		fileName := fmt.Sprintf("%s_diagram.jpg", safeSessionID)
		filePath := filepath.Join(tempDir, fileName)
		if err := os.WriteFile(filePath, sanitizedBytes, 0644); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Lỗi khi lưu file ảnh hình vẽ"})
			return
		}

		diagramURL := fmt.Sprintf("/uploads/temp/%s", fileName)
		session.DiagramURL = diagramURL
		session.UploadType = "diagram"
		session.PageCount = 1
		session.UploadCount++
		session.Status = "completed"
		session.UpdatedAt = time.Now()

		if err := store.Save(ctx, session, remainingSessionTTL(session.CreatedAt)); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Không thể lưu trạng thái phiên"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"message":    "Tải ảnh hình vẽ thành công",
			"diagramUrl": diagramURL,
			"uploadType": "diagram",
		})
		return
	}

	// 4. Giới hạn tổng số trang OCR trên mỗi phiên
	if session.PageCount+len(fileHeaders) > maxMobileOCRPagesPerSession {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Tổng số trang nhận dạng vượt quá giới hạn 10 trang cho mỗi mã QR.",
		})
		return
	}

	for _, header := range fileHeaders {
		fileBytes, err := readAndValidateUploadImage(header)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		mimeType := http.DetectContentType(fileBytes)
		result, err := h.extractor(fileBytes, mimeType)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Đã xảy ra lỗi trong quá trình nhận dạng ảnh"})
			return
		}

		session.PageCount++
		if session.Text == "" {
			session.Text = result.Text
		} else {
			session.Text = fmt.Sprintf("%s\n\n--- Trang %d ---\n\n%s", session.Text, session.PageCount, result.Text)
		}
	}

	session.UploadCount++
	session.UpdatedAt = time.Now()
	session.Status = "completed"

	if err := store.Save(ctx, session, remainingSessionTTL(session.CreatedAt)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không thể lưu kết quả nhận dạng"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":   "Upload và nhận dạng thành công",
		"text":      session.Text,
		"pageCount": session.PageCount,
	})
}

func (h *MobileUploadHandler) CheckUploadStatus(c *gin.Context) {
	currentUID, err := utils.GetUserIDString(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	sessionID := c.Param("sessionId")
	if sessionID == "" || !validSessionIDRegex.MatchString(sessionID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Mã sessionId không hợp lệ"})
		return
	}

	ctx := c.Request.Context()
	store := h.getStore()

	session, found, err := store.Get(ctx, sessionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không thể kiểm tra trạng thái phiên"})
		return
	}
	if !found {
		c.JSON(http.StatusOK, gin.H{
			"status":  "expired",
			"message": "Phiên làm việc đã hết hạn hoặc không tồn tại",
		})
		return
	}

	if session.UserID != "" && session.UserID != currentUID {
		c.JSON(http.StatusForbidden, gin.H{"error": "Bạn không có quyền truy cập phiên tải lên này"})
		return
	}

	if time.Since(session.CreatedAt) > services.MobileUploadSessionTTL {
		_ = store.Delete(ctx, sessionID)
		c.JSON(http.StatusOK, gin.H{
			"status":  "expired",
			"message": "Phiên làm việc đã hết hạn (10 phút)",
		})
		return
	}

	if session.Status != "completed" {
		c.JSON(http.StatusOK, gin.H{
			"status": "waiting",
		})
		return
	}

	// Delete once consumed so it doesn't trigger multiple times
	_ = store.Delete(ctx, sessionID)

	c.JSON(http.StatusOK, gin.H{
		"status":     "completed",
		"text":       session.Text,
		"diagramUrl": session.DiagramURL,
		"uploadType": session.UploadType,
		"pageCount":  session.PageCount,
	})
}
