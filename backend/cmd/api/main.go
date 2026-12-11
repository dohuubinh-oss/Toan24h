package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/modeptrai/exam-model-backend/internal/handlers"
	"github.com/modeptrai/exam-model-backend/internal/models"
	"github.com/modeptrai/exam-model-backend/internal/routes"
	"github.com/modeptrai/exam-model-backend/internal/services"
	"github.com/modeptrai/exam-model-backend/internal/utils"
)

func main() {
	log.Println("Starting Toan24h API Server...")

	// 1. Load config
	if err := config.LoadConfig(); err != nil {
		log.Fatalf("Config error: %v", err)
	}
	utils.InitGlobalGeminiPool()

	// Đồng bộ chế độ Gin từ file .env / environment (debug / release / test)
	if ginMode := os.Getenv("GIN_MODE"); ginMode != "" {
		gin.SetMode(ginMode)
	}

	// 2. Connect Database & Run Unified Auto Migration (Fail Fast if error)
	if err := config.ConnectDB(config.Env.DBDSN); err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}

	// 2.1. Cấp mã giới thiệu GT... cho tài khoản Admin, Teacher cũ chưa có mã
	if migratedCount, err := services.MigrateExistingAffiliateCodes(config.DB); err != nil {
		log.Printf("[MIGRATION WARNING] Failed to migrate partner referral codes: %v", err)
	} else if migratedCount > 0 {
		log.Printf("[MIGRATION] Successfully generated GT referral codes for %d users", migratedCount)
	}

	// Khởi tạo mã khuyến mãi 1 tháng VIP cho học sinh mới có thời hạn tháng 10, 11, 12 năm 2026 (Hết hạn 31/12/2026)
	voucherExpiresAt := time.Date(2026, 12, 31, 23, 59, 59, 0, time.Local)
	var countVoucher int64
	config.DB.Model(&models.Voucher{}).Where("code = ?", "CHAOMUNG1M").Count(&countVoucher)
	if countVoucher == 0 {
		config.DB.Create(&models.Voucher{
			Code:       "CHAOMUNG1M",
			FreeMonths: 1,
			MaxUses:    0, // 0 = Không giới hạn lượt sử dụng
			ExpiresAt:  &voucherExpiresAt,
			IsActive:   true,
		})
	} else {
		config.DB.Model(&models.Voucher{}).Where("code = ?", "CHAOMUNG1M").Update("expires_at", &voucherExpiresAt)
	}

	config.DB.Model(&models.Voucher{}).Where("code = ?", "VIP1THANG").Count(&countVoucher)
	if countVoucher == 0 {
		config.DB.Create(&models.Voucher{
			Code:       "VIP1THANG",
			FreeMonths: 1,
			MaxUses:    0,
			ExpiresAt:  &voucherExpiresAt,
			IsActive:   true,
		})
	} else {
		config.DB.Model(&models.Voucher{}).Where("code = ?", "VIP1THANG").Update("expires_at", &voucherExpiresAt)
	}

	// Đảm bảo các tài khoản admin/teacher có sẵn luôn được kích hoạt email
	config.DB.Model(&models.User{}).Where("role IN ?", []string{"admin", "teacher"}).Update("is_verified", true)

	// 3. Connect Redis (Fail Fast if error)
	if err := config.ConnectRedis(config.Env.RedisURL); err != nil {
		log.Fatalf("Redis connection failed: %v", err)
	}

	// 4. Start Background Cronjobs & Workers (chỉ chạy sau khi DB & Redis đã kết nối thành công)
	services.StartCronJobs(config.DB)
	services.StartVoucherCleanupWorker(config.DB, 30*24*time.Hour)
	services.StartGradingWorkers(5, handlers.ProcessExamGrading)
	services.StartCheatEventWorkers(config.DB, 2*time.Second, 100)
	services.StartTelegramBotPoller(config.DB)

	go func() {
		faqRag := services.NewFAQRagService(config.DB)
		bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if _, err := faqRag.BackfillMissingFAQEmbeddings(bgCtx); err != nil {
			log.Printf("[FAQ RAG] Background backfill warning: %v", err)
		}
	}()

	// 5. Khởi động Web Server (Gin)
	r := routes.SetupRouter()
	log.Println("Server running on port 8080...")
	if err := r.Run(":8080"); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
