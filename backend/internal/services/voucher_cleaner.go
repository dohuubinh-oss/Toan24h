package services

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/modeptrai/exam-model-backend/internal/models"
	"gorm.io/gorm"
)

// IsVoucherExpired kiểm tra xem voucher đã hết hạn chưa
func IsVoucherExpired(v *models.Voucher, now time.Time) bool {
	if v == nil || v.ExpiresAt == nil {
		return false
	}
	return now.After(*v.ExpiresAt)
}

// CleanExpiredVouchers tìm và xóa triệt để các voucher đã quá hạn sử dụng khỏi CSDL
func CleanExpiredVouchers(db *gorm.DB) (int64, error) {
	if db == nil {
		return 0, nil
	}

	now := time.Now()
	result := db.Where("expires_at IS NOT NULL AND expires_at < ?", now).Delete(&models.Voucher{})
	if result.Error != nil {
		return 0, result.Error
	}

	// Tự động xóa vĩnh viễn mã băm đối chiếu ưu đãi đã hết hạn 12 tháng (Luật BVDLCN 2025)
	_ = db.Where("expires_at < ?", now).Delete(&models.DeletedAccountPromoHash{}).Error

	return result.RowsAffected, nil
}

// RunVoucherCleanupJob runs CleanExpiredVouchers under a distributed Redis lock.
func RunVoucherCleanupJob(ctx context.Context, db *gorm.DB, locker CronLocker) (int64, bool, error) {
	var deleted int64
	executed, err := RunWithPeriodLock(ctx, locker, VoucherCleanupLockKey(), 10*time.Minute, func() error {
		count, cleanErr := CleanExpiredVouchers(db)
		deleted = count
		return cleanErr
	})
	return deleted, executed, err
}

// StartVoucherCleanupWorker khởi chạy goroutine định kỳ dọn dẹp các voucher hết hạn
func StartVoucherCleanupWorker(ctx context.Context, wg *sync.WaitGroup, db *gorm.DB, interval time.Duration) {
	if db == nil {
		log.Println("[VOUCHER CRON ERROR] StartVoucherCleanupWorker skipped: db is nil")
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if wg != nil {
		wg.Add(1)
	}
	go func() {
		if wg != nil {
			defer wg.Done()
		}
		log.Printf("[VOUCHER CRON] Worker started with interval %v", interval)

		// Chạy ngay 1 lần khi server khởi động (có Redis lock tránh trùng giữa nhiều instance)
		if deleted, executed, err := RunVoucherCleanupJob(ctx, db, DefaultCronLocker()); err == nil && executed && deleted > 0 {
			log.Printf("[VOUCHER CRON] Initial cleanup deleted %d expired vouchers", deleted)
		}

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				deleted, executed, err := RunVoucherCleanupJob(ctx, db, DefaultCronLocker())
				if err != nil {
					log.Printf("[VOUCHER CRON ERROR] Failed to clean expired vouchers: %v", err)
				} else if !executed {
					log.Println("[VOUCHER CRON] Periodic cleanup skipped (locked by another instance).")
				} else if deleted > 0 {
					log.Printf("[VOUCHER CRON] Deleted %d expired vouchers", deleted)
				}
			}
		}
	}()
}
