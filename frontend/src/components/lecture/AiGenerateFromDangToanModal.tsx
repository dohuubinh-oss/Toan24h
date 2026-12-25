'use client'

import React, { useState } from 'react'
import { useRouter } from 'next/navigation'
import { Sparkles, X, Loader2 } from 'lucide-react'
import { apiFetch } from '@/lib/api'
import { toast } from '@/components/ui/ToastProvider'

export const AI_GENERATED_QUESTIONS_STORAGE_KEY = 'ai_generated_questions_draft'

interface AiGenerateQuestionButtonProps {
  grade: string | number
  topic: string
  dangToanName: string
  methodContent?: string
}

export function AiGenerateQuestionButton({
  grade,
  topic,
  dangToanName,
  methodContent = '',
}: AiGenerateQuestionButtonProps) {
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [nhanBiet, setNhanBiet] = useState(1)
  const [thauHieu, setThauHieu] = useState(1)
  const [vanDung, setVanDung] = useState(1)
  const [vanDungCao, setVanDungCao] = useState(0)
  const [questionType, setQuestionType] = useState<'Trắc nghiệm' | 'Tự luận' | 'Trả lời ngắn' | 'Hỗn hợp'>('Hỗn hợp')
  const [cate, setCate] = useState<'practice' | 'exam' | 'theory'>('practice')
  const [loading, setLoading] = useState(false)

  const total = nhanBiet + thauHieu + vanDung + vanDungCao
  const isValidTotal = total >= 1 && total <= 5

  const handleGenerate = async () => {
    if (!isValidTotal) {
      toast.error('Tổng số câu hỏi phải từ 1 đến 5 câu mỗi lần tạo.')
      return
    }
    setLoading(true)
    try {
      const parsedGrade = parseInt(String(grade), 10) || 8
      const res = await apiFetch('/questions/generate-by-topic', {
        method: 'POST',
        body: JSON.stringify({
          grade: parsedGrade,
          topic,
          dangToanName,
          methodContent,
          questionType,
          cate,
          nhanBiet,
          thauHieu,
          vanDung,
          vanDungCao,
        }),
      })

      const questions = Array.isArray(res?.questions) ? res.questions : []
      if (questions.length === 0) {
        toast.error('AI không trả về câu hỏi nào. Vui lòng thử lại.')
        return
      }

      if (res?.fallbackNotice) {
        toast.info(res.fallbackNotice)
      }
      sessionStorage.setItem(AI_GENERATED_QUESTIONS_STORAGE_KEY, JSON.stringify(questions))
      toast.success(`Đã tạo ${questions.length} câu hỏi! Đang chuyển sang trang chỉnh sửa...`)
      setOpen(false)
      router.push('/dashboard/questions/create?from=ai-lecture')
    } catch (err: any) {
      toast.error(err?.message || 'Có lỗi khi tạo câu hỏi bằng AI.')
    } finally {
      setLoading(false)
    }
  }

  return (
    <>
      <button
        type="button"
        onClick={(e) => {
          e.preventDefault()
          e.stopPropagation()
          setOpen(true)
        }}
        className="ml-auto inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-white text-primary border border-primary/30 hover:bg-primary hover:text-white text-xs font-semibold transition-all cursor-pointer shrink-0 shadow-xs"
      >
        <Sparkles size={14} />
        Tạo câu hỏi AI
      </button>

      {open && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 backdrop-blur-xs p-4"
          onClick={() => !loading && setOpen(false)}
        >
          <div
            className="bg-white rounded-2xl border border-slate-200 shadow-2xl w-full max-w-lg overflow-hidden"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between px-6 py-4 border-b border-slate-100 bg-slate-50">
              <div className="flex items-center gap-2 text-primary font-bold">
                <Sparkles size={18} />
                <span>Tạo câu hỏi AI theo Dạng toán</span>
              </div>
              <button
                type="button"
                disabled={loading}
                onClick={() => setOpen(false)}
                className="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 hover:bg-slate-200/70 transition-colors cursor-pointer"
                aria-label="Đóng"
              >
                <X size={18} />
              </button>
            </div>

            <div className="p-6 space-y-5">
              <div className="rounded-xl bg-primary/5 border border-primary/15 p-3.5 text-sm">
                <p className="font-bold text-slate-800">{dangToanName}</p>
                <p className="text-xs text-slate-500 mt-0.5">
                  Lớp {grade} • {topic}
                </p>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold text-slate-700 mb-1">Nhận biết</label>
                  <input
                    type="number"
                    min={0}
                    max={5}
                    value={nhanBiet}
                    onChange={(e) => setNhanBiet(Math.max(0, Math.min(5, Number(e.target.value) || 0)))}
                    className="w-full h-10 px-3 rounded-lg border border-slate-200 bg-slate-50 text-sm font-medium focus:outline-none focus:ring-2 focus:ring-primary"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold text-slate-700 mb-1">Thấu hiểu</label>
                  <input
                    type="number"
                    min={0}
                    max={5}
                    value={thauHieu}
                    onChange={(e) => setThauHieu(Math.max(0, Math.min(5, Number(e.target.value) || 0)))}
                    className="w-full h-10 px-3 rounded-lg border border-slate-200 bg-slate-50 text-sm font-medium focus:outline-none focus:ring-2 focus:ring-primary"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold text-slate-700 mb-1">Vận dụng</label>
                  <input
                    type="number"
                    min={0}
                    max={5}
                    value={vanDung}
                    onChange={(e) => setVanDung(Math.max(0, Math.min(5, Number(e.target.value) || 0)))}
                    className="w-full h-10 px-3 rounded-lg border border-slate-200 bg-slate-50 text-sm font-medium focus:outline-none focus:ring-2 focus:ring-primary"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold text-slate-700 mb-1">Vận dụng cao</label>
                  <input
                    type="number"
                    min={0}
                    max={5}
                    value={vanDungCao}
                    onChange={(e) => setVanDungCao(Math.max(0, Math.min(5, Number(e.target.value) || 0)))}
                    className="w-full h-10 px-3 rounded-lg border border-slate-200 bg-slate-50 text-sm font-medium focus:outline-none focus:ring-2 focus:ring-primary"
                  />
                </div>
              </div>

              <p className={`text-xs font-medium ${isValidTotal ? 'text-slate-500' : 'text-rose-600'}`}>
                Tổng số câu: <strong>{total}/5</strong> câu (tối đa 5 câu mỗi lần tạo để AI trả về nhanh và chính xác).
              </p>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold text-slate-700 mb-1">Loại câu hỏi</label>
                  <select
                    value={questionType}
                    onChange={(e) => setQuestionType(e.target.value as any)}
                    className="w-full h-10 px-3 rounded-lg border border-slate-200 bg-slate-50 text-sm font-medium focus:outline-none focus:ring-2 focus:ring-primary"
                  >
                    <option value="Hỗn hợp">Hỗn hợp</option>
                    <option value="Trắc nghiệm">Trắc nghiệm</option>
                    <option value="Trả lời ngắn">Trả lời ngắn</option>
                    <option value="Tự luận">Tự luận</option>
                  </select>
                </div>
                <div>
                  <label className="block text-xs font-semibold text-slate-700 mb-1">Phân loại</label>
                  <select
                    value={cate}
                    onChange={(e) => setCate(e.target.value as 'practice' | 'exam' | 'theory')}
                    className="w-full h-10 px-3 rounded-lg border border-slate-200 bg-slate-50 text-sm font-medium focus:outline-none focus:ring-2 focus:ring-primary"
                  >
                    <option value="practice">Bài tập (practice)</option>
                    <option value="theory">Lý thuyết (theory)</option>
                    <option value="exam">Đề thi (exam)</option>
                  </select>
                </div>
              </div>
            </div>

            <div className="flex items-center justify-end gap-2 px-6 py-4 border-t border-slate-100 bg-slate-50">
              <button
                type="button"
                disabled={loading}
                onClick={() => setOpen(false)}
                className="px-4 py-2 rounded-xl border border-slate-200 bg-white text-slate-700 text-sm font-semibold hover:bg-slate-100 transition-colors cursor-pointer"
              >
                Huỷ
              </button>
              <button
                type="button"
                disabled={loading || !isValidTotal}
                onClick={handleGenerate}
                className="inline-flex items-center gap-2 px-5 py-2 rounded-xl bg-primary text-white text-sm font-semibold hover:bg-primary/90 disabled:opacity-50 disabled:cursor-not-allowed transition-all cursor-pointer"
              >
                {loading ? (
                  <>
                    <Loader2 size={16} className="animate-spin" />
                    Đang tạo câu hỏi...
                  </>
                ) : (
                  <>
                    <Sparkles size={16} />
                    Tạo &amp; chuyển sang chỉnh sửa
                  </>
                )}
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  )
}
