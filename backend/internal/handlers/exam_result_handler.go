package handlers

import (
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/modeptrai/exam-model-backend/internal/models"
	"github.com/modeptrai/exam-model-backend/internal/services"
	"github.com/modeptrai/exam-model-backend/internal/utils"
)

var htmlTagRegex = regexp.MustCompile(`<[^>]*>`)

type SubmitExamRequest struct {
	Answers []struct {
		QuestionID         string `json:"questionId"`
		StudentAnswer      string `json:"studentAnswer"`
		StudentExplanation string `json:"studentExplanation"`
		IsEssay            bool   `json:"isEssay"`
		ImagePath          string `json:"imagePath"`
		StudentDiagramURL  string `json:"studentDiagramUrl,omitempty"`
	} `json:"answers"`
}

func SubmitExam(c *gin.Context) {
	examIDStr := c.Param("id")
	examID, err := uuid.Parse(examIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Invalid Exam ID"})
		return
	}

	var req SubmitExamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Invalid request payload"})
		return
	}

	studentID, err := utils.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"status": "error", "message": "Unauthorized"})
		return
	}

	if services.IsExamVoidInRedis(c.Request.Context(), studentID, examID) {
		c.JSON(http.StatusForbidden, gin.H{"status": "error", "message": "Bài thi đã bị hủy do vi phạm quy chế thi"})
		return
	}

	var exam models.Exam
	if err := config.DB.First(&exam, "id = ?", examID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Exam not found"})
		return
	}

	var existingSubs []models.Submission
	config.DB.Where("exam_id = ? AND user_id = ?", examID, studentID).Order("attempt_number asc, created_at asc").Find(&existingSubs)

	var submission models.Submission
	var isUpdate bool

	if len(existingSubs) == 0 {
		// Chưa có lần nộp nào -> Lần 1 (Điểm thi chính thức)
		submission.ID = uuid.New()
		submission.AttemptNumber = 1
		isUpdate = false
	} else if len(existingSubs) == 1 {
		firstSub := existingSubs[0]
		if firstSub.Status == models.StatusInProgress {
			// Đang làm dở lần 1 -> tiếp tục cập nhật lần 1
			submission = firstSub
			submission.AttemptNumber = 1
			isUpdate = true
		} else {
			// Lần 1 đã nộp/chấm xong -> Bắt đầu Lần 2 (Lần ôn tập mới)
			submission.ID = uuid.New()
			submission.AttemptNumber = 2
			isUpdate = false
		}
	} else {
		// Đã có từ 2 bản ghi trở lên: Luôn bảo vệ Lần 1, ghi đè vào Lần 2
		var attempt2Sub *models.Submission
		for i := range existingSubs {
			if existingSubs[i].AttemptNumber == 2 {
				attempt2Sub = &existingSubs[i]
				break
			}
		}
		if attempt2Sub == nil {
			attempt2Sub = &existingSubs[1]
		}
		submission = *attempt2Sub
		submission.AttemptNumber = 2
		isUpdate = true
	}

	answersMap := make(map[string]models.QuestionAnswer)
	for _, ans := range req.Answers {
		_, err := uuid.Parse(ans.QuestionID)
		if err != nil {
			continue // Skip invalid question IDs
		}
		
		qType := "Trắc nghiệm"
		if ans.IsEssay {
			qType = "Tự luận"
		}

		diagramURL := ans.StudentDiagramURL
		if strings.HasPrefix(diagramURL, "/uploads/temp/") {
			diagramURL = services.MoveDiagramTempToPermanent(".", diagramURL, submission.ID.String(), ans.QuestionID)
		}

		answersMap[ans.QuestionID] = models.QuestionAnswer{
			Type:               qType,
			StudentAnswer:      ans.StudentAnswer,
			StudentExplanation: ans.StudentExplanation,
			StudentDiagramURL:  diagramURL,
			ImageURLs:          []string{ans.ImagePath},
			Appeal: models.AppealInfo{
				IsAppealed: false,
			},
		}
	}

	answersJSONBytes, err := json.Marshal(answersMap)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Failed to encode answers"})
		return
	}

	if config.RedisClient != nil {
		lockKey := fmt.Sprintf("lock:submit_exam:%s:%s", studentID.String(), examIDStr)
		ctx := c.Request.Context()
		acquired, err := config.RedisClient.SetNX(ctx, lockKey, "locked", 15*time.Second).Result()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Lỗi hệ thống khi khóa yêu cầu nộp bài."})
			return
		}
		if !acquired {
			c.JSON(http.StatusTooManyRequests, gin.H{"status": "error", "message": "Hệ thống đang xử lý bài thi của bạn. Vui lòng không nộp nhiều lần."})
			return
		}
	}

	now := time.Now()
	submission.ExamID = examID
	submission.UserID = &studentID
	submission.Status = models.StatusInProgress
	submission.AnswersJSON = answersJSONBytes
	submission.SubmittedAt = &now
	submission.TotalScore = 0

	var dbErr error
	if isUpdate {
		dbErr = config.DB.Save(&submission).Error
	} else {
		dbErr = config.DB.Create(&submission).Error
	}

	if dbErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Failed to save submission"})
		return
	}

	// Determine if there are essay questions
	var allQuestions []models.Question
	questionIDSlice := []string(exam.QuestionIDs)
	if len(questionIDSlice) > 0 {
		config.DB.Where("id IN ? OR parent_id IN ?", questionIDSlice, questionIDSlice).Find(&allQuestions)
	}
	
	hasEssay := false
	for _, q := range allQuestions {
		if q.Type == "Tự luận" || q.Type == "Trả lời ngắn" {
			hasEssay = true
			break
		}
	}

	if err := services.QueueGradingJob(submission.ID); err != nil {
		fmt.Printf("Failed to queue grading job: %v\n", err)
	}

	msg := "Nộp bài thành công. Hệ thống đang xử lý điểm số."
	if hasEssay {
		msg = "Nộp bài thành công. AI đang chấm điểm. Chúng tôi sẽ thông báo khi có kết quả."
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "pending",
		"message": msg,
		"data": gin.H{
			"resultId": submission.ID,
		},
	})
}

