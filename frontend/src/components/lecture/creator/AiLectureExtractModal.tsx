'use client'

import React, { useState, useRef, useEffect } from 'react'
import {
  Sparkles,
  X,
  Upload,
  Image as ImageIcon,
  Trash2,
  Loader2,
  AlertCircle,
  ShieldCheck,
} from 'lucide-react'
import { Button } from '@/components/ui/Button'
import { apiFetch } from '@/lib/api'
import { toast } from '@/components/ui/ToastProvider'

export interface AiLectureExtractModalProps {
  isOpen: boolean
  onClose: () => void
  onExtracted: (jsonString: string) => void
  title?: string
  description?: string
  defaultGrade?: string
}

interface ImageFileItem {
  id: string
  file: File
  previewUrl: string
}

export default function AiLectureExtractModal({
  isOpen,
  onClose,
  onExtracted,
  title = 'Bóc tách Dạng toán & Bài tập mẫu bằng AI',
  description = 'Tự động nhận diện dạng toán, phương pháp giải và tự động giải chi tiết ví dụ mẫu',
  defaultGrade,
}: AiLectureExtractModalProps) {
  const [inputMode, setInputMode] = useState<'image' | 'text'>('image')
  const [textInput, setTextInput] = useState('')
  const [images, setImages] = useState<ImageFileItem[]>([])
  const [selectedGrade, setSelectedGrade] = useState<string>(defaultGrade || '')
  const [isExtracting, setIsExtracting] = useState(false)
  const [isParaphrase, setIsParaphrase] = useState(true)
  const [statusMessage, setStatusMessage] = useState('')
  const [errorMessage, setErrorMessage] = useState<string | null>(null)
  const [isDragOver, setIsDragOver] = useState(false)
  const fileInputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (isOpen) {
      setSelectedGrade(defaultGrade || '')
      setIsParaphrase(true)
    } else {
      images.forEach((item) => URL.revokeObjectURL(item.previewUrl))
      setImages([])
      setTextInput('')
      setInputMode('image')
      setSelectedGrade(defaultGrade || '')
      setIsParaphrase(true)
      setIsExtracting(false)
      setStatusMessage('')
      setErrorMessage(null)
    }
  }, [isOpen, defaultGrade])

  if (!isOpen) return null

  const handleAddFiles = (selectedFiles: FileList | File[]) => {
    setErrorMessage(null)
    const fileArray = Array.from(selectedFiles).filter((file) =>
      file.type.startsWith('image/')
    )

    if (fileArray.length === 0) {
      setErrorMessage('Vui lòng chọn định dạng ảnh hợp lệ (JPG, PNG, WebP...)')
      return
    }

    if (images.length + fileArray.length > 10) {
      setErrorMessage('Chỉ được chọn tối đa 10 ảnh cùng lúc.')
      return
    }

    const newItems: ImageFileItem[] = fileArray.map((file) => ({
      id: Math.random().toString(36).substring(2, 9),
      file,
      previewUrl: URL.createObjectURL(file),
    }))

    setImages((prev) => [...prev, ...newItems])
  }

  const handleFileInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    if (e.target.files && e.target.files.length > 0) {
      handleAddFiles(e.target.files)
      e.target.value = ''
    }
  }

  const handleRemoveImage = (id: string) => {
    setImages((prev) => {
      const target = prev.find((item) => item.id === id)
      if (target) {
        URL.revokeObjectURL(target.previewUrl)
      }
      return prev.filter((item) => item.id !== id)
    })
  }

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault()
    e.stopPropagation()
    setIsDragOver(true)
  }

  const handleDragLeave = (e: React.DragEvent) => {
    e.preventDefault()
    e.stopPropagation()
    setIsDragOver(false)
  }

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault()
    e.stopPropagation()
    setIsDragOver(false)
    if (e.dataTransfer.files && e.dataTransfer.files.length > 0) {
      handleAddFiles(e.dataTransfer.files)
    }
  }

  const formatFileSize = (bytes: number) => {
    if (bytes < 1024) return `${bytes} B`
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setErrorMessage(null)

    if (!selectedGrade) {
      setErrorMessage('Vui lòng chọn khối lớp của bài giảng trước khi bóc tách!')
      return
    }

    if (images.length === 0 && !textInput.trim()) {
      setErrorMessage(
        inputMode === 'text'
          ? 'Vui lòng nhập nội dung văn bản dạng toán'
          : 'Vui lòng chọn ít nhất 1 ảnh bài giảng'
      )
      return
    }

    try {
      setIsExtracting(true)
      setStatusMessage(
        inputMode === 'text'
          ? 'Đang gửi nội dung dạng toán lên máy chủ...'
          : 'Đang tải ảnh bài giảng lên máy chủ...'
      )

      const formData = new FormData()
      formData.append('grade', selectedGrade)
      images.forEach((item) => {
        formData.append('files', item.file)
      })
      if (textInput.trim()) {
        formData.append('text', textInput.trim())
      }
      formData.append('paraphrase', isParaphrase ? 'true' : 'false')

      setStatusMessage('Gemini AI đang bóc tách Dạng toán, Phương pháp & giải chi tiết ví dụ mẫu...')

      const response: any = await apiFetch('/lectures/extract-ai', {
        method: 'POST',
        body: formData,
      })

      let resultJsonString = ''
      if (response && response.data) {
        if (typeof response.data === 'string') {
          resultJsonString = response.data
        } else {
          resultJsonString = JSON.stringify(response.data, null, 2)
        }
      } else if (typeof response === 'string') {
        resultJsonString = response
      } else {
        resultJsonString = JSON.stringify(response, null, 2)
      }

      onExtracted(resultJsonString)
      onClose()
    } catch (err: any) {
      console.error('Lỗi khi bóc tách bài giảng bằng AI:', err)
      const msg = err.message || 'Không thể bóc tách bài giảng. Vui lòng thử lại.'
      setErrorMessage(msg)
      toast.error(msg)
    } finally {
      setIsExtracting(false)
      setStatusMessage('')
    }
  }

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="ai-lecture-extract-title"
      className="fixed inset-0 z-[100] bg-slate-900/60 backdrop-blur-sm flex items-center justify-center p-4 animate-in fade-in duration-200 font-sans"
    >
      <div 
        className="fixed inset-0" 
        onClick={isExtracting ? undefined : onClose}
        aria-hidden="true"
      />
      <div className="relative z-10 bg-white rounded-3xl shadow-2xl border border-slate-200/90 w-full max-w-2xl overflow-hidden animate-in zoom-in-95 duration-200 flex flex-col max-h-[90vh]">
        {/* Header */}
        <div className="px-6 py-4.5 bg-gradient-to-r from-indigo-600 via-blue-600 to-primary text-white flex items-center justify-between shrink-0">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-2xl bg-white/15 backdrop-blur-md flex items-center justify-center text-amber-300 shadow-inner">
              <Sparkles className="w-5 h-5 animate-pulse" />
            </div>
            <div>
              <h3 id="ai-lecture-extract-title" className="font-bold text-base sm:text-lg leading-tight">
                {title}
              </h3>
              <p className="text-xs text-white/80 mt-0.5">
                {description}
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            disabled={isExtracting}
            aria-label="Đóng hộp thoại"
            className="min-w-[40px] min-h-[40px] rounded-xl hover:bg-white/20 transition-colors text-white/90 hover:text-white disabled:opacity-40 cursor-pointer flex items-center justify-center focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        {/* Modal Body */}
        <div className="p-6 space-y-5 overflow-y-auto">
          {/* Error Banner */}
          {errorMessage && (
            <div className="p-3.5 bg-rose-50 border border-rose-200 text-rose-700 rounded-xl text-xs flex items-center gap-2.5 animate-in fade-in">
              <AlertCircle className="w-4 h-4 shrink-0 text-rose-500" />
              <span>{errorMessage}</span>
            </div>
          )}

          {/* Grade Selection */}
          <div className="space-y-1.5">
            <div className="flex items-center justify-between">
              <label
                htmlFor="ai-lecture-grade-select"
                className="text-xs font-bold text-slate-700 uppercase tracking-wider flex items-center gap-1.5 cursor-pointer"
              >
                <span>Khối lớp bài giảng</span>
                <span className="text-rose-500">*</span>
              </label>
              {!selectedGrade && (
                <span className="text-[11px] font-semibold text-rose-500 animate-pulse">
                  Bắt buộc chọn
                </span>
              )}
            </div>
            <select
              id="ai-lecture-grade-select"
              aria-label="Chọn khối lớp"
              value={selectedGrade}
              onChange={(e) => {
                setSelectedGrade(e.target.value)
                if (errorMessage) setErrorMessage(null)
              }}
              disabled={isExtracting}
              className={`w-full text-xs sm:text-sm font-semibold rounded-xl border p-2.5 bg-white text-slate-800 focus:outline-none focus:ring-2 focus:ring-primary/20 focus:border-primary cursor-pointer disabled:opacity-50 transition-all shadow-xs ${
                !selectedGrade && errorMessage?.includes('khối lớp')
                  ? 'border-rose-400 bg-rose-50/30 ring-2 ring-rose-400/20'
                  : 'border-slate-200'
              }`}
            >
              <option value="">-- Vui lòng chọn khối lớp (Bắt buộc) --</option>
              <option value="12">Lớp 12 (Chương trình GDPT mới)</option>
              <option value="11">Lớp 11 (Chương trình GDPT mới)</option>
              <option value="10">Lớp 10 (Chương trình GDPT mới)</option>
              <option value="9">Lớp 9 (Chương trình GDPT mới)</option>
              <option value="8">Lớp 8 (Chương trình GDPT mới)</option>
              <option value="7">Lớp 7 (Chương trình GDPT mới)</option>
              <option value="6">Lớp 6 (Chương trình GDPT mới)</option>
              <option value="5">Lớp 5 (Tiểu học)</option>
              <option value="4">Lớp 4 (Tiểu học)</option>
            </select>
          </div>

          {/* Input Mode Tabs */}
          <div className="flex bg-slate-100 p-1 rounded-xl gap-1">
            <button
              type="button"
              disabled={isExtracting}
              onClick={() => {
                setInputMode('image')
                setErrorMessage(null)
              }}
              className={`flex-1 py-2 px-3 rounded-lg text-xs sm:text-sm font-bold transition-all cursor-pointer ${
                inputMode === 'image'
                  ? 'bg-white text-primary shadow-sm'
                  : 'text-slate-500 hover:text-slate-700'
              }`}
            >
              Tải ảnh lên
            </button>
            <button
              type="button"
              disabled={isExtracting}
              onClick={() => {
                setInputMode('text')
                setErrorMessage(null)
              }}
              className={`flex-1 py-2 px-3 rounded-lg text-xs sm:text-sm font-bold transition-all cursor-pointer ${
                inputMode === 'text'
                  ? 'bg-white text-primary shadow-sm'
                  : 'text-slate-500 hover:text-slate-700'
              }`}
            >
              Nhập văn bản
            </button>
          </div>

          {inputMode === 'text' && (
            <div className="space-y-2">
              <label
                htmlFor="ai-lecture-text-input"
                className="text-xs sm:text-sm font-bold text-slate-700 block"
              >
                Dán nội dung Dạng toán &amp; Ví dụ mẫu
              </label>
              <textarea
                id="ai-lecture-text-input"
                rows={8}
                disabled={isExtracting}
                value={textInput}
                onChange={(e) => {
                  setTextInput(e.target.value)
                  if (errorMessage) setErrorMessage(null)
                }}
                placeholder={'VD:\nDạng 1: Đọc, viết số tự nhiên và xác định hàng, lớp\nPhương pháp giải: ...\nVí dụ minh họa: ...\nLỗi sai học sinh hay mắc: ...'}
                className="w-full rounded-xl border border-slate-200 bg-white p-3 text-xs sm:text-sm text-slate-800 placeholder:text-slate-400 focus:outline-none focus:ring-2 focus:ring-primary/20 focus:border-primary disabled:opacity-50 resize-y"
              />
              <p className="text-[11px] text-slate-500">
                AI sẽ tự động bóc tách dạng toán, phương pháp giải, tự giải chi tiết ví dụ mẫu và đưa &ldquo;Lỗi sai học sinh hay mắc&rdquo; vào phần mẹo / lưu ý.
              </p>
            </div>
          )}

          {/* Upload Dropzone */}
          <div className={inputMode === 'image' ? 'space-y-2' : 'hidden'}>
            <div className="flex items-center justify-between">
              <label
                htmlFor="ai-lecture-files"
                className="text-xs font-bold text-slate-700 uppercase tracking-wider flex items-center gap-1.5 cursor-pointer"
              >
                <Upload className="w-3.5 h-3.5 text-primary" />
                Chọn ảnh bài giảng
              </label>
              {images.length > 0 && (
                <span className="text-xs font-medium text-slate-500">
                  Đã chọn {images.length}/10 ảnh
                </span>
              )}
            </div>

            <input
              ref={fileInputRef}
              id="ai-lecture-files"
              aria-label="Chọn ảnh bài giảng"
              type="file"
              multiple
              accept="image/*"
              onChange={handleFileInputChange}
              disabled={isExtracting}
              className="hidden"
            />

            <div
              onDragOver={handleDragOver}
              onDragLeave={handleDragLeave}
              onDrop={handleDrop}
              onClick={() => !isExtracting && fileInputRef.current?.click()}
              className={`border-2 border-dashed rounded-xl p-6 text-center transition-all cursor-pointer ${
                isDragOver
                  ? 'border-primary bg-primary/5 scale-[1.01]'
                  : 'border-slate-200 hover:border-primary/50 hover:bg-slate-50/70'
              } ${isExtracting ? 'opacity-50 pointer-events-none' : ''}`}
            >
              <div className="mx-auto w-12 h-12 rounded-full bg-blue-50 text-blue-600 flex items-center justify-center mb-3">
                <ImageIcon className="w-6 h-6" />
              </div>
              <p className="text-sm font-semibold text-slate-700">
                Kéo thả nhiều ảnh bài giảng vào đây, hoặc{' '}
                <span className="text-primary hover:underline">bấm để chọn</span>
              </p>
              <p className="text-xs text-slate-400 mt-1">
                Hỗ trợ PNG, JPG, JPEG, WebP. Tối đa 10 ảnh (ví dụ Trang 1, Trang 2...).
              </p>
            </div>
          </div>

          {/* Thumbnail Preview List */}
          {images.length > 0 && (
            <div className="space-y-2">
              <h4 className="text-xs font-bold text-slate-700 uppercase tracking-wider">
                Danh sách trang tài liệu ({images.length})
              </h4>
              <div className="grid grid-cols-2 sm:grid-cols-3 gap-3 max-h-48 overflow-y-auto p-1">
                {images.map((item, index) => (
                  <div
                    key={item.id}
                    className="relative group rounded-xl border border-slate-200 overflow-hidden bg-slate-50 flex flex-col"
                  >
                    <div className="h-24 w-full bg-slate-100 flex items-center justify-center overflow-hidden relative">
                      <img
                        src={item.previewUrl}
                        alt={item.file.name}
                        className="h-full w-full object-cover"
                      />
                      <span className="absolute top-1.5 left-1.5 bg-slate-900/70 text-white text-[10px] font-semibold px-1.5 py-0.5 rounded-md backdrop-blur-xs">
                        Trang {index + 1}
                      </span>
                      <button
                        type="button"
                        aria-label="Xóa ảnh"
                        onClick={(e) => {
                          e.stopPropagation()
                          handleRemoveImage(item.id)
                        }}
                        disabled={isExtracting}
                        className="absolute top-1.5 right-1.5 p-1 rounded-md bg-rose-600 text-white opacity-90 hover:opacity-100 transition-opacity shadow-sm cursor-pointer"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </div>
                    <div className="p-2 text-left">
                      <p
                        className="text-xs font-medium text-slate-700 truncate"
                        title={item.file.name}
                      >
                        {item.file.name}
                      </p>
                      <p className="text-[10px] text-slate-400">
                        {formatFileSize(item.file.size)}
                      </p>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* Paraphrase / Anti-Copyright Infringement Checkbox */}
          <div className="p-3.5 bg-blue-50/70 border border-blue-200/80 rounded-2xl flex items-start gap-3 select-none transition-colors hover:bg-blue-50">
            <input
              type="checkbox"
              id="ai-lecture-paraphrase-checkbox"
              checked={isParaphrase}
              onChange={(e) => setIsParaphrase(e.target.checked)}
              disabled={isExtracting}
              className="mt-1 w-4 h-4 rounded text-blue-600 focus:ring-blue-500 border-slate-300 cursor-pointer disabled:opacity-50"
            />
            <label
              htmlFor="ai-lecture-paraphrase-checkbox"
              className="text-xs sm:text-sm text-slate-800 cursor-pointer leading-snug"
            >
              <span className="font-bold text-slate-900 flex items-center gap-1.5 mb-1">
                <ShieldCheck className="w-4 h-4 text-blue-600 shrink-0" />
                <span>Làm mới số liệu ví dụ &amp; bối cảnh (Tránh vi phạm bản quyền)</span>
              </span>
              <span className="text-slate-600 text-xs block leading-relaxed">
                Giữ nguyên phương pháp và dạng toán, nhưng AI sẽ tự động thay đổi số liệu bài tập ví dụ mẫu, tên nhân vật và bài toán thực tế để tạo nội dung mới độc quyền, tránh sao chép nguyên văn tài liệu gốc.
              </span>
            </label>
          </div>

          {/* Extraction In-Progress Indicator */}
          {isExtracting && (
            <div className="p-4 bg-indigo-50/70 border border-indigo-100 rounded-xl space-y-2 animate-in fade-in">
              <div className="flex items-center gap-2.5 text-indigo-700 font-semibold text-xs">
                <Loader2 className="w-4 h-4 animate-spin text-indigo-600" />
                <span>{statusMessage}</span>
              </div>
              <div className="w-full bg-indigo-200/60 rounded-full h-1.5 overflow-hidden">
                <div className="bg-indigo-600 h-1.5 rounded-full animate-pulse w-3/4"></div>
              </div>
              <p className="text-[11px] text-indigo-600/80">
                AI đang nhận diện công thức LaTeX, tạo bảng HTML và tự động giải chi tiết từng bước cho các ví dụ mẫu.
              </p>
            </div>
          )}
        </div>

        {/* Footer */}
        <div className="p-4 sm:p-5 bg-slate-50/80 border-t border-slate-100 flex items-center justify-end gap-3 shrink-0">
          <Button
            type="button"
            variant="outline"
            onClick={onClose}
            disabled={isExtracting}
            className="min-h-[44px] rounded-xl font-bold text-sm px-5 py-2.5 active:scale-98 transition-all cursor-pointer"
          >
            Hủy
          </Button>
          <Button
            type="button"
            onClick={handleSubmit}
            disabled={isExtracting}
            className="min-h-[44px] rounded-xl font-bold text-sm px-5 py-2.5 bg-gradient-to-r from-blue-600 to-primary hover:from-blue-700 hover:to-primary/90 text-white shadow-xs flex items-center gap-2 cursor-pointer active:scale-98 transition-all"
          >
            {isExtracting ? (
              <>
                <Loader2 className="w-4 h-4 animate-spin" />
                Đang bóc tách...
              </>
            ) : (
              <>
                <Sparkles className="w-4 h-4 text-amber-300" />
                Bắt đầu bóc tách
              </>
            )}
          </Button>
        </div>
      </div>
    </div>
  )
}
