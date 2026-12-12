package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/modeptrai/exam-model-backend/internal/models"
	"gorm.io/gorm"
)

type VoucherHandler struct {
	db *gorm.DB
}

func NewVoucherHandler(db *gorm.DB) *VoucherHandler {
	return &VoucherHandler{db: db}
}

type CreateVoucherRequest struct {
	Code            string     `json:"code" binding:"required"`
	FreeMonths      int        `json:"freeMonths"`
	DiscountPercent int        `json:"discountPercent"`
	MaxUses         int        `json:"maxUses"`
	ExpiresAt       *time.Time `json:"expiresAt"`
	IsActive        *bool      `json:"isActive"`
}

// CreateVoucher xử lý tạo mã khuyến mãi mới (Admin & Teacher)
func (h *VoucherHandler) CreateVoucher(c *gin.Context) {
	var req CreateVoucherRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dữ liệu không hợp lệ: " + err.Error()})
		return
	}

	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if code == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Mã khuyến mãi không được để trống"})
		return
	}

	// Kiểm tra mã đã tồn tại chưa
	var existing models.Voucher
	if err := h.db.Where("code = ?", code).First(&existing).Error; err == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Mã khuyến mãi này đã tồn tại"})
		return
	}

	maxUses := req.MaxUses
	if maxUses <= 0 {
		maxUses = 100 // Default 100 lượt
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	voucher := models.Voucher{
		Code:            code,
		FreeMonths:      req.FreeMonths,
		DiscountPercent: req.DiscountPercent,
		MaxUses:         maxUses,
		ExpiresAt:       req.ExpiresAt,
		IsActive:        isActive,
	}

	if err := h.db.Create(&voucher).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không thể tạo mã khuyến mãi: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Tạo mã khuyến mãi thành công",
		"voucher": voucher,
	})
}

// GetVouchers lấy danh sách mã khuyến mãi (Admin & Teacher)
func (h *VoucherHandler) GetVouchers(c *gin.Context) {
	role := c.GetString("userRole")

	var vouchers []models.Voucher
	query := h.db.Order("created_at desc")

	switch role {
	case "admin", "teacher":
		if err := query.Find(&vouchers).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "Bạn không có quyền truy cập danh sách mã"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"vouchers": vouchers})
}
