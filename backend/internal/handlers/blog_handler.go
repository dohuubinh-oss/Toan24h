package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/modeptrai/exam-model-backend/internal/models"
)

type BlogHandler struct{}

func NewBlogHandler() *BlogHandler {
	return &BlogHandler{}
}

type blogUpsertRequest struct {
	Slug         string   `json:"slug" binding:"required"`
	Title        string   `json:"title" binding:"required"`
	Summary      string   `json:"summary"`
	Content      string   `json:"content" binding:"required"`
	PostType     string   `json:"postType"`
	PlaylistData *string  `json:"playlistData"`
	Category     string   `json:"category" binding:"required"`
	CoverImage   string   `json:"coverImage"`
	AuthorName   string   `json:"authorName"`
	AuthorAvatar string   `json:"authorAvatar"`
	AuthorRole   string   `json:"authorRole"`
	ReadTime     string   `json:"readTime"`
	Featured     bool     `json:"featured"`
	Tags         []string `json:"tags"`
	IsPublished  bool     `json:"isPublished"`
}

// ListPublishedBlogs trả về danh sách bài viết blog đã xuất bản (public).
func (h *BlogHandler) ListPublishedBlogs(c *gin.Context) {
	if config.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database not initialized"})
		return
	}

	query := config.DB.Model(&models.BlogPost{}).Where("is_published = ?", true)
	if category := strings.TrimSpace(c.Query("category")); category != "" && category != "all" {
		query = query.Where("category = ?", category)
	}
	if featured := c.Query("featured"); featured == "true" {
		query = query.Where("featured = ?", true)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		query = query.Where("title ILIKE ? OR summary ILIKE ?", like, like)
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit < 1 || limit > 100 {
		limit = 20
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to count blog posts"})
		return
	}

	var posts []models.BlogPost
	if err := query.Order("featured DESC, published_at DESC NULLS LAST, created_at DESC").
		Offset((page - 1) * limit).
		Limit(limit).
		Find(&posts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch blog posts"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  posts,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// GetPublishedBlogBySlug trả về chi tiết 1 bài viết đã xuất bản theo slug (public).
func (h *BlogHandler) GetPublishedBlogBySlug(c *gin.Context) {
	if config.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database not initialized"})
		return
	}

	slug := strings.TrimSpace(c.Param("slug"))
	var post models.BlogPost
	if err := config.DB.Where("slug = ? AND is_published = ?", slug, true).First(&post).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Blog post not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": post})
}

// ListAllBlogs trả về toàn bộ bài viết (gồm cả bản nháp) cho Admin/Teacher.
func (h *BlogHandler) ListAllBlogs(c *gin.Context) {
	if config.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database not initialized"})
		return
	}

	var posts []models.BlogPost
	if err := config.DB.Order("created_at DESC").Find(&posts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch blog posts"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": posts})
}

// CreateBlog tạo bài viết blog mới (Admin/Teacher).
func (h *BlogHandler) CreateBlog(c *gin.Context) {
	if config.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database not initialized"})
		return
	}

	var req blogUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	postType := req.PostType
	if postType == "" {
		postType = "standard"
	}

	tagsJSON := "[]"
	if len(req.Tags) > 0 {
		if b, err := json.Marshal(req.Tags); err == nil {
			tagsJSON = string(b)
		}
	}

	var authorID *uuid.UUID
	if rawID, exists := c.Get("userID"); exists {
		if idStr, ok := rawID.(string); ok {
			if parsed, err := uuid.Parse(idStr); err == nil {
				authorID = &parsed
			}
		}
	}

	var publishedAt *time.Time
	if req.IsPublished {
		now := time.Now()
		publishedAt = &now
	}

	post := models.BlogPost{
		Slug:         strings.TrimSpace(req.Slug),
		Title:        strings.TrimSpace(req.Title),
		Summary:      req.Summary,
		Content:      req.Content,
		PostType:     postType,
		PlaylistData: req.PlaylistData,
		Category:     strings.TrimSpace(req.Category),
		CoverImage:   req.CoverImage,
		AuthorID:     authorID,
		AuthorName:   req.AuthorName,
		AuthorAvatar: req.AuthorAvatar,
		AuthorRole:   req.AuthorRole,
		ReadTime:     req.ReadTime,
		Featured:     req.Featured,
		Tags:         tagsJSON,
		IsPublished:  req.IsPublished,
		PublishedAt:  publishedAt,
	}

	if err := config.DB.Create(&post).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Failed to create blog post (slug may already exist)"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": post})
}

// UpdateBlog cập nhật bài viết blog theo ID (Admin/Teacher).
func (h *BlogHandler) UpdateBlog(c *gin.Context) {
	if config.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database not initialized"})
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid blog ID"})
		return
	}

	var post models.BlogPost
	if err := config.DB.First(&post, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Blog post not found"})
		return
	}

	var req blogUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	tagsJSON := "[]"
	if len(req.Tags) > 0 {
		if b, err := json.Marshal(req.Tags); err == nil {
			tagsJSON = string(b)
		}
	}

	post.Slug = strings.TrimSpace(req.Slug)
	post.Title = strings.TrimSpace(req.Title)
	post.Summary = req.Summary
	post.Content = req.Content
	if req.PostType != "" {
		post.PostType = req.PostType
	}
	post.PlaylistData = req.PlaylistData
	post.Category = strings.TrimSpace(req.Category)
	post.CoverImage = req.CoverImage
	post.AuthorName = req.AuthorName
	post.AuthorAvatar = req.AuthorAvatar
	post.AuthorRole = req.AuthorRole
	post.ReadTime = req.ReadTime
	post.Featured = req.Featured
	post.Tags = tagsJSON
	if req.IsPublished && post.PublishedAt == nil {
		now := time.Now()
		post.PublishedAt = &now
	}
	post.IsPublished = req.IsPublished

	if err := config.DB.Save(&post).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Failed to update blog post"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": post})
}

// DeleteBlog xóa mềm bài viết blog theo ID (Admin/Teacher).
func (h *BlogHandler) DeleteBlog(c *gin.Context) {
	if config.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database not initialized"})
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid blog ID"})
		return
	}

	res := config.DB.Delete(&models.BlogPost{}, "id = ?", id)
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete blog post"})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Blog post not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
}
