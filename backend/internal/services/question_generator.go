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

// GenerateQuestionsByTopicRequest represents the request payload to generate math questions
// from a specific dangToan (problem type) in a lecture using Gemini AI.
type GenerateQuestionsByTopicRequest struct {
	Grade          int    `json:"grade"`
	Topic          string `json:"topic"`
	DangToanName   string `json:"dangToanName"`
	MethodContent  string `json:"methodContent"`
	QuestionType   string `json:"questionType"` // "Trắc nghiệm", "Tự luận", "Trả lời ngắn", or "Hỗn hợp"
	Cate           string `json:"cate"`         // "practice" or "exam"
	NhanBiet       int    `json:"nhanBiet"`
	ThauHieu       int    `json:"thauHieu"`
	VanDung        int    `json:"vanDung"`
	VanDungCao     int    `json:"vanDungCao"`
}

// GeneratedQuestionDTO matches the frontend question creator shape (aligned with models.Question).
type GeneratedQuestionDTO struct {
	TypeQuestion    string   `json:"type_question"`
	Type            string   `json:"type"`
	Cate            string   `json:"cate"`
	Grade           int      `json:"grade"`
	Topic           string   `json:"topic"`
	Content         string   `json:"content"`
	Options         []string `json:"options"`
	CorrectAnswer   string   `json:"correctAnswer"`
	DifficultyLevel string   `json:"difficultyLevel"`
	DifficultyPoint float32  `json:"difficultyPoint"`
	Point           float32  `json:"point"`
	Tags            []string `json:"tags"`
	SolutionGuide   any      `json:"solutionGuide"`
	Hint            string   `json:"hint"`
	QuickSolveTips  string   `json:"quickSolveTips"`
	GeneralMethod   string            `json:"generalMethod"`
	Mistakes        string            `json:"mistakes"`
	ProblemTypeCode string            `json:"problemTypeCode,omitempty"`
	ExpectedTimeS   int               `json:"expectedTimeS,omitempty"`
	ErrorTags       map[string]string `json:"errorTags,omitempty"`
}

func (r GenerateQuestionsByTopicRequest) TotalCount() int {
	return r.NhanBiet + r.ThauHieu + r.VanDung + r.VanDungCao
}

func (r GenerateQuestionsByTopicRequest) Validate() error {
	if strings.TrimSpace(r.DangToanName) == "" && strings.TrimSpace(r.Topic) == "" {
		return errors.New("vui lòng cung cấp tên dạng toán hoặc chuyên đề")
	}
	if r.NhanBiet < 0 || r.ThauHieu < 0 || r.VanDung < 0 || r.VanDungCao < 0 {
		return errors.New("số lượng câu hỏi không được âm")
	}
	total := r.TotalCount()
	if total <= 0 {
		return errors.New("vui lòng chọn ít nhất 1 câu hỏi")
	}
	if total > 5 {
		return errors.New("chỉ được tạo tối đa 5 câu hỏi mỗi lần để đảm bảo tốc độ và độ chính xác")
	}
	return nil
}

