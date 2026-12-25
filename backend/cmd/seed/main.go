package main

import (
	"log"
	"time"

	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/modeptrai/exam-model-backend/internal/models"
	"gorm.io/gorm"
)

func main() {
	if err := config.LoadConfig(); err != nil {
		log.Fatalf("Config error: %v", err)
	}

	if err := config.ConnectDB(config.Env.DBDSN); err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}

	if err := seedDefaults(config.DB); err != nil {
		log.Fatalf("Seed failed: %v", err)
	}

	log.Println("Database seed completed successfully.")
}

func seedDefaults(db *gorm.DB) error {
	voucherExpiresAt := time.Date(2026, 12, 31, 23, 59, 59, 0, time.Local)
	promoCodes := []string{"CHAOMUNG1M", "VIP1THANG"}

	for _, code := range promoCodes {
		var count int64
		if err := db.Model(&models.Voucher{}).Where("code = ?", code).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			if err := db.Create(&models.Voucher{
				Code:       code,
				FreeMonths: 1,
				MaxUses:    0,
				ExpiresAt:  &voucherExpiresAt,
				IsActive:   true,
			}).Error; err != nil {
				return err
			}
			log.Printf("[Seed] Created promo voucher %s", code)
		} else {
			if err := db.Model(&models.Voucher{}).Where("code = ?", code).Update("expires_at", &voucherExpiresAt).Error; err != nil {
				return err
			}
		}
	}

	if err := db.Model(&models.User{}).Where("role IN ?", []string{"admin", "teacher"}).Update("is_verified", true).Error; err != nil {
		return err
	}

	return nil
}