// ProcessExamGrading processes the grading for a submission synchronously.
// Returning an error allows the background worker to retry transient failures or move to DLQ.
func ProcessExamGrading(submissionID uuid.UUID) error {
	var submission models.Submission
	if err := config.DB.First(&submission, "id = ?", submissionID).Error; err != nil {
		return fmt.Errorf("load submission %s: %w", submissionID, err)
	}

	var answersMap map[string]models.QuestionAnswer
	if err := json.Unmarshal(submission.AnswersJSON, &answersMap); err != nil {
		return fmt.Errorf("unmarshal answers for submission %s: %w", submissionID, err)
	}

	var exam models.Exam
	if err := config.DB.First(&exam, "id = ?", submission.ExamID).Error; err != nil {
		return fmt.Errorf("load exam %s: %w", submission.ExamID, err)
	}

	var allQuestions []models.Question
	config.DB.Where("id IN ? OR parent_id IN ?", []string(exam.QuestionIDs), []string(exam.QuestionIDs)).Find(&allQuestions)

	var essayQuestions []services.EssayBatchQuestionItem
	var reasoningQuestions []services.ReasoningBatchQuestionItem
	var totalScore float64

	studentIDStr := ""
	if submission.UserID != nil {
		studentIDStr = submission.UserID.String()
	}

	for _, question := range allQuestions {
		// Ignore group parent questions because they don't have answers themselves, only their sub-questions do
		if question.TypeQuestion == "group" && question.ParentID == nil {
			continue
		}

		qID := question.ID.String()
		ans, exists := answersMap[qID]
		if !exists {
			// Initialize empty answer
			ans = models.QuestionAnswer{
				Score:         0,
				IsCorrect:     false,
				StudentAnswer: "",
			}
		}

		if question.Type == "Tự luận" || question.Type == "Trả lời ngắn" {
			if ans.StudentAnswer == "" && ans.StudentDiagramURL == "" {
				ans.Score = 0
				ans.IsCorrect = false
				ans.AIExplanation = "Không có câu trả lời."
				answersMap[qID] = ans
			} else {
				hasDiagram := question.Type == "Tự luận" && (ans.StudentDiagramURL != "" || strings.Contains(strings.ToLower(question.Content), "vẽ hình") || strings.Contains(strings.ToLower(question.Content), "hình vẽ") || strings.Contains(strings.ToLower(question.SolutionGuide), "hình vẽ"))
				maxScore := float64(question.DifficultyPoint)
				if question.Type == "Trả lời ngắn" {
					if question.Point > 0 {
						maxScore = float64(question.Point)
					} else {
						maxScore = 1
					}
				}
				essayQuestions = append(essayQuestions, services.EssayBatchQuestionItem{
					QuestionID:        qID,
					QuestionType:      question.Type,
					QuestionContent:   question.Content,
					CorrectAnswer:     question.CorrectAnswer,
					SolutionGuide:     question.SolutionGuide,
					MaxScore:          maxScore,
					StudentAnswer:     ans.StudentAnswer,
					StudentDiagramURL: ans.StudentDiagramURL,
					HasDiagram:        hasDiagram,
				})
			}
		} else {
			cleanStudentAns := strings.TrimSpace(htmlTagRegex.ReplaceAllString(ans.StudentAnswer, ""))
			cleanCorrectAns := strings.TrimSpace(htmlTagRegex.ReplaceAllString(question.CorrectAnswer, ""))

			if cleanStudentAns == cleanCorrectAns && cleanCorrectAns != "" {
				ans.IsCorrect = true
				ans.Score = float64(question.DifficultyPoint)
			} else {
				ans.IsCorrect = false
				ans.Score = 0
			}

			// Gán AI Explanation từ SolutionGuide nếu có
			if question.SolutionGuide != "" {
				ans.AIExplanation = question.SolutionGuide
			}

			totalScore += ans.Score
			answersMap[qID] = ans

			// Đánh giá tư duy nếu học sinh nhập lời giải thích
			if ans.StudentExplanation != "" {
				reasoningQuestions = append(reasoningQuestions, services.ReasoningBatchQuestionItem{
					QuestionID:         qID,
					QuestionContent:    question.Content,
					CorrectAnswer:      question.CorrectAnswer,
					SelectedAnswer:     ans.StudentAnswer,
					StudentExplanation: ans.StudentExplanation,
				})
			}
		}
	}

	// BATCH CALL 1: ESSAY GRADING
	if len(essayQuestions) > 0 {
		essayInput := services.EssayBatchInput{
			SubmissionID: submission.ID.String(),
			ExamID:       submission.ExamID.String(),
			StudentID:    studentIDStr,
			ExamTitle:    exam.Title,
			Questions:    essayQuestions,
		}
		essayResp, err := services.GradeEssayBatchWithGemini(essayInput)
		if err != nil || essayResp == nil {
			return fmt.Errorf("batch essay grading failed for submission %s: %w", submissionID, err)
		}
		submission.OverallEssayFeedback = essayResp.OverallEssayFeedback
		for _, res := range essayResp.QuestionResults {
			ans := answersMap[res.QuestionID]
			ans.Score = res.Score
			ans.MaxScore = res.MaxScore
			ans.IsCorrect = res.IsCorrect
			ans.AIExplanation = res.Explanation
			ans.ErrorLocation = res.ErrorLocation
			ans.DeductionReason = res.DeductionReason
			ans.StepResults = res.StepResults
			ans.IsAlternativeMethod = res.IsAlternativeMethod
			if res.DiagramResult != nil {
				ans.DiagramResult = res.DiagramResult
				if ans.DiagramResult.StudentDiagramURL == "" {
					ans.DiagramResult.StudentDiagramURL = ans.StudentDiagramURL
				}
				if res.DiagramResult.IsCorrect {
					totalScore += res.DiagramResult.Score
				}
			}
			totalScore += ans.Score
			answersMap[res.QuestionID] = ans
		}
	}

	// BATCH CALL 2: MC REASONING EVALUATION
	if len(reasoningQuestions) > 0 {
		reasoningInput := services.ReasoningBatchInput{
			SubmissionID: submission.ID.String(),
			ExamID:       submission.ExamID.String(),
			StudentID:    studentIDStr,
			ExamTitle:    exam.Title,
			Questions:    reasoningQuestions,
		}
		reasoningResp, err := services.EvaluateReasoningBatchWithGemini(reasoningInput)
		if err == nil && reasoningResp != nil {
			submission.OverallComprehensionFeedback = reasoningResp.OverallComprehensionFeedback
			for _, res := range reasoningResp.QuestionResults {
				ans := answersMap[res.QuestionID]
				ans.ReasoningScore = res.ReasoningScore
				ans.ComprehensionLevel = res.ComprehensionLevel
				ans.IsRandomGuess = res.IsRandomGuess
				ans.AIReasoningRemark = res.ReasoningRemark
				answersMap[res.QuestionID] = ans
			}
		} else {
			fmt.Printf("Batch reasoning evaluation failed: %v\n", err)
		}
	}

	updatedJSONBytes, err := json.Marshal(answersMap)
	if err != nil {
		return fmt.Errorf("marshal graded answers for submission %s: %w", submissionID, err)
	}
	submission.AnswersJSON = updatedJSONBytes
	submission.TotalScore = totalScore
	submission.Status = models.StatusGraded

	if err := config.DB.Save(&submission).Error; err != nil {
		return fmt.Errorf("save graded submission %s: %w", submissionID, err)
	}

	if submission.UserID != nil {
		var exam models.Exam
		config.DB.First(&exam, "id = ?", submission.ExamID)
		earnedXP, streakBonus, err := services.AwardExamXP(config.DB, *submission.UserID, submission.ExamID, submission.ID, exam.Cate, submission.TotalScore)
		if err != nil {
			fmt.Printf("Failed to award XP: %v\n", err)
		} else {
			fmt.Printf("Awarded %d XP to user %s (streakBonus: %v)\n", earnedXP, *submission.UserID, streakBonus)
		}

		var user models.User
		if err := config.DB.First(&user, "id = ?", submission.UserID).Error; err == nil {
			resultURL := fmt.Sprintf("%s/exam/%s/result", config.Env.FrontendURL, submission.ID.String())
			config.DB.Create(&models.Notification{
				UserID:  *submission.UserID,
				Title:   "Chấm điểm hoàn tất",
				Message: fmt.Sprintf("Bài thi %s của bạn đã được chấm xong. Tổng điểm: %.2f", exam.Title, submission.TotalScore),
				Link:    "/exam/" + submission.ID.String() + "/result",
			})

			notifier := services.NewTelegramNotifier()
			msg := fmt.Sprintf("✅ <b>Chấm điểm hoàn tất</b>\nBài thi: %s\nTổng điểm: %.2f\n\n🔗 Xem lời giải chi tiết: %s", exam.Title, submission.TotalScore, resultURL)
			go notifier.SendToUser(&user, msg)
		}
	}

	return nil
}

