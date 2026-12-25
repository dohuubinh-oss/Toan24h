package services

import (
	"context"
	"errors"
	"testing"

	"github.com/modeptrai/exam-model-backend/internal/models"
)

// Mock Repository for testing
type mockLectureRepository struct {
	SaveFunc               func(ctx context.Context, lecture *models.Lecture) error
	GetLecturesByGradeFunc func(ctx context.Context, grade string, limit, offset int, publishedOnly bool) ([]models.Lecture, int64, error)
	GetAllLecturesFunc     func(ctx context.Context, publishedOnly bool) ([]models.Lecture, error)
	GetLectureByIDFunc     func(ctx context.Context, id string) (*models.Lecture, error)
	DeleteLectureFunc      func(ctx context.Context, id string) error
	MoveLectureFunc        func(ctx context.Context, id string, direction string) error
}

func (m *mockLectureRepository) DeleteLecture(ctx context.Context, id string) error {
	if m.DeleteLectureFunc != nil {
		return m.DeleteLectureFunc(ctx, id)
	}
	return nil
}

func (m *mockLectureRepository) MoveLecture(ctx context.Context, id string, direction string) error {
	if m.MoveLectureFunc != nil {
		return m.MoveLectureFunc(ctx, id, direction)
	}
	return nil
}

func (m *mockLectureRepository) CreateLecture(ctx context.Context, lecture *models.Lecture) error {
	if m.SaveFunc != nil {
		return m.SaveFunc(ctx, lecture)
	}
	return nil
}

func (m *mockLectureRepository) UpdateLecture(ctx context.Context, lecture *models.Lecture) error {
	if m.SaveFunc != nil {
		return m.SaveFunc(ctx, lecture)
	}
	return nil
}

func (m *mockLectureRepository) GetLecturesByGrade(ctx context.Context, grade string, limit, offset int, publishedOnly bool) ([]models.Lecture, int64, error) {
	if m.GetLecturesByGradeFunc != nil {
		return m.GetLecturesByGradeFunc(ctx, grade, limit, offset, publishedOnly)
	}
	return nil, 0, nil
}

func (m *mockLectureRepository) GetAllLectures(ctx context.Context, publishedOnly bool) ([]models.Lecture, error) {
	if m.GetAllLecturesFunc != nil {
		return m.GetAllLecturesFunc(ctx, publishedOnly)
	}
	return nil, nil
}

func (m *mockLectureRepository) GetLectureByID(ctx context.Context, id string) (*models.Lecture, error) {
	if m.GetLectureByIDFunc != nil {
		return m.GetLectureByIDFunc(ctx, id)
	}
	return nil, nil
}

func TestCreateLectureService(t *testing.T) {
	mockRepo := &mockLectureRepository{
		SaveFunc: func(ctx context.Context, lecture *models.Lecture) error {
			return nil
		},
	}
	service := NewLectureService(mockRepo)

	t.Run("Valid Payload", func(t *testing.T) {
		payload := CreateLectureRequest{
			Title:        "Test Lecture",
			Grade:        "10",
			Category:     "Math",
			BasicConcept: "Concept",
			GgLink:       "https://drive.google.com/test-lecture-drive",
			Examples: []DangToanRequest{
				{
					DangToanName: "Dang 1",
					Methods: []MethodRequest{
						{
							MethodName:    "Phuong phap 1",
							ProblemImage:  "example_problem_image",
							SolutionImage: "example_solution_image",
							Exercise: &ExerciseRequest{
								Content: "Solve x",
							},
						},
					},
				},
			},
		}

		var savedLecture *models.Lecture
		mockRepo.SaveFunc = func(ctx context.Context, lecture *models.Lecture) error {
			savedLecture = lecture
			return nil
		}

		err := service.CreateLecture(context.Background(), payload)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if savedLecture == nil || savedLecture.GgLink != "https://drive.google.com/test-lecture-drive" {
			t.Errorf("Expected GgLink to be saved, got %+v", savedLecture)
		}
	})

	t.Run("Missing Title", func(t *testing.T) {
		payload := CreateLectureRequest{
			Grade:        "10",
			Category:     "Math",
			BasicConcept: "Concept",
		}

		err := service.CreateLecture(context.Background(), payload)
		if err == nil || err.Error() != "title is required" {
			t.Errorf("Expected 'title is required' error, got %v", err)
		}
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.SaveFunc = func(ctx context.Context, lecture *models.Lecture) error {
			return errors.New("db error")
		}
		
		payload := CreateLectureRequest{
			Title:        "Test",
			Grade:        "10",
			Category:     "Math",
			BasicConcept: "Concept",
		}

		err := service.CreateLecture(context.Background(), payload)
		if err == nil || err.Error() != "db error" {
			t.Errorf("Expected 'db error', got %v", err)
		}
	})
}

