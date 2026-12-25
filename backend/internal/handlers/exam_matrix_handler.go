package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/modeptrai/exam-model-backend/internal/models"
	"github.com/modeptrai/exam-model-backend/internal/services"
	"gorm.io/gorm"
)

type GenerateFromMatrixRequest struct {
	MatrixID string `json:"matrixId" binding:"required"`
	Title    string `json:"title"`
}

// ListExamMatrices returns all available embedded exam matrices.
func ListExamMatrices(c *gin.Context) {
	matrices, err := services.ListExamMatrices()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không thể tải danh sách ma trận đề thi"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": matrices})
}

// GenerateExamFromMatrix generates a full set of questions using AI based on the selected matrix
// and creates a new draft exam containing those questions.
func GenerateExamFromMatrix(c *gin.Context) {
	var req GenerateFromMatrixRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Thiếu mã ma trận đề thi (matrixId)"})
		return
	}

	matrix, err := services.GetExamMatrix(req.MatrixID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	generated, err := services.GenerateQuestionsFromMatrix(matrix)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Lỗi sinh câu hỏi bằng AI: " + err.Error()})
		return
	}

	if len(generated) != len(matrix.Items) {
		c.JSON(http.StatusBadGateway, gin.H{
			"error": fmt.Sprintf("AI trả về %d câu hỏi, không khớp %d mục trong ma trận", len(generated), len(matrix.Items)),
		})
		return
	}

	examTitle := strings.TrimSpace(req.Title)
	if examTitle == "" {
		examTitle = matrix.Title
	}

	gradeInt, _ := strconv.Atoi(matrix.Grade)

	var createdQuestions []models.Question
	var createdExam models.Exam

	txErr := config.DB.Transaction(func(tx *gorm.DB) error {
		qIDs := make(pq.StringArray, 0, len(matrix.Items))
		for i, item := range matrix.Items {
			gen := generated[i]
			q := models.Question{
				ID:              uuid.New(),
				Grade:           gradeInt,
				Topic:           item.Topic,
				Type:            item.QuestionType,
				TypeQuestion:    "single",
				DifficultyPoint: float32(item.Points),
				Content:         fmt.Sprintf("<strong>%s</strong> (%s điểm): %s", item.Code, strings.ReplaceAll(fmt.Sprintf("%.1f", item.Points), ".", ","), gen.Content),
				Options:         "[]",
				CorrectAnswer:   gen.CorrectAnswer,
				SolutionGuide:   gen.SolutionGuide,
			}
			if err := tx.Create(&q).Error; err != nil {
				return err
			}
			createdQuestions = append(createdQuestions, q)
			qIDs = append(qIDs, q.ID.String())
		}

		createdExam = models.Exam{
			ID:          uuid.New(),
			Title:       examTitle,
			Grade:       matrix.Grade,
			Cate:        matrix.Term,
			Duration:    matrix.DurationMinutes,
			QuestionIDs: qIDs,
		}
		return tx.Create(&createdExam).Error
	})

	if txErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không thể lưu bộ câu hỏi và đề thi: " + txErr.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"status": "success",
		"data": gin.H{
			"exam":      createdExam,
			"questions": createdQuestions,
		},
	})
}
