package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AuditLog records security and anti-cheat audit events during exams.
type AuditLog struct {
	ID           uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"userId"`
	ExamID       *uuid.UUID `gorm:"type:uuid;index" json:"examId,omitempty"`
	SubmissionID *uuid.UUID `gorm:"type:uuid;index" json:"submissionId,omitempty"`
	EventType    string     `gorm:"type:varchar(64);not null;index" json:"eventType"`
	Level        int        `gorm:"not null;default:0" json:"level"`
	MetaData     string     `gorm:"type:jsonb;default:'{}'" json:"metaData,omitempty"`
	CreatedAt    time.Time  `gorm:"default:CURRENT_TIMESTAMP;index" json:"createdAt"`
}

func (a *AuditLog) BeforeCreate(tx *gorm.DB) (err error) {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	if a.MetaData == "" {
		a.MetaData = "{}"
	}
	return
}