// GenerateQuestionsByTopic calls Gemini to generate math questions strictly matching models.Question.
// Returns the generated questions, an optional friendly fallback notice, and any error.
func GenerateQuestionsByTopic(ctx context.Context, req GenerateQuestionsByTopicRequest) ([]GeneratedQuestionDTO, string, error) {
	if err := req.Validate(); err != nil {
		return nil, "", err
	}

	if req.Cate != "exam" && req.Cate != "theory" {
		req.Cate = "practice"
	}
	if req.QuestionType == "" {
		req.QuestionType = "Hỗn hợp"
	}
	if req.Grade <= 0 {
		req.Grade = 8
	}

	if utils.GlobalGeminiPool == nil || utils.GlobalGeminiPool.KeyCount() == 0 {
		utils.InitGlobalGeminiPool()
	}
	if utils.GlobalGeminiPool == nil || utils.GlobalGeminiPool.KeyCount() == 0 {
		return nil, "", errors.New("chưa cấu hình GEMINI_API_KEY")
	}

	apiKey, err := utils.GlobalGeminiPool.GetActiveKey()
	if err != nil {
		return nil, "", fmt.Errorf("không thể lấy API key Gemini: %w", err)
	}

	prompt := buildGenerateByTopicPrompt(req)

	payload := map[string]any{
		"contents": []map[string]any{
			{
				"parts": []map[string]any{
					{"text": prompt},
				},
			},
		},
		"generationConfig": map[string]any{
			"temperature":      0.4,
			"responseMimeType": "application/json",
		},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, "", fmt.Errorf("lỗi tạo request JSON: %w", err)
	}

	modelsToTry := []string{
		"gemini-3.5-flash-lite",
		"gemini-3.5-flash",
		"gemini-3.6-flash",
	}

	var respBody []byte
	var lastErr error
	fallbackNotice := ""
	allOverloaded := true

	for idx, model := range modelsToTry {
		endpoint := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", model, apiKey)

		httpCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		httpReq, err := http.NewRequestWithContext(httpCtx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			cancel()
			allOverloaded = false
			lastErr = fmt.Errorf("lỗi khởi tạo HTTP request: %w", err)
			continue
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(httpReq)
		if err != nil {
			cancel()
			lastErr = fmt.Errorf("lỗi kết nối Gemini (%s): %w", model, err)
			continue
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		cancel()

		if readErr != nil {
			allOverloaded = false
			lastErr = fmt.Errorf("lỗi đọc phản hồi Gemini (%s): %w", model, readErr)
			continue
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			respBody = body
			lastErr = nil
			if idx > 0 {
				fallbackNotice = fmt.Sprintf("Model AI chính đang quá tải tạm thời, hệ thống đã tự động chuyển sang model dự phòng (%s) và tạo thành công.", model)
			}
			break
		}

		isTransient := resp.StatusCode == http.StatusTooManyRequests ||
			resp.StatusCode == http.StatusServiceUnavailable ||
			resp.StatusCode == http.StatusInternalServerError ||
			resp.StatusCode == http.StatusNotFound

		if isTransient {
			lastErr = fmt.Errorf("hệ thống AI (%s) đang quá tải tạm thời (%d)", model, resp.StatusCode)
			continue
		}

		allOverloaded = false
		lastErr = fmt.Errorf("không thể tạo câu hỏi lúc này (mã lỗi %d). Thầy cô vui lòng thử lại sau.", resp.StatusCode)
		break
	}

	if lastErr != nil {
		if allOverloaded {
			return nil, "", errors.New("Hệ thống AI đang quá tải tạm thời ở tất cả model dự phòng. Thầy cô vui lòng thử lại sau vài giây.")
		}
		return nil, "", lastErr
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
		return nil, "", fmt.Errorf("lỗi parse phản hồi Gemini: %w", err)
	}
	if len(geminiResp.Candidates) == 0 || len(geminiResp.Candidates[0].Content.Parts) == 0 {
		return nil, "", errors.New("AI không trả về nội dung câu hỏi")
	}

	rawText := strings.TrimSpace(geminiResp.Candidates[0].Content.Parts[0].Text)
	rawText = strings.TrimPrefix(rawText, "```json")
	rawText = strings.TrimPrefix(rawText, "```")
	rawText = strings.TrimSuffix(rawText, "```")
	rawText = strings.TrimSpace(rawText)

	var questions []GeneratedQuestionDTO
	if err := json.Unmarshal([]byte(rawText), &questions); err != nil {
		return nil, "", fmt.Errorf("không thể parse danh sách câu hỏi JSON từ AI: %w", err)
	}

	for i := range questions {
		questions[i].TypeQuestion = "single"
		questions[i].Cate = req.Cate
		if questions[i].Grade <= 0 {
			questions[i].Grade = req.Grade
		}
		if strings.TrimSpace(questions[i].Topic) == "" {
			questions[i].Topic = req.Topic
		}
		if questions[i].Options == nil {
			questions[i].Options = []string{}
		}
		if questions[i].Tags == nil {
			questions[i].Tags = []string{}
		}
		if questions[i].ErrorTags == nil {
			questions[i].ErrorTags = map[string]string{}
		}
	}

	return questions, fallbackNotice, nil
}

func buildGenerateByTopicPrompt(req GenerateQuestionsByTopicRequest) string {
	methodSection := ""
	if strings.TrimSpace(req.MethodContent) != "" {
		methodSection = fmt.Sprintf("\nPhương pháp giải / Nội dung tham khảo:\n%s\n", req.MethodContent)
	}

	theorySection := ""
	if strings.HasPrefix(strings.TrimSpace(req.DangToanName), "Kiến thức về ") ||
		strings.HasPrefix(strings.TrimSpace(req.DangToanName), "Kiểm tra lý thuyết:") {
		theorySection = `
YÊU CẦU ĐẶC BIỆT CHO BỘ CÂU HỎI KIỂM TRA LÝ THUYẾT ("CỔNG KIỂM DUYỆT BẮT BUỘC"):
- Bối cảnh: Học sinh thường ngại đọc lý thuyết. Bộ câu hỏi này đóng vai trò là "cổng kiểm duyệt bắt buộc" (học sinh không được quay lại trang bài giảng khi làm bài và phải đạt > 8 điểm mới được mở khóa bài tập).
- Thuần lý thuyết, KHÔNG ra bài tập tính toán: Chỉ tập trung hỏi về định nghĩa, khái niệm, công thức, quy tắc, tính chất cốt lõi và các trường hợp đặc biệt của bài học (ví dụ: Nêu định nghĩa đơn thức; Công thức tính diện tích hình thang là gì?; Cách tìm hai số khi biết tổng và tích...).
- Mục đích: Ép học sinh phải thực sự hiểu và ghi nhớ khung kiến thức nền tảng trước khi bắt tay vào giải bài tập.
- Độ khó: Rõ ràng, chuẩn xác, sát với nội dung bài giảng để học sinh đã học bài có thể đạt trên 8 điểm.
`
	}

	return fmt.Sprintf(`Bạn là chuyên gia biên soạn đề thi Toán học Việt Nam (GDPT 2018) cho học sinh Lớp %d.
Hãy tạo ĐÚNG %d câu hỏi mới hoàn toàn (không sao chép nguyên văn sách giáo khoa) thuộc:
- Chuyên đề: %s
- Dạng toán: %s
%s%s
PHÂN BỔ MỨC ĐỘ BẮT BUỘC:
- Nhận biết: %d câu (difficultyLevel: "Nhận biết", difficultyPoint: 1)
- Thấu hiểu: %d câu (difficultyLevel: "Thông hiểu", difficultyPoint: 2)
- Vận dụng: %d câu (difficultyLevel: "Vận dụng", difficultyPoint: 3)
- Vận dụng cao: %d câu (difficultyLevel: "Vận dụng cao", difficultyPoint: 4)

LOẠI CÂU HỎI YÊU CẦU: %s
(Nếu "Hỗn hợp", hãy kết hợp cả "Trắc nghiệm" và "Tự luận".)

QUY TẮC BẮT BUỘC:
1. Hãy viết ngắn gọn, súc tích, không dài dòng nhưng vẫn đảm bảo đủ ý và dễ hiểu.
2. 100%% công thức toán học phải bọc trong cặp dấu $...$ (trong dòng) hoặc $$...$$ (riêng dòng).
3. Ký hiệu góc dùng \hat{A} hoặc \widehat{ABC}, không dùng \angle.
4. Số thập phân tiếng Việt dùng dấu phẩy trong ngoặc nhọn: $2{,}5$.
5. QUY TRÌNH TẠO ĐÁP ÁN & LỜI GIẢI ĐỒNG BỘ 100%% (BẮT BUỘC):
   - Với MỖI câu hỏi, hãy **giải toán và xác định đáp án đúng trước** (hoặc chọn bộ số liệu đẹp dẫn đến đáp án đúng rõ ràng), rồi mới hoàn thiện đề bài, 4 phương án nhiễu/đúng trong "options", "solutionGuide" và "conclusion".
   - Toàn bộ đề bài, "options", "correctAnswer", các bước trong "solutionGuide.steps" và "solutionGuide.conclusion" PHẢI khớp nhau 100%%, tuyệt đối không để đáp án một kiểu và lời giải một kiểu.
   - Kiểm tra lại phép tính ở bước cuối trước khi xuất JSON.
6. Nếu là "Trắc nghiệm": "options" có đúng 4 phương án khác nhau (bọc LaTeX $...$ nếu là biểu thức toán, không lặp chữ cái A/B/C/D ở đầu). **"correctAnswer" BẮT BUỘC là nội dung KHỚP CHÍNH XÁC với 1 trong 4 phần tử trong "options"** (ví dụ: "$x = 2$"), KHÔNG ghi chỉ mỗi chữ cái "A", "B", "C", "D".
7. Nếu là "Tự luận": "options" là [], "correctAnswer" là đáp số ngắn gọn (bọc LaTeX $...$ nếu là biểu thức toán).
8. Nếu là "Trả lời ngắn": "type" là "Trả lời ngắn", "options" là [], "point" là 1, "correctAnswer" là đáp án mẫu liệt kê ngắn gọn các ý chính (dùng gạch đầu dòng "- " nếu có nhiều ý để chấm semantic chia đều điểm).
9. Trả về DUY NHẤT một mảng JSON thuần túy theo schema sau (KHÔNG markdown fences, KHÔNG giải thích ngoài JSON):

[
  {
    "type_question": "single",
    "type": "Trắc nghiệm",
    "cate": "%s",
    "grade": %d,
    "topic": "%s",
    "content": "Nội dung câu hỏi có LaTeX $...$",
    "options": ["$x = 1$", "$x = 2$", "$x = 3$", "$x = 4$"],
    "correctAnswer": "$x = 2$",
    "difficultyLevel": "Nhận biết",
    "difficultyPoint": 1,
    "point": 0.5,
    "tags": ["%s"],
    "solutionGuide": {
      "steps": [
        {
          "step": 1,
          "title": "Bước 1: Tên bước ngắn gọn",
          "content": "Giải thích ngắn gọn, súc tích",
          "formula": "$biểu thức LaTeX$",
          "point": 0.25
        }
      ],
      "conclusion": "Kết luận đáp số cuối cùng ngắn gọn"
    },
    "hint": "Gợi ý ngắn",
    "quickSolveTips": "Mẹo giải nhanh (nếu có)",
    "generalMethod": "Phương pháp chung ngắn gọn",
    "mistakes": "Sai lầm thường gặp (nếu có)",
    "problemTypeCode": "ma_dang_bai_snake_case_khong_dau",
    "expectedTimeS": 60,
    "errorTags": {
      "$x = 1$": "quen_doi_dau",
      "$x = 3$": "tinh_toan_sai",
      "$x = 4$": "nham_cong_thuc"
    }
  }
]
(Lưu ý cho Learning Analytics:
- "problemTypeCode": mã định danh dạng bài viết thường snake_case không dấu (vd: "nhan_don_thuc_da_thuc").
- "expectedTimeS": thời gian chuẩn tính bằng giây để học sinh trung bình giải câu này (vd: Nhận biết 30-45, Thông hiểu 60, Vận dụng 90-120, Vận dụng cao 180).
- "errorTags": với câu "Trắc nghiệm", map CHÍNH XÁC từng phương án SAI trong "options" sang 1 mã lỗi ngắn snake_case không dấu (vd: quen_doi_dau, nham_cong_thuc, thieu_dieu_kien, sai_thu_tu_phep_tinh, tinh_toan_sai, nham_dau_hieu). KHÔNG đưa đáp án đúng vào "errorTags". Với "Tự luận"/"Trả lời ngắn", để "errorTags": {}.)`,
		req.Grade,
		req.TotalCount(),
		req.Topic,
		req.DangToanName,
		methodSection,
		theorySection,
		req.NhanBiet,
		req.ThauHieu,
		req.VanDung,
		req.VanDungCao,
		req.QuestionType,
		req.Cate,
		req.Grade,
		req.Topic,
		req.DangToanName,
	)
}