func TestGetLecturesByGrade(t *testing.T) {
	mockRepo := &mockLectureRepository{
		GetLecturesByGradeFunc: func(ctx context.Context, grade string, limit, offset int, publishedOnly bool) ([]models.Lecture, int64, error) {
			if grade == "9" {
				return []models.Lecture{{Title: "L9", Grade: "9", IsPublished: true}}, 1, nil
			}
			return nil, 0, errors.New("db error")
		},
	}
	service := NewLectureService(mockRepo)

	t.Run("Success Published Only", func(t *testing.T) {
		res, err := service.GetLecturesByGrade(context.Background(), "9", 1, 6, true)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if res.TotalItems != 1 || len(res.Data) != 1 {
			t.Errorf("Expected 1 item, got %d", res.TotalItems)
		}
		if res.CurrentPage != 1 || res.TotalPages != 1 {
			t.Errorf("Expected currentPage=1, totalPages=1, got %d, %d", res.CurrentPage, res.TotalPages)
		}
	})

	t.Run("Success Include Drafts", func(t *testing.T) {
		res, err := service.GetLecturesByGrade(context.Background(), "9", 1, 6, false)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if len(res.Data) != 1 {
			t.Errorf("Expected 1 item, got %d", len(res.Data))
		}
	})

	t.Run("Error", func(t *testing.T) {
		_, err := service.GetLecturesByGrade(context.Background(), "8", 1, 6, true)
		if err == nil || err.Error() != "db error" {
			t.Errorf("Expected 'db error', got %v", err)
		}
	})
}

func TestGetLectureByID(t *testing.T) {
	mockRepo := &mockLectureRepository{
		GetLectureByIDFunc: func(ctx context.Context, id string) (*models.Lecture, error) {
			if id == "123" {
				return &models.Lecture{Title: "Detail"}, nil
			}
			return nil, errors.New("not found")
		},
	}
	service := NewLectureService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		res, err := service.GetLectureByID(context.Background(), "123")
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if res.Title != "Detail" {
			t.Errorf("Expected Title 'Detail', got %v", res.Title)
		}
	})

	t.Run("Error", func(t *testing.T) {
		_, err := service.GetLectureByID(context.Background(), "456")
		if err == nil || err.Error() != "not found" {
			t.Errorf("Expected 'not found', got %v", err)
		}
	})
}

func TestUpdateLectureService(t *testing.T) {
	mockRepo := &mockLectureRepository{
		GetLectureByIDFunc: func(ctx context.Context, id string) (*models.Lecture, error) {
			if id == "123" {
				return &models.Lecture{Title: "Old Title", Grade: "10"}, nil
			}
			return nil, errors.New("not found")
		},
		SaveFunc: func(ctx context.Context, lecture *models.Lecture) error {
			return nil
		},
	}
	service := NewLectureService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		payload := CreateLectureRequest{
			Title:        "Updated Title",
			Grade:        "10",
			Category:     "Algebra",
			BasicConcept: "New Concept",
			GgLink:       "https://drive.google.com/updated-lecture-drive",
		}

		var updatedLecture *models.Lecture
		mockRepo.SaveFunc = func(ctx context.Context, lecture *models.Lecture) error {
			updatedLecture = lecture
			return nil
		}

		err := service.UpdateLecture(context.Background(), "123", payload)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if updatedLecture == nil || updatedLecture.GgLink != "https://drive.google.com/updated-lecture-drive" {
			t.Errorf("Expected updated GgLink, got %+v", updatedLecture)
		}
	})

	t.Run("Lecture Not Found", func(t *testing.T) {
		payload := CreateLectureRequest{
			Title:        "Updated Title",
			Grade:        "10",
			Category:     "Algebra",
			BasicConcept: "New Concept",
		}
		err := service.UpdateLecture(context.Background(), "999", payload)
		if err == nil || err.Error() != "lecture not found" {
			t.Errorf("Expected 'lecture not found', got %v", err)
		}
	})
}

func TestLectureService_DeleteLecture(t *testing.T) {
	t.Run("Success", func(t *testing.T) {
		deletedID := ""
		mockRepo := &mockLectureRepository{
			DeleteLectureFunc: func(ctx context.Context, id string) error {
				deletedID = id
				return nil
			},
		}
		service := NewLectureService(mockRepo)

		err := service.DeleteLecture(context.Background(), "123")
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if deletedID != "123" {
			t.Errorf("Expected deletedID to be '123', got '%s'", deletedID)
		}
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo := &mockLectureRepository{
			DeleteLectureFunc: func(ctx context.Context, id string) error {
				return errors.New("db delete failed")
			},
		}
		service := NewLectureService(mockRepo)

		err := service.DeleteLecture(context.Background(), "123")
		if err == nil || err.Error() != "db delete failed" {
			t.Errorf("Expected 'db delete failed', got %v", err)
		}
	})
}

