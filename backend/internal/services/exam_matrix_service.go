package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/modeptrai/exam-model-backend/internal/data/exam_matrices"
	"github.com/modeptrai/exam-model-backend/internal/utils"
)

type ExamMatrixItem struct {
	Code         string  `json:"code"`
	Strand       string  `json:"strand"`
	Topic        string  `json:"topic"`
	Level        string  `json:"level"`
	QuestionType string  `json:"questionType"`
	Points       float64 `json:"points"`
	Requirement  string  `json:"requirement"`
}

type ExamMatrix struct {
	ID              string           `json:"id"`
	Title           string           `json:"title"`
	Grade           string           `json:"grade"`
	Term            string           `json:"term"`
	DurationMinutes int              `json:"durationMinutes"`
	TotalPoints     float64          `json:"totalPoints"`
	Items           []ExamMatrixItem `json:"items"`
}

type ExamMatrixSummary struct {
	ID              string  `json:"id"`
	Title           string  `json:"title"`
	Grade           string  `json:"grade"`
	Term            string  `json:"term"`
	DurationMinutes int     `json:"durationMinutes"`
	TotalPoints     float64 `json:"totalPoints"`
	ItemCount       int     `json:"itemCount"`
}

type GeneratedMatrixQuestion struct {
	Code          string `json:"code"`
	Content       string `json:"content"`
	CorrectAnswer string `json:"correctAnswer"`
	SolutionGuide string `json:"solutionGuide"`
}

// ListExamMatrices returns metadata for all embedded exam matrices.
func ListExamMatrices() ([]ExamMatrixSummary, error) {
	entries, err := exam_matrices.FS.ReadDir(".")
	if err != nil {
		return nil, fmt.Errorf("read exam_matrices dir: %w", err)
	}

	var list []ExamMatrixSummary
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		raw, err := exam_matrices.FS.ReadFile(entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read matrix %s: %w", entry.Name(), err)
		}
		var m ExamMatrix
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("parse matrix %s: %w", entry.Name(), err)
		}
		list = append(list, ExamMatrixSummary{
			ID:              m.ID,
			Title:           m.Title,
			Grade:           m.Grade,
			Term:            m.Term,
			DurationMinutes: m.DurationMinutes,
			TotalPoints:     m.TotalPoints,
			ItemCount:       len(m.Items),
		})
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].Grade != list[j].Grade {
			return list[i].Grade < list[j].Grade
		}
		return list[i].ID < list[j].ID
	})
	return list, nil
}

// GetExamMatrix loads a single embedded matrix by its ID.
func GetExamMatrix(id string) (*ExamMatrix, error) {
	cleanID := strings.TrimSpace(id)
	if cleanID == "" || strings.Contains(cleanID, "/") || strings.Contains(cleanID, "..") {
		return nil, fmt.Errorf("invalid matrix id")
	}
	raw, err := exam_matrices.FS.ReadFile(cleanID + ".json")
	if err != nil {
		return nil, fmt.Errorf("matrix %q not found: %w", cleanID, err)
	}
	var m ExamMatrix
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parse matrix %q: %w", cleanID, err)
	}
	return &m, nil
}