func GetMyExamResults(c *gin.Context) {
	userID, err := utils.GetUserIDString(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var submissions []models.Submission
	if err := config.DB.Where("user_id = ?", userID).Order("created_at desc").Find(&submissions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch results"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": submissions})
}

func GetExamResultByID(c *gin.Context) {
	id := c.Param("id")
	var submission models.Submission
	if err := config.DB.First(&submission, "id = ?", id).Error; err != nil {
		// Fallback: check if id is an exam ID for the current user
		currentUID, uErr := utils.GetUserID(c)
		if uErr == nil {
			if err2 := config.DB.Where("exam_id = ? AND user_id = ?", id, currentUID).Order("attempt_number desc, created_at desc").First(&submission).Error; err2 != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "Result not found"})
				return
			}
		} else {
			c.JSON(http.StatusNotFound, gin.H{"error": "Result not found"})
			return
		}
	}

	// Verify authorization: either submission owner or staff (admin/teacher)
	role := c.GetString("userRole")
	currentUID, err := utils.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}
	if role != "admin" && role != "teacher" {
		if submission.UserID == nil || *submission.UserID != currentUID {
			c.JSON(http.StatusForbidden, gin.H{"error": "Bạn không có quyền truy cập kết quả bài thi này"})
			return
		}
	}

	// Tự động đánh dấu đã đọc các thông báo liên quan đến bài thi này khi học sinh truy cập xem kết quả
	resultLink := "/exam/" + submission.ID.String() + "/result"
	config.DB.Model(&models.Notification{}).
		Where("user_id = ? AND link LIKE ? AND is_read = ?", currentUID, "%"+resultLink+"%", false).
		Update("is_read", true)

	var answersMap map[string]models.QuestionAnswer
	json.Unmarshal(submission.AnswersJSON, &answersMap)

	var qIDs []string
	for k := range answersMap {
		qIDs = append(qIDs, k)
	}

	var exam models.Exam
	config.DB.First(&exam, "id = ?", submission.ExamID)

	var questions []models.Question
	if len(exam.QuestionIDs) > 0 {
		config.DB.Where("id IN ? OR parent_id IN ?", []string(exam.QuestionIDs), []string(exam.QuestionIDs)).Find(&questions)
		// Sort parent questions to match exam.QuestionIDs order
		qMap := make(map[string]models.Question)
		var childQuestions []models.Question
		for _, q := range questions {
			if q.ParentID != nil && *q.ParentID != uuid.Nil {
				childQuestions = append(childQuestions, q)
			} else {
				qMap[q.ID.String()] = q
			}
		}
		var sortedQuestions []models.Question
		for _, qid := range exam.QuestionIDs {
			if q, exists := qMap[qid]; exists {
				sortedQuestions = append(sortedQuestions, q)
			}
		}
		sortedQuestions = append(sortedQuestions, childQuestions...)
		if len(sortedQuestions) > 0 {
			questions = sortedQuestions
		}
	} else if len(qIDs) > 0 {
		config.DB.Where("id IN ?", qIDs).Find(&questions)
	}

	type AttemptSummary struct {
		ID            string     `json:"id"`
		AttemptNumber int        `json:"attemptNumber"`
		TotalScore    float64    `json:"totalScore"`
		Status        string     `json:"status"`
		SubmittedAt   *time.Time `json:"submittedAt"`
		CreatedAt     time.Time  `json:"createdAt"`
	}
	var allSubs []models.Submission
	if submission.UserID != nil {
		config.DB.Select("id, attempt_number, total_score, status, submitted_at, created_at").
			Where("exam_id = ? AND user_id = ?", submission.ExamID, *submission.UserID).
			Order("attempt_number asc, created_at asc").
			Find(&allSubs)
	}
	var attempts []AttemptSummary
	for _, s := range allSubs {
		attempts = append(attempts, AttemptSummary{
			ID:            s.ID.String(),
			AttemptNumber: s.AttemptNumber,
			TotalScore:    s.TotalScore,
			Status:        string(s.Status),
			SubmittedAt:   s.SubmittedAt,
			CreatedAt:     s.CreatedAt,
		})
	}

	// Send everything back
	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": gin.H{
			"exam":       exam,
			"submission": submission,
			"questions":  questions,
			"attempts":   attempts,
		},
	})
}

