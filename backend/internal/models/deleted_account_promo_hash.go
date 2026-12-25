package models

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DeletedAccountPromoHash stores an irreversible one-way SHA-256 hash of a deleted
// user's normalized email for 12 months solely to prevent repeated new-user promo abuse,
// in compliance with Luật Bảo vệ dữ liệu cá nhân 2025.
type DeletedAccountPromoHash struct {
	ID        uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	EmailHash string    `gorm:"type:varchar(64);uniqueIndex;not null" json:"emailHash"`
	ExpiresAt time.Time `gorm:"index;not null" json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}

// HashEmailForPromo normalizes an email and returns its lowercase hex SHA-256 digest.
func HashEmailForPromo(email string) string {
	normalized := strings.ToLower(strings.TrimSpace(email))
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// RecordDeletedAccountPromoHash upserts a 12-month one-way promo exclusion hash for a deleted email.
func RecordDeletedAccountPromoHash(db *gorm.DB, email string, now time.Time) error {
	if db == nil || strings.TrimSpace(email) == "" {
		return nil
	}
	entry := DeletedAccountPromoHash{
		EmailHash: HashEmailForPromo(email),
		ExpiresAt: now.AddDate(1, 0, 0),
	}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "email_hash"}},
		DoUpdates: clause.AssignmentColumns([]string{"expires_at"}),
	}).Create(&entry).Error
}

// HasActiveDeletedPromoHash returns true if the email has an unexpired promo-exclusion hash.
func HasActiveDeletedPromoHash(db *gorm.DB, email string, now time.Time) (bool, error) {
	if db == nil || strings.TrimSpace(email) == "" {
		return false, nil
	}
	var count int64
	err := db.Model(&DeletedAccountPromoHash{}).
		Where("email_hash = ? AND expires_at > ?", HashEmailForPromo(email), now).
		Count(&count).Error
	return count > 0, err
}
