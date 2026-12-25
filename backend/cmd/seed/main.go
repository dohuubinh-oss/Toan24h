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

	if err := seedBlogPosts(db); err != nil {
		return err
	}

	return nil
}

func seedBlogPosts(db *gorm.DB) error {
	now := time.Now()
	sample := models.BlogPost{
		Slug:         "5-meo-bam-may-casio-giai-nhanh-toan-9-thi-vao-10",
		Title:        "5 Mẹo bấm máy tính CASIO fx-580VN X giải nhanh Toán 9 ôn thi vào 10",
		Summary:      "Hướng dẫn kiểm tra nghiệm phương trình bậc hai, định lý Vi-et và kỹ thuật CALC khi rút gọn biểu thức chứa căn.",
		Content:      "Kỳ thi tuyển sinh vào lớp 10 môn Toán đòi hỏi học sinh vừa nắm chắc kiến thức tự luận vừa tối ưu thời gian làm bài.",
		PostType:     "standard",
		Category:     "Bi-Quyet-Thi",
		CoverImage:   "https://images.unsplash.com/photo-1635070041078-e363dbe005cb?auto=format&fit=crop&q=80&w=1200",
		AuthorName:   "ThS. Nguyễn Văn An",
		AuthorAvatar: "https://images.unsplash.com/photo-1534528741775-53994a69daeb?auto=format&fit=crop&q=80&w=200",
		AuthorRole:   "Tổ trưởng Chuyên môn Toán Toan6789",
		ReadTime:     "6 phút đọc",
		Featured:     true,
		Tags:         `["Casio fx-580VNX","Toán 9","Thi vào 10","Mẹo giải nhanh"]`,
		IsPublished:  true,
		PublishedAt:  &now,
	}

	var count int64
	if err := db.Model(&models.BlogPost{}).Where("slug = ?", sample.Slug).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		if err := db.Create(&sample).Error; err != nil {
			return err
		}
		log.Printf("[Seed] Created sample blog post %s", sample.Slug)
	}
	return nil
}