func AppealExamResult(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		QuestionID    string `json:"detailId"` // Repurposing detailId field from frontend for questionId
		AppealMessage string `json:"appealMessage"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	currentUID, err := utils.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var submission models.Submission
	if err := config.DB.First(&submission, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Submission not found"})
		return
	}

	if submission.UserID == nil || *submission.UserID != currentUID {
		c.JSON(http.StatusForbidden, gin.H{"error": "Bạn không có quyền gửi kháng cáo cho bài thi này"})
		return
	}

	var answersMap map[string]models.QuestionAnswer
	if err := json.Unmarshal(submission.AnswersJSON, &answersMap); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to parse answers"})
		return
	}

	ans, exists := answersMap[req.QuestionID]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Question answer not found in submission"})
		return
	}

	ans.Appeal.IsAppealed = true
	ans.Appeal.Status = models.AppealPending
	ans.Appeal.Message = req.AppealMessage
	answersMap[req.QuestionID] = ans

	updatedJSONBytes, _ := json.Marshal(answersMap)
	submission.AnswersJSON = updatedJSONBytes
	config.DB.Save(&submission)

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Kháng cáo đã được gửi và đang chờ duyệt."})
}

func GetAppeals(c *gin.Context) {
	type AppealResponse struct {
		SubmissionID  string     `json:"resultId"` // Kept resultId for frontend compatibility
		QuestionID    string     `json:"detailId"` // Kept detailId for frontend compatibility
		ExamName      string     `json:"examName"`
		StudentID     string     `json:"studentId"`
		StudentName   string     `json:"studentName"`
		StudentEmail  string     `json:"studentEmail"`
		SubmittedAt   *time.Time `json:"submittedAt"`
		Question      string     `json:"question"`
		StudentAnswer string     `json:"studentAnswer"`
		AIExplanation string     `json:"aiExplanation"`
		Score         float64    `json:"score"`
		MaxScore      float64    `json:"maxScore"`
		AppealMessage string     `json:"appealMessage"`
	}

	var submissions []models.Submission
	// Batch search for pending appeals.
	if err := config.DB.Where("answers_json::text LIKE ?", "%\"status\":\"PENDING\"%").Order("created_at desc").Find(&submissions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch appeals"})
		return
	}

	if len(submissions) == 0 {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": []AppealResponse{}})
		return
	}

	type pendingItem struct {
		sub models.Submission
		qID string
		ans models.QuestionAnswer
	}

	var pendingItems []pendingItem
	examIDSet := make(map[uuid.UUID]struct{})
	userIDSet := make(map[uuid.UUID]struct{})
	questionIDSet := make(map[string]struct{})

	for _, sub := range submissions {
		var answersMap map[string]models.QuestionAnswer
		if err := json.Unmarshal(sub.AnswersJSON, &answersMap); err != nil {
			continue
		}

		for qID, ans := range answersMap {
			if ans.Appeal.IsAppealed && ans.Appeal.Status == models.AppealPending {
				pendingItems = append(pendingItems, pendingItem{
					sub: sub,
					qID: qID,
					ans: ans,
				})
				examIDSet[sub.ExamID] = struct{}{}
				if sub.UserID != nil {
					userIDSet[*sub.UserID] = struct{}{}
				}
				questionIDSet[qID] = struct{}{}
			}
		}
	}

	if len(pendingItems) == 0 {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": []AppealResponse{}})
		return
	}

	// Batch fetch Exams (1 query)
	examMap := make(map[uuid.UUID]models.Exam)
	examIDs := make([]uuid.UUID, 0, len(examIDSet))
	for id := range examIDSet {
		examIDs = append(examIDs, id)
	}
	if len(examIDs) > 0 {
		var exams []models.Exam
		config.DB.Select("id, title, exam_code").Where("id IN ?", examIDs).Find(&exams)
		for _, e := range exams {
			examMap[e.ID] = e
		}
	}

	// Batch fetch Users (1 query)
	userMap := make(map[uuid.UUID]models.User)
	userIDs := make([]uuid.UUID, 0, len(userIDSet))
	for id := range userIDSet {
		userIDs = append(userIDs, id)
	}
	if len(userIDs) > 0 {
		var users []models.User
		config.DB.Select("id, full_name, email").Where("id IN ?", userIDs).Find(&users)
		for _, u := range users {
			userMap[u.ID] = u
		}
	}

	// Batch fetch Questions (1 query)
	questionMap := make(map[string]models.Question)
	questionIDs := make([]string, 0, len(questionIDSet))
	for id := range questionIDSet {
		questionIDs = append(questionIDs, id)
	}
	if len(questionIDs) > 0 {
		var questions []models.Question
		config.DB.Select("id, content, solution_guide, general_method, point").Where("id IN ?", questionIDs).Find(&questions)
		for _, q := range questions {
			questionMap[q.ID.String()] = q
		}
	}

	response := make([]AppealResponse, 0, len(pendingItems))
	for _, item := range pendingItems {
		sub := item.sub
		qID := item.qID
		ans := item.ans
		exam := examMap[sub.ExamID]
		q := questionMap[qID]

		studentName := "Học sinh"
		studentEmail := ""
		studentIDStr := ""
		if sub.UserID != nil {
			studentIDStr = sub.UserID.String()
			if u, ok := userMap[*sub.UserID]; ok {
				if u.FullName != "" {
					studentName = u.FullName
				}
				studentEmail = u.Email
			}
		}

		response = append(response, AppealResponse{
			SubmissionID:  sub.ID.String(),
			QuestionID:    qID,
			ExamName:      exam.Title,
			StudentID:    studentIDStr,
			StudentName:  studentName,
			StudentEmail: studentEmail,
			SubmittedAt:  sub.SubmittedAt,
			Question:      q.Content,
			StudentAnswer: ans.StudentAnswer,
			AIExplanation: ans.AIExplanation,
			Score:         ans.Score,
			MaxScore:      float64(q.DifficultyPoint),
			AppealMessage: ans.Appeal.Message,
		})
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": response})
}

func ResolveAppeal(c *gin.Context) {
	// The frontend passes the submissionID via path param
	id := c.Param("id") 
	var req struct {
		QuestionID      string  `json:"detailId"` // Reused detailId field 
		Status          string  `json:"status"` // APPROVED, REJECTED
		NewScore        float64 `json:"newScore"`
		TeacherFeedback string  `json:"teacherFeedback"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request payload"})
		return
	}

	var submission models.Submission
	if err := config.DB.First(&submission, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Submission not found"})
		return
	}

	var answersMap map[string]models.QuestionAnswer
	json.Unmarshal(submission.AnswersJSON, &answersMap)

	ans, exists := answersMap[req.QuestionID]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Question answer not found"})
		return
	}

	oldScore := ans.Score

	ans.Appeal.Status = models.AppealStatus(req.Status)
	ans.Appeal.TeacherFeedback = req.TeacherFeedback
	if req.Status == "APPROVED" {
		ans.Score = req.NewScore
		if req.NewScore > 0 {
			ans.IsCorrect = true
		} else {
			ans.IsCorrect = false
		}
	}
	
	answersMap[req.QuestionID] = ans
	updatedJSONBytes, _ := json.Marshal(answersMap)
	submission.AnswersJSON = updatedJSONBytes

	if req.Status == "APPROVED" {
		scoreDiff := req.NewScore - oldScore
		submission.TotalScore += scoreDiff
	}

	config.DB.Save(&submission)

	if submission.UserID != nil {
		resultURL := fmt.Sprintf("%s/exam/%s/result", config.Env.FrontendURL, submission.ID.String())
		config.DB.Create(&models.Notification{
			UserID:  *submission.UserID,
			Title:   "Kết quả kháng cáo",
			Message: fmt.Sprintf("Kháng cáo của bạn đã được giáo viên phản hồi: %s", req.TeacherFeedback),
			Link:    "/exam/" + submission.ID.String() + "/result",
		})

		var user models.User
		if err := config.DB.First(&user, "id = ?", submission.UserID).Error; err == nil {
			notifier := services.NewTelegramNotifier()
			msg := fmt.Sprintf("🔔 <b>Kết quả kháng cáo bài thi</b>\nGiáo viên đã phản hồi: %s\nĐiểm cập nhật: %.2f\n\n🔗 Xem chi tiết: %s", req.TeacherFeedback, submission.TotalScore, resultURL)
			go notifier.SendToUser(&user, msg)
		}
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Đã duyệt kháng cáo"})
}

