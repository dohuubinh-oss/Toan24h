package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Question represents a detailed math question in the system.
type Question struct {
	ID              uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	ParentID        *uuid.UUID     `gorm:"type:uuid;index;index:idx_question_parent_grade_cate,priority:1" json:"parentId,omitempty"` // Dùng cho 'group' (Câu hỏi con tham chiếu câu hỏi cha)
	SubQuestions    []Question     `gorm:"foreignKey:ParentID;constraint:OnDelete:CASCADE" json:"subQuestions,omitempty"` // Dùng cho 'group' để tự động nạp các câu con

	GgDrive         string         `gorm:"type:text;column:gg_drive" json:"gg_drive"` // Link Google Drive gốc
	BookName        string         `gorm:"-" json:"bookName,omitempty"`               // Backward compatibility
	Cate            string         `gorm:"type:varchar(50);not null;default:'exam';index;index:idx_question_parent_grade_cate,priority:3" json:"cate"` // 'exam', 'practice', or 'theory'
	TypeQuestion    string         `gorm:"type:varchar(20);not null" json:"typeQuestion"` // 'group', 'single'
	Content         string         `gorm:"type:text;not null" json:"content"`
	DiagramSvg      string         `gorm:"type:text;column:diagram_svg" json:"diagram_svg,omitempty"` // Hình vẽ minh họa SVG hoặc URL ảnh
	Type            string         `gorm:"type:varchar(50);not null" json:"type"`         // 'Trắc nghiệm', 'Tự luận'
	
	Grade           int            `gorm:"not null;index;index:idx_question_parent_grade_cate,priority:2" json:"grade"`
	Topic           string         `gorm:"type:varchar(255);not null;index" json:"topic"`
	DifficultyLevel string         `gorm:"type:varchar(50);not null;index" json:"difficultyLevel"`
	DifficultyPoint float32        `gorm:"not null" json:"difficultyPoint"`
	Point           float32        `gorm:"not null" json:"point"`
	
	Tags            string         `gorm:"type:jsonb" json:"tags"`    // JSON array of strings
	Options         string         `gorm:"type:jsonb" json:"options"` // JSON array of options (LaTeX)
	CorrectAnswer   string         `gorm:"type:text" json:"correctAnswer"`
	
	SolutionGuide   string         `gorm:"type:text;not null" json:"solutionGuide"`
	Hint            string         `gorm:"type:text" json:"hint"`
	ShortAnswer     string         `gorm:"type:text;column:short_answer" json:"shortAnswer,omitempty"`
	QuickSolveTips  string         `gorm:"-" json:"quickSolveTips,omitempty"`
	GeneralMethod   string         `gorm:"type:text" json:"generalMethod"`
	Mistakes        string         `gorm:"type:text" json:"mistakes"`

	IsReported      bool           `gorm:"default:false;index" json:"isReported"`
	ReportMessage   string         `gorm:"type:text" json:"reportMessage"`

	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

func (q *Question) BeforeCreate(tx *gorm.DB) (err error) {
	if q.ID == uuid.Nil {
		q.ID = uuid.New()
	}
	if q.GgDrive == "" && q.BookName != "" {
		q.GgDrive = q.BookName
	}
	if q.ShortAnswer == "" && q.QuickSolveTips != "" {
		q.ShortAnswer = q.QuickSolveTips
	} else if q.QuickSolveTips == "" && q.ShortAnswer != "" {
		q.QuickSolveTips = q.ShortAnswer
	}
	return
}

func (q *Question) BeforeUpdate(tx *gorm.DB) (err error) {
	if q.ShortAnswer == "" && q.QuickSolveTips != "" {
		q.ShortAnswer = q.QuickSolveTips
	} else if q.QuickSolveTips == "" && q.ShortAnswer != "" {
		q.QuickSolveTips = q.ShortAnswer
	}
	return
}

func (q *Question) AfterFind(tx *gorm.DB) (err error) {
	if q.BookName == "" {
		q.BookName = q.GgDrive
	}
	if q.QuickSolveTips == "" && q.ShortAnswer != "" {
		q.QuickSolveTips = q.ShortAnswer
	} else if q.ShortAnswer == "" && q.QuickSolveTips != "" {
		q.ShortAnswer = q.QuickSolveTips
	}
	return
}
