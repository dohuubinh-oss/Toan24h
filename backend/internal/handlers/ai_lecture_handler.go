package handlers

import (
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/modeptrai/exam-model-backend/internal/services"
	"github.com/modeptrai/exam-model-backend/internal/utils"
)

// ExtractAILecture handles multi-image or text lecture extraction using Gemini
func ExtractAILecture(c *gin.Context) {
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Không tìm thấy dữ liệu form bài giảng"})
		return
	}

	textContent := strings.TrimSpace(c.PostForm("text"))
	if textVals, ok := form.Value["text"]; ok && len(textVals) > 0 && textContent == "" {
		textContent = strings.TrimSpace(textVals[0])
	}

	files := form.File["files"]
	if len(files) == 0 {
		if singleFile, ok := form.File["file"]; ok && len(singleFile) > 0 {
			files = singleFile
		} else if textContent == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Vui lòng chọn ít nhất 1 ảnh hoặc nhập văn bản dạng toán"})
			return
		}
	}

	if len(files) > 10 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Chỉ được tải lên tối đa 10 ảnh cùng lúc"})
		return
	}

	var fileBytesList [][]byte
	var mimeTypes []string
	var totalSize int64

	for _, fileHeader := range files {
		totalSize += fileHeader.Size
		if totalSize > 25*1024*1024 { // 25MB total limit
			c.JSON(http.StatusBadRequest, gin.H{"error": "Tổng dung lượng ảnh vượt quá 25MB"})
			return
		}

		f, err := fileHeader.Open()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Lỗi khi mở file ảnh: " + err.Error()})
			return
		}

		bytes, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Lỗi khi đọc dữ liệu ảnh: " + err.Error()})
			return
		}

		// Kiểm tra Magic Bytes nhị phân để ngăn chặn tập tin giả mạo/độc hại
		if err := utils.ValidateImageBytes(bytes, utils.DefaultImageValidationOptions); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Ảnh không hợp lệ (" + fileHeader.Filename + "): " + err.Error()})
			return
		}

		mime := fileHeader.Header.Get("Content-Type")
		if mime == "" {
			mime = "image/jpeg"
		}

		fileBytesList = append(fileBytesList, bytes)
		mimeTypes = append(mimeTypes, mime)
	}

	grade := c.PostForm("grade")
	paraphrase := true
	if pVals, ok := form.Value["paraphrase"]; ok && len(pVals) > 0 {
		paraphrase = pVals[0] == "true"
	} else if c.PostForm("paraphrase") != "" {
		paraphrase = c.PostForm("paraphrase") == "true"
	}

	var jsonString string
	if len(fileBytesList) == 0 && textContent != "" {
		jsonString, err = services.ExtractLectureFromText(textContent, grade, paraphrase)
	} else {
		jsonString, err = services.ExtractLectureFromImages(fileBytesList, mimeTypes, grade, paraphrase)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Bóc tách bài giảng thất bại: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   jsonString,
	})
}
