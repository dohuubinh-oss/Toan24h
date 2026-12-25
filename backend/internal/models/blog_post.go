package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type BlogPost struct {
	ID           uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Slug         string         `gorm:"type:varchar(255);uniqueIndex;not null" json:"slug"`
	Title        string         `gorm:"type:varchar(500);not null" json:"title"`
	Summary      string         `gorm:"type:text" json:"summary,omitempty"`
	Content      string         `gorm:"type:text;not null" json:"content"`
	PostType     string         `gorm:"type:varchar(32);not null;default:'standard'" json:"postType"`
	PlaylistData *string        `gorm:"type:jsonb" json:"playlistData,omitempty"`
	Category     string         `gorm:"type:varchar(64);not null;index:idx_blog_posts_category_pub,priority:1" json:"category"`
	CoverImage   string         `gorm:"type:text" json:"coverImage"`
	AuthorID     *uuid.UUID     `gorm:"type:uuid;index" json:"authorId,omitempty"`
	Author       *User          `gorm:"foreignKey:AuthorID" json:"author,omitempty"`
	AuthorName   string         `gorm:"type:varchar(255)" json:"authorName,omitempty"`
	AuthorAvatar string         `gorm:"type:text" json:"authorAvatar,omitempty"`
	AuthorRole   string         `gorm:"type:varchar(255)" json:"authorRole,omitempty"`
	ReadTime     string         `gorm:"type:varchar(32)" json:"readTime"`
	Featured     bool           `gorm:"not null;default:false;index:idx_blog_posts_featured_pub,priority:1" json:"featured"`
	Tags         string         `gorm:"type:jsonb;not null;default:'[]'" json:"tags"`
	IsPublished  bool           `gorm:"not null;default:false;index:idx_blog_posts_category_pub,priority:2;index:idx_blog_posts_featured_pub,priority:2" json:"isPublished"`
	PublishedAt  *time.Time     `json:"publishedAt,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}
