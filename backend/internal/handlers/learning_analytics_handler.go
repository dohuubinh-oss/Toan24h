package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/services"
)

type LearningAnalyticsHandler struct {
	service *services.LearningAnalyticsService
}

func NewLearningAnalyticsHandler(service *services.LearningAnalyticsService) *LearningAnalyticsHandler {
	return &LearningAnalyticsHandler{service: service}
}

func parseUserUUID(c *gin.Context) (uuid.UUID, bool) {
	raw, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return uuid.Nil, false
	}
	str, ok := raw.(string)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid user context"})
		return uuid.Nil, false
	}
	id, err := uuid.Parse(str)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid user id"})
		return uuid.Nil, false
	}
	return id, true
}

func parsePositiveQueryInt(c *gin.Context, key string, defaultVal int) int {
	v := c.Query(key)
	if v == "" {
		return defaultVal
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return defaultVal
	}
	return n
}

// RecordAttempts ghi nhận batch sự kiện làm bài của học sinh đang đăng nhập.
func (h *LearningAnalyticsHandler) RecordAttempts(c *gin.Context) {
	userID, ok := parseUserUUID(c)
	if !ok {
		return
	}
	var req struct {
		Events []services.AttemptEventInput `json:"events" binding:"required,min=1,max=200"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.service.RecordAttempts(c.Request.Context(), userID, req.Events); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to record attempt events"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"recorded": len(req.Events)})
}

// GetMyWeakPoints trả về top dạng bài yếu và error_tag phổ biến nhất.
func (h *LearningAnalyticsHandler) GetMyWeakPoints(c *gin.Context) {
	userID, ok := parseUserUUID(c)
	if !ok {
		return
	}
	days := parsePositiveQueryInt(c, "days", 30)
	limit := parsePositiveQueryInt(c, "limit", 5)

	items, err := h.service.GetWeakPoints(c.Request.Context(), userID, days, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compute weak points"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetMyErrorPatterns phân loại mẫu lỗi (knowledge_gap / careless / hint_dependent / mastered).
func (h *LearningAnalyticsHandler) GetMyErrorPatterns(c *gin.Context) {
	userID, ok := parseUserUUID(c)
	if !ok {
		return
	}
	days := parsePositiveQueryInt(c, "days", 30)

	items, err := h.service.GetErrorPatterns(c.Request.Context(), userID, days)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compute error patterns"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetMyHintDependency trả về chỉ số phụ thuộc gợi ý (HDI) theo dạng bài.
func (h *LearningAnalyticsHandler) GetMyHintDependency(c *gin.Context) {
	userID, ok := parseUserUUID(c)
	if !ok {
		return
	}

	items, err := h.service.GetHintDependency(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compute hint dependency"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetMyParentReport trả về báo cáo tổng hợp tuần/tháng/3 tháng cho phụ huynh.
func (h *LearningAnalyticsHandler) GetMyParentReport(c *gin.Context) {
	userID, ok := parseUserUUID(c)
	if !ok {
		return
	}
	period := c.DefaultQuery("period", "month")

	report, err := h.service.GetParentReport(c.Request.Context(), userID, period)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to build parent report"})
		return
	}
	c.JSON(http.StatusOK, report)
}

// GetBottlenecks (Admin/Teacher) phát hiện câu hỏi có tỷ lệ sai bất thường trên diện rộng.
func (h *LearningAnalyticsHandler) GetBottlenecks(c *gin.Context) {
	days := parsePositiveQueryInt(c, "days", 30)
	minUsers := parsePositiveQueryInt(c, "min_users", 30)

	items, err := h.service.DetectBottlenecks(c.Request.Context(), days, minUsers)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to detect bottlenecks"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
