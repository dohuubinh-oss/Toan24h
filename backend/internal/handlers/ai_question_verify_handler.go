package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/modeptrai/exam-model-backend/internal/services"
)

// VerifyQuestionsAI verifies a batch of questions for correctness and ambiguity using Gemini AI.
func VerifyQuestionsAI(c *gin.Context) {
	var req struct {
		Questions []services.VerifyQuestionInput `json:"questions" binding:"required,min=1,max=20"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "dữ liệu câu hỏi không hợp lệ"})
		return
	}

	results, err := services.VerifyQuestionsAI(c.Request.Context(), req.Questions)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"results": results})
}
