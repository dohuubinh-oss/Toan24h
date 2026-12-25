package repository

import (
	"context"
	"errors"

	"github.com/modeptrai/exam-model-backend/internal/models"
	"gorm.io/gorm"
)

type LectureRepository interface {
	CreateLecture(ctx context.Context, lecture *models.Lecture) error
	GetLecturesByGrade(ctx context.Context, grade string, limit, offset int, publishedOnly bool) ([]models.Lecture, int64, error)
	GetAllLectures(ctx context.Context, publishedOnly bool) ([]models.Lecture, error)
	GetLectureByID(ctx context.Context, id string) (*models.Lecture, error)
	UpdateLecture(ctx context.Context, lecture *models.Lecture) error
	DeleteLecture(ctx context.Context, id string) error
	MoveLecture(ctx context.Context, id string, direction string) error
}

type lectureRepository struct {
	db *gorm.DB
}

func NewLectureRepository(db *gorm.DB) LectureRepository {
	return &lectureRepository{db: db}
}

func (r *lectureRepository) CreateLecture(ctx context.Context, lecture *models.Lecture) error {
	// Use transaction to ensure shift & insert happen atomically
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if lecture.SortOrder <= 0 {
			var maxOrder int
			if err := tx.Model(&models.Lecture{}).
				Where("grade = ?", lecture.Grade).
				Select("COALESCE(MAX(sort_order), 0)").
				Scan(&maxOrder).Error; err != nil {
				return err
			}
			lecture.SortOrder = maxOrder + 1
		} else {
			if err := tx.Model(&models.Lecture{}).
				Where("grade = ? AND sort_order >= ?", lecture.Grade, lecture.SortOrder).
				UpdateColumn("sort_order", gorm.Expr("sort_order + 1")).Error; err != nil {
				return err
			}
		}
		return tx.Create(lecture).Error
	})
}

func (r *lectureRepository) GetLecturesByGrade(ctx context.Context, grade string, limit, offset int, publishedOnly bool) ([]models.Lecture, int64, error) {
	var lectures []models.Lecture
	var total int64

	query := r.db.WithContext(ctx).Model(&models.Lecture{}).Where("grade = ?", grade)
	if publishedOnly {
		query = query.Where("is_published IS NOT FALSE")
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := query.Preload("Author").Order("sort_order asc, created_at asc").Limit(limit).Offset(offset).Find(&lectures).Error; err != nil {
		return nil, 0, err
	}

	return lectures, total, nil
}

func (r *lectureRepository) GetAllLectures(ctx context.Context, publishedOnly bool) ([]models.Lecture, error) {
	var lectures []models.Lecture
	query := r.db.WithContext(ctx).Model(&models.Lecture{}).
		Select("id", "title", "grade", "category", "gg_link", "author_id", "is_published", "sort_order", "created_at", "updated_at")
	if publishedOnly {
		query = query.Where("is_published IS NOT FALSE")
	}

	if err := query.Preload("Author").Order("grade asc, sort_order asc, created_at asc").Find(&lectures).Error; err != nil {
		return nil, err
	}
	return lectures, nil
}

func (r *lectureRepository) GetLectureByID(ctx context.Context, id string) (*models.Lecture, error) {
	var lecture models.Lecture
	if err := r.db.WithContext(ctx).Preload("Author").First(&lecture, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &lecture, nil
}

func (r *lectureRepository) UpdateLecture(ctx context.Context, lecture *models.Lecture) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing models.Lecture
		if err := tx.Select("id", "grade", "sort_order").First(&existing, "id = ?", lecture.ID).Error; err != nil {
			return err
		}
		if lecture.SortOrder <= 0 {
			lecture.SortOrder = existing.SortOrder
		}
		if lecture.Grade != existing.Grade || lecture.SortOrder != existing.SortOrder {
			if err := tx.Model(&models.Lecture{}).
				Where("grade = ? AND id <> ? AND sort_order >= ?", lecture.Grade, lecture.ID, lecture.SortOrder).
				UpdateColumn("sort_order", gorm.Expr("sort_order + 1")).Error; err != nil {
				return err
			}
		}
		return tx.Save(lecture).Error
	})
}

func (r *lectureRepository) DeleteLecture(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Where("id = ?", id).Delete(&models.Lecture{}).Error
	})
}

func (r *lectureRepository) MoveLecture(ctx context.Context, id string, direction string) error {
	if direction != "up" && direction != "down" {
		return errors.New("direction must be 'up' or 'down'")
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current models.Lecture
		if err := tx.Select("id", "grade", "sort_order").First(&current, "id = ?", id).Error; err != nil {
			return err
		}
		var neighbor models.Lecture
		q := tx.Select("id", "grade", "sort_order").Where("grade = ? AND id <> ?", current.Grade, current.ID)
		if direction == "up" {
			q = q.Where("sort_order <= ?", current.SortOrder).Order("sort_order desc, created_at desc")
		} else {
			q = q.Where("sort_order >= ?", current.SortOrder).Order("sort_order asc, created_at asc")
		}
		if err := q.First(&neighbor).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil // already at top or bottom
			}
			return err
		}

		// Ensure distinct values when swapping identical sort_order values
		newCurrentOrder := neighbor.SortOrder
		newNeighborOrder := current.SortOrder
		if newCurrentOrder == newNeighborOrder {
			if direction == "up" {
				newCurrentOrder = current.SortOrder - 1
			} else {
				newCurrentOrder = current.SortOrder + 1
			}
		}
		if err := tx.Model(&models.Lecture{}).Where("id = ?", current.ID).UpdateColumn("sort_order", newCurrentOrder).Error; err != nil {
			return err
		}
		return tx.Model(&models.Lecture{}).Where("id = ?", neighbor.ID).UpdateColumn("sort_order", newNeighborOrder).Error
	})
}

