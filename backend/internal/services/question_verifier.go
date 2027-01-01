package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/modeptrai/exam-model-backend/internal/utils"
)

// VerifyQuestionInput represents a single question to be verified by AI.
type VerifyQuestionInput struct {
	ID            string   `json:"id"`
	Type          string   `json:"type"`          // "Trắc nghiệm", "Tự luận", "Trả lời ngắn"
	Content       string   `json:"content"`
	Options       []string `json:"options"`
	CorrectAnswer string   `json:"correctAnswer"`
	SolutionGuide any      `json:"solutionGuide"`
}

// VerifyQuestionResult represents AI's verdict for one question.
type VerifyQuestionResult struct {
	ID           string `json:"id"`
	SelfSolution string `json:"selfSolution,omitempty"`
	Status       string `json:"status"` // "pass" | "reject"
	Reason       string `json:"reason"`
}

// VerifyQuestionsAI checks a batch of questions using Gemini AI via GlobalGeminiPool.
func VerifyQuestionsAI(ctx context.Context, items []VerifyQuestionInput) ([]VerifyQuestionResult, error) {
	if len(items) == 0 {
		return []VerifyQuestionResult{}, nil
	}
	if utils.GlobalGeminiPool == nil || utils.GlobalGeminiPool.KeyCount() == 0 {
		utils.InitGlobalGeminiPool()
	}
	if utils.GlobalGeminiPool == nil || utils.GlobalGeminiPool.KeyCount() == 0 {
		return nil, errors.New("chưa cấu hình GEMINI_API_KEY")
	}

	apiKey, err := utils.GlobalGeminiPool.GetActiveKey()
	if err != nil {
		return nil, fmt.Errorf("không thể lấy API key Gemini: %w", err)
	}

	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}

	prompt := fmt.Sprintf(`Bạn là chuyên gia thẩm định đề thi Toán học Việt Nam cực kỳ nghiêm khắc (theo chuẩn chương trình GDPT 2018).

Nhiệm vụ của bạn là ĐỘC LẬP TỰ GIẢI từng câu hỏi trong danh sách đầu vào (tạm bỏ qua "correctAnswer" và "solutionGuide" khi đang giải), sau đó mới đối chiếu để thẩm định tính chính xác tuyệt đối.

### QUY TRÌNH THẨM ĐỊNH CHO TỪNG CÂU HỎI:
1. Kiểm tra đề bài ("content"):
   - Đề bài thiếu dữ kiện, mâu thuẫn, diễn đạt mơ hồ gây hiểu nhầm, hoặc lỗi cú pháp LaTeX làm sai lệch nghĩa -> "reject".
2. Tự giải độc lập:
   - Tự tính toán từng bước ngắn gọn, chính xác (chú ý dấu, điều kiện xác định, đơn vị đo, quy tắc làm tròn) để ra kết quả cuối cùng của riêng bạn.
3. Đối chiếu đáp án và lời giải:
   - Với câu "Trắc nghiệm":
     - Kết quả bạn giải khác "correctAnswer", hoặc "correctAnswer" không khớp chính xác với bất kỳ mục nào trong "options" -> "reject".
     - Có từ 2 phương án trở lên trong "options" trùng nhau hoặc đều đúng -> "reject".
     - Không có phương án nào đúng trong "options" -> "reject".
   - Với câu "Trả lời ngắn" hoặc "Tự luận":
     - Kết quả bạn giải khác "correctAnswer" (bao gồm sai đơn vị hoặc sai quy tắc làm tròn nếu đề có yêu cầu; chấp nhận dạng tương đương toán học như 0.5 và 1/2 nếu đề không quy định định dạng) -> "reject".
   - Với TẤT CẢ các loại câu hỏi (kiểm tra "solutionGuide"):
     - Các bước trong "solutionGuide" sai phép tính, lập luận sai, nhảy bước vô lý, hoặc mâu thuẫn với đề bài / "correctAnswer" -> "reject".
4. Kết luận:
   - Chỉ đánh dấu "pass" khi ĐỀ BÀI + ĐÁP ÁN + HƯỚNG DẪN GIẢI hoàn toàn chính xác, chặt chẽ và không có bất kỳ lỗi nào ở trên.

### DỮ LIỆU ĐẦU VÀO:
%s

### ĐỊNH DẠNG ĐẦU RA (BẮT BUỘC):
- Trả về DUY NHẤT một mảng JSON hợp lệ, KHÔNG bọc trong markdown code fences, KHÔNG thêm bất kỳ lời giải thích nào bên ngoài.
- Giữ nguyên "id" và đủ số lượng câu hỏi như đầu vào.
- Bắt buộc ghi "selfSolution" TRƯỚC "status".
- Nếu "status" là "pass", để "reason": "".
- Lưu ý an toàn JSON: khi viết công thức toán trong chuỗi, dùng ký tự thường (ví dụ: x^2, 1/2) hoặc escape đúng chuẩn (\\) để không làm hỏng cú pháp JSON.

[
  {
    "id": "<id giữ nguyên>",
    "selfSolution": "<Tóm tắt 1-3 bước tự giải và kết quả cuối cùng>",
    "status": "pass",
    "reason": ""
  },
  {
    "id": "<id giữ nguyên>",
    "selfSolution": "<Tóm tắt 1-3 bước tự giải và kết quả cuối cùng>",
    "status": "reject",
    "reason": "<Nêu ngắn gọn, cụ thể lỗi sai bằng tiếng Việt. Ví dụ: Đáp án đúng là 14 nhưng correctAnswer ghi 12>"
  }
]`, string(itemsJSON))

	payload := map[string]any{
		"contents": []map[string]any{
			{"parts": []map[string]string{{"text": prompt}}},
		},
		"generationConfig": map[string]any{
			"temperature":      0.1,
			"responseMimeType": "application/json",
		},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	models := []string{"gemini-2.5-flash", "gemini-2.0-flash"}
	var respBody []byte
	var lastErr error

	for _, model := range models {
		url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", model, apiKey)
		reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, url, bytes.NewReader(bodyBytes))
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(httpReq)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		b, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			respBody = b
			lastErr = nil
			break
		}
		lastErr = fmt.Errorf("AI trả về mã lỗi %d (%s)", resp.StatusCode, model)
	}

	if lastErr != nil {
		return nil, lastErr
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
	if err := json.Unmarshal(respBody, &geminiResp); err != nil {
		return nil, fmt.Errorf("lỗi parse phản hồi Gemini: %w", err)
	}
	if len(geminiResp.Candidates) == 0 || len(geminiResp.Candidates[0].Content.Parts) == 0 {
		return nil, errors.New("AI không trả về kết quả kiểm tra")
	}

	raw := strings.TrimSpace(geminiResp.Candidates[0].Content.Parts[0].Text)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)

	var results []VerifyQuestionResult
	if err := json.Unmarshal([]byte(raw), &results); err != nil {
		return nil, fmt.Errorf("không thể parse JSON kết quả kiểm tra: %w", err)
	}
	return results, nil
}
