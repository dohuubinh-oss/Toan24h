'use client'

import React, { Suspense, useState, useEffect } from 'react'
import Link from 'next/link'
import { useSearchParams, useRouter } from 'next/navigation'
import { ChevronRight, Plus, RefreshCw, Sparkles, X, Loader2 } from 'lucide-react'
import ExamTable, { Exam } from '@/components/exams/ExamTable'
import { Pagination } from '@/components/ui/Pagination'
import { ConfirmModal } from '@/components/ui/ConfirmModal'
import { deleteExam, apiFetch } from '@/lib/api'
import { toast } from '@/components/ui/ToastProvider'

interface ExamMatrixSummary {
  id: string
  title: string
  grade: string
  term: string
  durationMinutes: number
  totalPoints: number
  itemCount: number
}

export default function ExamsPage() {
  return (
    <Suspense fallback={<div className="p-8">Đang tải dữ liệu...</div>}>
      <ExamsPageContent />
    </Suspense>
  )
}

function ExamsPageContent() {
  const searchParams = useSearchParams();
  const router = useRouter();
  const [exams, setExams] = useState<Exam[]>([])
  const [isLoading, setIsLoading] = useState(true)
  const [deleteId, setDeleteId] = useState<string | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [showMatrixModal, setShowMatrixModal] = useState(false)
  const [matrices, setMatrices] = useState<ExamMatrixSummary[]>([])
  const [selectedGrade, setSelectedGrade] = useState('9')
  const [selectedTerm, setSelectedTerm] = useState('Cuối kỳ 1')
  const [selectedMatrixId, setSelectedMatrixId] = useState('')
  const [customTitle, setCustomTitle] = useState('')
  const [isGeneratingMatrix, setIsGeneratingMatrix] = useState(false)

  const filteredMatrices = matrices.filter(
    (m) => m.grade === selectedGrade && m.term === selectedTerm
  )

  useEffect(() => {
    if (filteredMatrices.length > 0) {
      if (!filteredMatrices.some((m) => m.id === selectedMatrixId)) {
        setSelectedMatrixId(filteredMatrices[0].id)
      }
    } else {
      setSelectedMatrixId('')
    }
  }, [selectedGrade, selectedTerm, matrices, filteredMatrices, selectedMatrixId])

  const openMatrixModal = async () => {
    setShowMatrixModal(true)
    if (matrices.length === 0) {
      try {
        const res = await apiFetch('/exams/matrices')
        const data: ExamMatrixSummary[] = res?.data || []
        setMatrices(data)
        if (data.length > 0) {
          setSelectedGrade(data[0].grade)
          setSelectedTerm(data[0].term)
          setSelectedMatrixId(data[0].id)
        }
      } catch (err: any) {
        toast.error(err?.message || 'Không thể tải danh sách ma trận')
      }
    }
  }

  const handleGenerateFromMatrix = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!selectedMatrixId) return
    setIsGeneratingMatrix(true)
    try {
      const res = await apiFetch('/exams/generate-from-matrix', {
        method: 'POST',
        body: JSON.stringify({
          matrixId: selectedMatrixId,
          title: customTitle.trim(),
        }),
      })
      toast.success(`Đã tạo đề thi và ${res?.data?.questions?.length || 0} câu hỏi theo ma trận!`)
      setShowMatrixModal(false)
      setCustomTitle('')
      await fetchExams()
    } catch (err: any) {
      toast.error(err?.message || 'Tạo đề từ ma trận thất bại')
    } finally {
      setIsGeneratingMatrix(false)
    }
  }

  const fetchExams = async () => {
    try {
      setIsLoading(true)
      setLoadError(null)
      const { getExams } = await import('@/lib/api')
      const data = await getExams()
      setExams(data || [])
    } catch (err: any) {
      console.error('Failed to fetch exams:', err)
      setExams([])
      setLoadError(err?.message || 'Không thể tải danh sách đề thi. Vui lòng kiểm tra lại kết nối mạng!')
    } finally {
      setIsLoading(false)
    }
  }

  useEffect(() => {
    fetchExams()
  }, [])

  const handleDelete = async () => {
    if (deleteId) {
      await deleteExam(deleteId);
      setDeleteId(null);
      fetchExams();
    }
  }

  const gradeFilter = searchParams.get('grade') || '';
  const durationFilter = searchParams.get('duration') || '';
  const examTypeFilter = searchParams.get('examType') || '';
  const q = searchParams.get('q') || '';

  let filteredExams = exams;

  if (q) {
    filteredExams = filteredExams.filter(exam => 
      exam.title.toLowerCase().includes(q.toLowerCase())
    );
  }

  if (gradeFilter) {
    filteredExams = filteredExams.filter(exam => exam.grade === gradeFilter);
  }

  if (durationFilter) {
    const match = durationFilter.match(/\d+/);
    if (match) {
      const durationNum = parseInt(match[0], 10);
      filteredExams = filteredExams.filter(exam => exam.duration === durationNum);
    }
  }

  if (examTypeFilter) {
    filteredExams = filteredExams.filter(exam => exam.type === examTypeFilter);
  }

  const pageParam = parseInt(searchParams.get('page') || '1', 10);
  const pageSize = 10;
  const totalPages = Math.ceil(filteredExams.length / pageSize) || 1;
  const currentPage = Math.min(Math.max(1, pageParam), totalPages);
  const startIndex = filteredExams.length > 0 ? (currentPage - 1) * pageSize + 1 : 0;
  const endIndex = Math.min(currentPage * pageSize, filteredExams.length);
  const paginatedExams = filteredExams.slice((currentPage - 1) * pageSize, currentPage * pageSize);

  return (
    <div className="flex flex-col gap-6 max-w-7xl mx-auto relative pb-20">
      
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 mb-2">
        <div>
          <nav aria-label="Breadcrumb" className="flex items-center gap-2 text-xs text-slate-600 mb-2">
            <Link href="/dashboard" className="hover:text-primary transition-colors">Trang chủ</Link>
            <ChevronRight className="w-3.5 h-3.5 text-slate-400" aria-hidden="true" />
            <span className="text-primary font-semibold" aria-current="page">Kho lưu trữ đề thi</span>
          </nav>
          <h1 className="text-2xl font-bold text-slate-900">Danh sách Bài thi <span className="text-slate-500 font-normal text-lg">( {filteredExams.length} đề )</span></h1>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <button
            type="button"
            onClick={openMatrixModal}
            className="px-4 py-2 bg-emerald-600 text-white font-semibold rounded-xl hover:bg-emerald-700 transition-colors flex items-center justify-center gap-2 shadow-sm min-h-[44px] text-xs sm:text-sm cursor-pointer"
          >
            <Sparkles size={18} />
            <span>Tạo đề từ Ma trận (AI)</span>
          </button>

          <Link 
            href="/dashboard/questions" 
            className="px-4 py-2 bg-primary text-white font-semibold rounded-xl hover:bg-blue-700 transition-colors flex items-center justify-center gap-2 shadow-sm min-h-[44px] text-xs sm:text-sm cursor-pointer"
          >
            <Plus size={18} />
            <span>Chọn câu hỏi tạo đề</span>
          </Link>
        </div>
      </div>

      {isLoading ? (
        <div className="flex justify-center p-12">
          <div className="w-8 h-8 border-4 border-primary border-t-transparent rounded-full animate-spin"></div>
        </div>
      ) : loadError ? (
        <div className="bg-white rounded-2xl border border-red-200/80 p-12 flex flex-col items-center justify-center text-center space-y-3 shadow-xs">
          <div className="w-14 h-14 bg-red-50 text-red-500 rounded-full flex items-center justify-center mb-1">
            <RefreshCw className="w-6 h-6" />
          </div>
          <h3 className="text-base font-bold text-slate-800">Không thể tải dữ liệu đề thi</h3>
          <p className="text-xs text-slate-500 max-w-md">{loadError}</p>
          <button
            type="button"
            onClick={fetchExams}
            className="mt-2 px-5 py-2.5 bg-primary hover:bg-blue-700 text-white text-xs font-bold rounded-xl shadow-xs transition-all flex items-center gap-2 cursor-pointer min-h-[40px]"
          >
            <RefreshCw className="w-3.5 h-3.5" />
            <span>Thử lại</span>
          </button>
        </div>
      ) : (
        <ExamTable exams={paginatedExams} onDelete={(id) => setDeleteId(id)} />
      )}
      
      {!isLoading && !loadError && filteredExams.length > 0 && (
        <div className="pt-0">
          <Pagination 
            currentPage={currentPage} 
            totalPages={totalPages} 
            totalItems={filteredExams.length} 
            startIndex={startIndex} 
            endIndex={endIndex} 
            itemName="đề thi"
            onPageChange={(page) => {
              const params = new URLSearchParams(searchParams.toString());
              params.set('page', page.toString());
              router.push(`?${params.toString()}`, { scroll: true });
            }}
          />
        </div>
      )}
          
      <ConfirmModal
        isOpen={!!deleteId}
        onClose={() => setDeleteId(null)}
        onConfirm={handleDelete}
        title="Xóa đề thi"
        description="Bạn có chắc chắn muốn xóa đề thi này? Hành động này không thể hoàn tác."
        confirmText="Xóa"
        isDestructive={true}
      />

      {showMatrixModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 backdrop-blur-xs p-4">
          <div className="bg-white rounded-2xl max-w-lg w-full p-6 shadow-xl border border-slate-200">
            <div className="flex items-center justify-between mb-4">
              <div className="flex items-center gap-2">
                <Sparkles className="w-5 h-5 text-emerald-600" />
                <h2 className="text-lg font-bold text-slate-900">Tạo đề thi từ Ma trận đặc tả</h2>
              </div>
              <button
                type="button"
                onClick={() => !isGeneratingMatrix && setShowMatrixModal(false)}
                className="p-1.5 text-slate-400 hover:text-slate-600 rounded-lg cursor-pointer"
                aria-label="Đóng"
              >
                <X size={18} />
              </button>
            </div>

            <form onSubmit={handleGenerateFromMatrix} className="space-y-4">
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-sm font-semibold text-slate-700 mb-1.5">
                    Khối lớp
                  </label>
                  <select
                    value={selectedGrade}
                    onChange={(e) => setSelectedGrade(e.target.value)}
                    disabled={isGeneratingMatrix}
                    className="w-full rounded-xl border border-slate-200 px-3 py-2.5 text-sm text-slate-800 focus:outline-none focus:ring-2 focus:ring-emerald-500"
                  >
                    {['5', '6', '7', '8', '9'].map((g) => (
                      <option key={g} value={g}>
                        Lớp {g}
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="block text-sm font-semibold text-slate-700 mb-1.5">
                    Kỳ thi
                  </label>
                  <select
                    value={selectedTerm}
                    onChange={(e) => setSelectedTerm(e.target.value)}
                    disabled={isGeneratingMatrix}
                    className="w-full rounded-xl border border-slate-200 px-3 py-2.5 text-sm text-slate-800 focus:outline-none focus:ring-2 focus:ring-emerald-500"
                  >
                    {['Giữa kỳ 1', 'Cuối kỳ 1', 'Giữa kỳ 2', 'Cuối kỳ 2', 'Tuyển sinh 10'].map((t) => (
                      <option key={t} value={t}>
                        {t}
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div>
                <label className="block text-sm font-semibold text-slate-700 mb-1.5">
                  Ma trận &amp; Bản đặc tả tương ứng
                </label>
                {filteredMatrices.length > 0 ? (
                  <select
                    value={selectedMatrixId}
                    onChange={(e) => setSelectedMatrixId(e.target.value)}
                    disabled={isGeneratingMatrix}
                    className="w-full rounded-xl border border-slate-200 px-3 py-2.5 text-sm text-slate-800 focus:outline-none focus:ring-2 focus:ring-emerald-500"
                  >
                    {filteredMatrices.map((m) => (
                      <option key={m.id} value={m.id}>
                        {m.title} ({m.itemCount} ý • {m.durationMinutes} phút • {m.totalPoints}đ)
                      </option>
                    ))}
                  </select>
                ) : (
                  <div className="rounded-xl border border-amber-200 bg-amber-50 px-3 py-2.5 text-xs text-amber-800">
                    Chưa có file ma trận cho <strong>Lớp {selectedGrade} — {selectedTerm}</strong>. Hãy gửi ảnh hoặc thêm file JSON vào thư mục ma trận để kích hoạt.
                  </div>
                )}
              </div>

              <div>
                <label className="block text-sm font-semibold text-slate-700 mb-1.5">
                  Tên đề thi (tùy chọn)
                </label>
                <input
                  type="text"
                  value={customTitle}
                  onChange={(e) => setCustomTitle(e.target.value)}
                  disabled={isGeneratingMatrix}
                  placeholder="Để trống để dùng tên mặc định theo ma trận"
                  className="w-full rounded-xl border border-slate-200 px-3 py-2.5 text-sm text-slate-800 focus:outline-none focus:ring-2 focus:ring-emerald-500"
                />
              </div>

              <p className="text-xs text-slate-500 leading-relaxed">
                Hệ thống sẽ dùng AI soạn mới toàn bộ bộ câu hỏi tự luận (kèm lời giải chi tiết KaTeX) khớp đúng từng mục trong bản đặc tả và tự động ghép thành đề thi nháp.
              </p>

              <div className="flex items-center justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setShowMatrixModal(false)}
                  disabled={isGeneratingMatrix}
                  className="px-4 py-2 rounded-xl border border-slate-200 text-sm font-semibold text-slate-600 hover:bg-slate-50 cursor-pointer"
                >
                  Hủy
                </button>
                <button
                  type="submit"
                  disabled={isGeneratingMatrix || !selectedMatrixId}
                  className="px-4 py-2 rounded-xl bg-emerald-600 text-white text-sm font-semibold hover:bg-emerald-700 disabled:opacity-60 flex items-center gap-2 cursor-pointer"
                >
                  {isGeneratingMatrix && <Loader2 className="w-4 h-4 animate-spin" />}
                  <span>{isGeneratingMatrix ? 'Đang tạo câu hỏi & đề thi...' : 'Tạo bộ câu hỏi & Đề thi'}</span>
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  )
}