type NeedsReviewResponse struct {
	SubmissionID string    `json:"submissionId"`
	ExamID       string    `json:"examId"`
	ExamName     string    `json:"examName"`
	StudentID    string    `json:"studentId"`
	StudentName  string    `json:"studentName"`
	StudentEmail string    `json:"studentEmail"`
	SubmittedAt  time.Time `json:"submittedAt"`
	Status       string    `json:"status"`
}

func GetNeedsReviewSubmissions(c *gin.Context) {
	var submissions []models.Submission
	limit := 50
	if l := c.Query("limit"); l != "" {
		if parsedL, err := strconv.Atoi(l); err == nil && parsedL > 0 && parsedL <= 100 {
			limit = parsedL
		}
	}
	offset := 0
	if p := c.Query("page"); p != "" {
		if parsedP, err := strconv.Atoi(p); err == nil && parsedP > 1 {
			offset = (parsedP - 1) * limit
		}
	}

	if err := config.DB.Select("id, exam_id, user_id, submitted_at, created_at, status").
		Where("status = ?", models.StatusNeedsReview).
		Order("created_at desc").
		Limit(limit).Offset(offset).Find(&submissions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch submissions for review"})
		return
	}

	if len(submissions) == 0 {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": []NeedsReviewResponse{}})
		return
	}

	// Batch load exams & users
	examIDSet := make(map[uuid.UUID]struct{})
	userIDSet := make(map[uuid.UUID]struct{})
	for _, sub := range submissions {
		examIDSet[sub.ExamID] = struct{}{}
		if sub.UserID != nil {
			userIDSet[*sub.UserID] = struct{}{}
		}
	}

	examMap := make(map[uuid.UUID]models.Exam)
	examIDs := make([]uuid.UUID, 0, len(examIDSet))
	for id := range examIDSet {
		examIDs = append(examIDs, id)
	}
	if len(examIDs) > 0 {
		var exams []models.Exam
		config.DB.Select("id, title, exam_code").Where("id IN ?", examIDs).Find(&exams)
		for _, e := range exams {
			examMap[e.ID] = e
		}
	}

	userMap := make(map[uuid.UUID]models.User)
	userIDs := make([]uuid.UUID, 0, len(userIDSet))
	for id := range userIDSet {
		userIDs = append(userIDs, id)
	}
	if len(userIDs) > 0 {
		var users []models.User
		config.DB.Select("id, full_name, email").Where("id IN ?", userIDs).Find(&users)
		for _, u := range users {
			userMap[u.ID] = u
		}
	}

	response := make([]NeedsReviewResponse, 0, len(submissions))
	for _, sub := range submissions {
		exam := examMap[sub.ExamID]

		studentName := "Học sinh"
		studentEmail := ""
		studentIDStr := ""
		if sub.UserID != nil {
			studentIDStr = sub.UserID.String()
			if u, ok := userMap[*sub.UserID]; ok {
				if u.FullName != "" {
					studentName = u.FullName
				}
				studentEmail = u.Email
			}
		}

		submittedTime := time.Now()
		if sub.SubmittedAt != nil {
			submittedTime = *sub.SubmittedAt
		}

		response = append(response, NeedsReviewResponse{
			SubmissionID: sub.ID.String(),
			ExamID:       sub.ExamID.String(),
			ExamName:     exam.Title,
			StudentID:    studentIDStr,
			StudentName:  studentName,
			StudentEmail: studentEmail,
			SubmittedAt:  submittedTime,
			Status:       string(sub.Status),
		})
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": response})
}

func ResolveSubmissionReview(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		Answers                      map[string]models.QuestionAnswer `json:"answers"`
		TotalScore                   float64                          `json:"totalScore"`
		OverallEssayFeedback         string                           `json:"overallEssayFeedback"`
		OverallComprehensionFeedback string                           `json:"overallComprehensionFeedback"`
		TeacherFeedback              string                           `json:"teacherFeedback"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request payload"})
		return
	}

	var submission models.Submission
	if err := config.DB.First(&submission, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Submission not found"})
		return
	}

	updatedJSONBytes, err := json.Marshal(req.Answers)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to marshal answers"})
		return
	}

	submission.AnswersJSON = updatedJSONBytes
	submission.TotalScore = req.TotalScore
	submission.OverallEssayFeedback = req.OverallEssayFeedback
	submission.OverallComprehensionFeedback = req.OverallComprehensionFeedback
	submission.Status = models.StatusGraded

	if err := config.DB.Save(&submission).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save submission"})
		return
	}

	if submission.UserID != nil {
		resultURL := fmt.Sprintf("%s/exam/%s/result", config.Env.FrontendURL, submission.ID.String())
		msgText := "Bài thi của bạn đã được giáo viên duyệt chấm hoàn tất."
		if req.TeacherFeedback != "" {
			msgText = fmt.Sprintf("Bài thi của bạn đã được giáo viên chấm xong: %s", req.TeacherFeedback)
		}

		config.DB.Create(&models.Notification{
			UserID:  *submission.UserID,
			Title:   "Hoàn tất chấm điểm thủ công",
			Message: msgText,
			Link:    "/exam/" + submission.ID.String() + "/result",
		})

		var user models.User
		if err := config.DB.First(&user, "id = ?", submission.UserID).Error; err == nil {
			notifier := services.NewTelegramNotifier()
			msg := fmt.Sprintf("✅ <b>Chấm điểm hoàn tất bởi Giáo viên</b>\nTổng điểm: %.2f\nNhận xét: %s\n\n🔗 Xem chi tiết: %s", submission.TotalScore, msgText, resultURL)
			go notifier.SendToUser(&user, msg)
		}
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Đã hoàn tất chấm điểm thủ công"})
}
