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

// GenerateBlogAIRequest represents the payload for AI-assisted blog generation.
type GenerateBlogAIRequest struct {
	PostType  string `json:"postType"`  // "standard" or "shorts_playlist"
	Topic     string `json:"topic"`     // e.g. "5 mẹo bấm máy Casio giải phương trình bậc 2"
	Grade     int    `json:"grade"`     // 4..9 (optional, default 9)
	Category  string `json:"category"`  // e.g. "Bi-Quyet-Thi"
	NoteCount int    `json:"noteCount"` // For shorts_playlist: 2..5 (default 3)
}

// GeneratedShortItem matches ShortItem on the frontend.
type GeneratedShortItem struct {
	Title    string `json:"title"`
	Duration string `json:"duration"`
	Notes    string `json:"notes"`
}

// GeneratedBlogDTO is returned to the blog creator form.
type GeneratedBlogDTO struct {
	Title   string               `json:"title"`
	Tags    []string             `json:"tags"`
	Content string               `json:"content,omitempty"`
	Shorts  []GeneratedShortItem `json:"shorts,omitempty"`
}

// GenerateBlogAI calls Gemini (via GlobalGeminiPool) to draft a formatted Math blog post.
func GenerateBlogAI(ctx context.Context, req GenerateBlogAIRequest) (*GeneratedBlogDTO, error) {
	topic := strings.TrimSpace(req.Topic)
	if topic == "" {
		return nil, errors.New("vui lòng nhập chủ đề bài viết")
	}
	if req.PostType != "shorts_playlist" {
		req.PostType = "standard"
	}
	if req.Grade < 4 || req.Grade > 9 {
		req.Grade = 9
	}
	if req.NoteCount < 2 || req.NoteCount > 5 {
		req.NoteCount = 3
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

	prompt := buildGenerateBlogPrompt(req)
	payload := map[string]any{
		"contents": []map[string]any{
			{
				"parts": []map[string]string{
					{"text": prompt},
				},
			},
		},
		"generationConfig": map[string]any{
			"temperature":      0.5,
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
		return nil, errors.New("AI không trả về nội dung")
	}

	raw := strings.TrimSpace(geminiResp.Candidates[0].Content.Parts[0].Text)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)

	var result GeneratedBlogDTO
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, fmt.Errorf("không thể parse JSON bài blog từ AI: %w", err)
	}
	if result.Tags == nil {
		result.Tags = []string{}
	}
	return &result, nil
}

func buildGenerateBlogPrompt(req GenerateBlogAIRequest) string {
	if req.PostType == "shorts_playlist" {
		return fmt.Sprintf(`Bạn là giáo viên Toán Việt Nam (GDPT 2018) biên soạn chuỗi video Shorts ngắn gọn cho học sinh Lớp %d.
Chủ đề: %s
Hãy tạo đúng %d mục mẹo/short.
Quy tắc:
- Công thức toán bọc trong $...$ hoặc $$...$$.
- "notes" là HTML sạch theo đúng bố cục:
  1. Đề bài/công thức trong <div class="step-box" style="border-left: 3px solid #2563EB; padding-left: 14px;">...</div>
  2. Lời giải KHÔNG có đường kẻ trái: <div class="mt-3"><p class="text-base font-bold text-primary mb-1.5">Làm từng bước sau</p>...</div>
  3. Lưu ý trong <div class="callout-warning"><strong>Lưu ý:</strong> ...</div>
- Không dùng "BƯỚC 1:", "BƯỚC 2:".
Trả về DUY NHẤT JSON thuần túy (không markdown fences):
{
  "title": "Tiêu đề hấp dẫn, ngắn gọn",
  "tags": ["Toán học", "Mẹo giải nhanh"],
  "shorts": [
    {
      "title": "Mẹo 1: ...",
      "duration": "0:45",
      "notes": "..."
    }
  ]
}`, req.Grade, req.Topic, req.NoteCount)
	}

	return fmt.Sprintf(`Bạn là giáo viên Toán Việt Nam (GDPT 2018) viết bài blog lý thuyết/phương pháp giải nhanh cho học sinh Lớp %d.
Chủ đề: %s
Quy tắc:
- "content" là HTML sạch, súc tích, dễ đọc.
- Chia bài thành 2-4 mục lớn dùng thẻ <h1>...</h1> (để tự động tạo mục lục Trọng tâm bài giảng).
- Công thức toán bọc trong $...$ (trong dòng) hoặc $$...$$ (riêng dòng).
- Cuối bài có 1 mục lưu ý ngắn gọn tránh sai lầm thường gặp.
Trả về DUY NHẤT JSON thuần túy (không markdown fences):
{
  "title": "Tiêu đề bài viết rõ ràng, thu hút",
  "tags": ["Toán học", "Chuyên đề"],
  "content": "<h1>...</h1><p>...</p>"
}`, req.Grade, req.Topic)
}
