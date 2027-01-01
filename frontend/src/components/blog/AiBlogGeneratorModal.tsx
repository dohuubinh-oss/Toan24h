'use client'

import React, { useState } from 'react'
import { Sparkles, X, Loader2 } from 'lucide-react'
import { BlogPostType } from '@/data/blogData'

export interface GeneratedBlogPayload {
  title: string
  tags: string[]
  content?: string
  shorts?: Array<{
    title: string
    duration: string
    notes: string
  }>
}

interface AiBlogGeneratorModalProps {
  isOpen: boolean
  onClose: () => void
  defaultPostType: BlogPostType
  defaultCategory: string
  onApply: (data: GeneratedBlogPayload, postType: BlogPostType) => void
}

export function AiBlogGeneratorModal({
  isOpen,
  onClose,
  defaultPostType,
  defaultCategory,
  onApply,
}: AiBlogGeneratorModalProps) {
  const [topic, setTopic] = useState('')
  const [grade, setGrade] = useState(9)
  const [postType, setPostType] = useState<BlogPostType>(defaultPostType)
  const [noteCount, setNoteCount] = useState(3)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  if (!isOpen) return null

  const handleGenerate = async () => {
    if (!topic.trim()) {
      setError('Vui lòng nhập chủ đề bài viết')
      return
    }
    setLoading(true)
    setError(null)
    try {
      const token =
        typeof window !== 'undefined' ? localStorage.getItem('token') : null
      const baseUrl = process.env.NEXT_PUBLIC_API_URL || '/api/v1'
      const res = await fetch(`${baseUrl}/dashboard/blogs/generate-ai`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
        credentials: 'include',
        body: JSON.stringify({
          postType,
          topic: topic.trim(),
          grade,
          category: defaultCategory,
          noteCount,
        }),
      })
      const data = await res.json()
      if (!res.ok) {
        throw new Error(data?.error || 'Không thể tạo bài viết bằng AI')
      }
      onApply(data, postType)
      setTopic('')
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Đã xảy ra lỗi khi gọi AI')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 backdrop-blur-xs p-4">
      <div className="w-full max-w-lg rounded-3xl bg-white p-6 shadow-xl border border-slate-200/80 space-y-5">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2 text-primary">
            <Sparkles className="w-5 h-5" />
            <h2 className="text-lg font-extrabold text-slate-900">
              Tạo bài blog bằng AI
            </h2>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="w-9 h-9 rounded-xl flex items-center justify-center text-slate-500 hover:bg-slate-100 cursor-pointer"
            aria-label="Đóng"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="space-y-4">
          <div className="space-y-1.5">
            <label className="text-xs font-bold text-slate-700">
              Chủ đề bài viết
            </label>
            <textarea
              rows={3}
              value={topic}
              onChange={(e) => setTopic(e.target.value)}
              placeholder="Ví dụ: 3 mẹo bấm máy Casio giải nhanh phương trình bậc hai..."
              className="w-full rounded-2xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 text-sm text-slate-800 focus:border-primary focus:bg-white focus:outline-none"
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1.5">
              <label className="text-xs font-bold text-slate-700">
                Loại bài
              </label>
              <select
                value={postType}
                onChange={(e) => setPostType(e.target.value as BlogPostType)}
                className="w-full rounded-xl border border-slate-200 bg-slate-50/70 px-3 py-2 text-sm text-slate-800 focus:border-primary focus:bg-white focus:outline-none"
              >
                <option value="standard">Bài viết lý thuyết</option>
                <option value="shorts_playlist">Shorts Playlist</option>
              </select>
            </div>

            <div className="space-y-1.5">
              <label className="text-xs font-bold text-slate-700">
                Khối lớp
              </label>
              <select
                value={grade}
                onChange={(e) => setGrade(Number(e.target.value))}
                className="w-full rounded-xl border border-slate-200 bg-slate-50/70 px-3 py-2 text-sm text-slate-800 focus:border-primary focus:bg-white focus:outline-none"
              >
                {[4, 5, 6, 7, 8, 9].map((g) => (
                  <option key={g} value={g}>
                    Lớp {g}
                  </option>
                ))}
              </select>
            </div>
          </div>

          {postType === 'shorts_playlist' && (
            <div className="space-y-1.5">
              <label className="text-xs font-bold text-slate-700">
                Số lượng mẹo (Shorts): {noteCount}
              </label>
              <input
                type="range"
                min={2}
                max={5}
                value={noteCount}
                onChange={(e) => setNoteCount(Number(e.target.value))}
                className="w-full accent-primary"
              />
            </div>
          )}

          {error && (
            <p className="text-xs font-semibold text-rose-600 bg-rose-50 border border-rose-200 rounded-xl px-3 py-2">
              {error}
            </p>
          )}
        </div>

        <div className="flex items-center justify-end gap-2.5 pt-2">
          <button
            type="button"
            onClick={onClose}
            className="px-4 py-2.5 rounded-xl border border-slate-200 text-xs font-bold text-slate-600 hover:bg-slate-50 cursor-pointer"
          >
            Hủy
          </button>
          <button
            type="button"
            onClick={handleGenerate}
            disabled={loading}
            className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-primary text-white text-xs font-bold hover:bg-blue-700 disabled:opacity-60 cursor-pointer shadow-xs"
          >
            {loading ? (
              <>
                <Loader2 className="w-4 h-4 animate-spin" />
                <span>Đang tạo...</span>
              </>
            ) : (
              <>
                <Sparkles className="w-4 h-4" />
                <span>Tạo &amp; điền vào bài</span>
              </>
            )}
          </button>
        </div>
      </div>
    </div>
  )
}