// GenerateQuestionsFromMatrix uses Gemini to generate a full set of questions matching the matrix specification.
func GenerateQuestionsFromMatrix(matrix *ExamMatrix) ([]GeneratedMatrixQuestion, error) {
	if matrix == nil || len(matrix.Items) == 0 {
		return nil, fmt.Errorf("matrix is empty")
	}

	specBytes, _ := json.MarshalIndent(matrix.Items, "", "  ")
	prompt := fmt.Sprintf(`Bạn là giáo viên Toán THCS xuất sắc tại Việt Nam.
Hãy soạn bộ %d câu hỏi/ý hỏi Toán lớp %s (%s) khớp CHÍNH XÁC 100%% với Bản đặc tả sau:

%s

Yêu cầu bắt buộc:
1. Trả về ĐÚNG 1 mảng JSON hợp lệ (không bọc markdown, không giải thích thêm), mỗi phần tử tương ứng 1 mục theo đúng thứ tự và trường "code":
   [{"code": "...", "content": "...", "correctAnswer": "...", "solutionGuide": "..."}]
2. Mọi công thức toán học phải dùng cú pháp LaTeX/KaTeX chuẩn bọc trong $...$ (ví dụ: $\\sqrt{x}$, $\\frac{a}{b}$).
3. "content": Đề bài đầy đủ, rõ ràng, có bối cảnh thực tế nếu đặc tả yêu cầu. Với các ý chung một bài (như Câu I.1, I.2, I.3 hoặc Câu IV.1, IV.2, IV.3), mỗi ý phải tự đủ giả thiết để học sinh đọc độc lập vẫn làm được.
4. "correctAnswer": Đáp án ngắn gọn hoặc kết quả cuối cùng.
5. "solutionGuide": Lời giải chi tiết từng bước chuẩn sư phạm.`,
		len(matrix.Items), matrix.Grade, matrix.Term, string(specBytes))

	reqBody := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"parts": []map[string]interface{}{
					{"text": prompt},
				},
			},
		},
		"generationConfig": map[string]interface{}{
			"temperature":      0.4,
			"responseMimeType": "application/json",
		},
	}
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	if utils.GlobalGeminiPool == nil || utils.GlobalGeminiPool.KeyCount() == 0 {
		return nil, fmt.Errorf("GEMINI_API_KEY chưa được cấu hình trên server")
	}

	client := &http.Client{Timeout: 90 * time.Second}
	var respBytes []byte
	var lastStatus int
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt*2) * time.Second)
		}
		resp, err := utils.GlobalGeminiPool.ExecuteWithRetry(func(apiKey string) (*http.Response, error) {
			url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/gemini-3.5-flash-lite:generateContent?key=%s", apiKey)
			req, reqErr := http.NewRequest(http.MethodPost, url, bytes.NewReader(bodyBytes))
			if reqErr != nil {
				return nil, reqErr
			}
			req.Header.Set("Content-Type", "application/json")
			return client.Do(req)
		})
		if err != nil {
			return nil, fmt.Errorf("gemini request failed: %w", err)
		}
		respBytes, err = io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		lastStatus = resp.StatusCode
		if resp.StatusCode == http.StatusOK {
			break
		}
		if resp.StatusCode != http.StatusServiceUnavailable && resp.StatusCode != http.StatusTooManyRequests {
			return nil, fmt.Errorf("gemini returned status %d: %s", resp.StatusCode, string(respBytes))
		}
	}
	if lastStatus != http.StatusOK {
		return nil, fmt.Errorf("gemini returned status %d: %s", lastStatus, string(respBytes))
	}

	var geminiResp struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBytes, &geminiResp); err != nil {
		return nil, fmt.Errorf("decode gemini response: %w", err)
	}
	if len(geminiResp.Candidates) == 0 || len(geminiResp.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("gemini returned empty candidates")
	}

	rawText := strings.TrimSpace(geminiResp.Candidates[0].Content.Parts[0].Text)
	rawText = strings.TrimPrefix(rawText, "```json")
	rawText = strings.TrimPrefix(rawText, "```")
	rawText = strings.TrimSuffix(rawText, "```")
	rawText = strings.TrimSpace(rawText)

	var generated []GeneratedMatrixQuestion
	if err := json.Unmarshal([]byte(rawText), &generated); err != nil {
		sanitized := sanitizeJSONBackslashes(rawText)
		if err2 := json.Unmarshal([]byte(sanitized), &generated); err2 != nil {
			return nil, fmt.Errorf("parse generated questions JSON: %w", err)
		}
	}
	return generated, nil
}

// sanitizeJSONBackslashes escapes stray LaTeX backslashes (e.g. \in, \sqrt, \frac)
// that AI models sometimes emit unescaped inside JSON string literals.
func sanitizeJSONBackslashes(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 16)
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			next := s[i+1]
			switch next {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't', 'u':
				b.WriteByte(s[i])
				b.WriteByte(next)
				i++
			default:
				b.WriteString(`\\`)
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
