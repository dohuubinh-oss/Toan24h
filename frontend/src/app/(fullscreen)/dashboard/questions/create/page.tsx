'use client'

import React, { useState, useCallback, useRef } from 'react'
import { ArrowLeft, ChevronsLeft, ChevronLeft, ChevronRight, ChevronsRight, Trash2, Save, Sparkles, Loader2, Plus } from 'lucide-react'
import Link from 'next/link'
import { useRouter, useSearchParams } from 'next/navigation'
import JsonInputSection from '@/components/questions/creator/JsonInputSection'
import QuestionEditorSection from '@/components/questions/creator/QuestionEditorSection'
import QuestionSettingsSidebar from '@/components/questions/creator/QuestionSettingsSidebar'
import AiQuestionExtractModal from '@/components/questions/creator/AiQuestionExtractModal'
import { Button } from '@/components/ui/Button'
import { QuestionBlock, Question } from '@/types/question'
import { apiFetch } from '@/lib/api'
import { getQuestion, updateQuestion as apiUpdateQuestion } from '@/lib/api'
import { extractDiagramSvg } from '@/lib/diagram-utils'
import { Suspense, useEffect } from 'react'
import { toast } from '@/components/ui/ToastProvider'

export default function CreateQuestionPage() {
  return (
    <Suspense fallback={<div className="flex h-screen items-center justify-center"><Loader2 className="w-8 h-8 animate-spin text-primary" /></div>}>
      <CreateQuestionContent />
    </Suspense>
  )
}

const createDefaultBlankBlock = (): QuestionBlock => ({
  shared_content: '',
  diagram_svg: null,
  questions: [{
    content: '',
    type: 'Trắc nghiệm',
    type_question: 'single',
    grade: 9,
    topic: '',
    difficulty_level: 'Thông hiểu',
    difficulty_point: 5.0,
    point: 1,
    tags: [],
    options: ['', '', '', ''],
    correct_answer: '',
    solution_guide: '',
    hint: '',
    short_answer: '',
    general_method: '',
    mistakes: ''
  }],
  is_group: false
})

function CreateQuestionContent() {
  const [questionBlocks, setQuestionBlocks] = useState<QuestionBlock[]>([createDefaultBlankBlock()])
  const [currentBlockIndex, setCurrentBlockIndex] = useState(0)
  const [currentQuestionIndex, setCurrentQuestionIndex] = useState(0)
  const [isSaving, setIsSaving] = useState(false)
  const [isVerifying, setIsVerifying] = useState(false)
  const [verifyMap, setVerifyMap] = useState<Record<string, { status: 'pass' | 'reject'; reason: string }>>({})
  const [isAiModalOpen, setIsAiModalOpen] = useState(false)
  const [extractedJson, setExtractedJson] = useState('')
  const [editId, setEditId] = useState<string | null>(null)
  const editorRef = useRef<HTMLDivElement>(null)
  const router = useRouter()
  const searchParams = useSearchParams()

  useEffect(() => {
    if (searchParams.get('from') !== 'ai-lecture') return
    try {
      const raw = sessionStorage.getItem('ai_generated_questions_draft')
      if (!raw) return
      const parsed = JSON.parse(raw)
      if (!Array.isArray(parsed) || parsed.length === 0) return

      const blocks: QuestionBlock[] = parsed.map((q: any) => ({
        shared_content: '',
        diagram_svg: null,
        is_group: false,
        questions: [{
          content: q.content || '',
          type: q.type || 'Trắc nghiệm',
          type_question: 'single',
          cate: q.cate || 'practice',
          grade: Number(q.grade) || 8,
          topic: q.topic || '',
          difficulty_level: q.difficultyLevel || q.difficulty_level || 'Thông hiểu',
          difficulty_point: Number(q.difficultyPoint ?? q.difficulty_point) || 2,
          point: Number(q.point) || 1,
          tags: Array.isArray(q.tags) ? q.tags : [],
          options: Array.isArray(q.options) && q.options.length > 0 ? q.options : ['', '', '', ''],
          correct_answer: q.correctAnswer || q.correct_answer || '',
          solution_guide: q.solutionGuide || q.solution_guide || '',
          hint: q.hint || '',
          short_answer: q.quickSolveTips || q.shortAnswer || q.short_answer || '',
          general_method: q.generalMethod || q.general_method || '',
          mistakes: q.mistakes || ''
        }]
      }))

      setQuestionBlocks(blocks)
      setCurrentBlockIndex(0)
      setCurrentQuestionIndex(0)
      sessionStorage.removeItem('ai_generated_questions_draft')
      toast.success(`Đã nạp ${blocks.length} câu hỏi từ AI. Thầy cô hãy kiểm tra và bấm Lưu!`)
    } catch {
      sessionStorage.removeItem('ai_generated_questions_draft')
    }
  }, [searchParams])

  useEffect(() => {
    const id = searchParams.get('id')
    if (id) {
      setEditId(id)
      getQuestion(id).then(q => {
        if (q) {
          const diagram = extractDiagramSvg(q.diagram_svg, q.solution_guide);
          // Wrap in QuestionBlock for compatibility with the editor format
          if (q.type_question === 'group' && q.subQuestions) {
            setQuestionBlocks([{
              shared_content: q.content,
              diagram_svg: diagram,
              questions: q.subQuestions.map(sub => ({
                ...sub,
                diagram_svg: null
              })),
              is_group: true
            }])
          } else {
            setQuestionBlocks([{
              shared_content: '',
              diagram_svg: diagram,
              questions: [{
                ...q,
                diagram_svg: diagram
              }],
              is_group: false
            }])
          }
        }
      }).catch(err => {
        console.error("Failed to fetch question for edit:", err)
      })
    }
  }, [searchParams])

  const scrollToEditor = () => {
    setTimeout(() => {
      if (editorRef.current) {
        const yOffset = -100; // offset for sticky header
        const element = editorRef.current;
        const y = element.getBoundingClientRect().top + window.scrollY + yOffset;
        window.scrollTo({ top: y, behavior: 'smooth' });
      }
    }, 50)
  }

  const handleProcessJson = useCallback((blocks: QuestionBlock[]) => {
    setQuestionBlocks(blocks);
    setCurrentBlockIndex(0);
    setCurrentQuestionIndex(0);
    scrollToEditor();
  }, []);

  const handleAiExtracted = useCallback((blocks: QuestionBlock[], rawJson?: string) => {
    const jsonStr = rawJson || JSON.stringify(blocks, null, 2);
    setExtractedJson(jsonStr);
    setQuestionBlocks(blocks);
    setCurrentBlockIndex(0);
    setCurrentQuestionIndex(0);
    scrollToEditor();

    const totalCount = blocks.reduce((acc, b) => acc + (b.questions?.length || 0), 0);
    toast.success(`Đã bóc tách thành công ${totalCount} câu hỏi từ ảnh đề thi!`);
  }, []);

  const handleCreateBlankQuestion = useCallback(() => {
    setQuestionBlocks([createDefaultBlankBlock()]);
    setCurrentBlockIndex(0);
    setCurrentQuestionIndex(0);
    scrollToEditor();
  }, []);

  const handleAddNewQuestion = useCallback(() => {
    setQuestionBlocks(prev => {
      const next = [...prev, createDefaultBlankBlock()];
      setCurrentBlockIndex(next.length - 1);
      setCurrentQuestionIndex(0);
      return next;
    });
    scrollToEditor();
    toast.success("Đã thêm câu hỏi mới");
  }, []);

  const handleNext = useCallback(() => {
    if (questionBlocks.length === 0) return;
    const currentBlock = questionBlocks[currentBlockIndex];
    if (currentQuestionIndex < currentBlock.questions.length - 1) {
      setCurrentQuestionIndex(prev => prev + 1);
    } else if (currentBlockIndex < questionBlocks.length - 1) {
      setCurrentBlockIndex(prev => prev + 1);
      setCurrentQuestionIndex(0);
    }
    scrollToEditor()
  }, [questionBlocks, currentBlockIndex, currentQuestionIndex])

  const handlePrev = useCallback(() => {
    if (questionBlocks.length === 0) return;
    if (currentQuestionIndex > 0) {
      setCurrentQuestionIndex(prev => prev - 1);
    } else if (currentBlockIndex > 0) {
      const prevBlock = questionBlocks[currentBlockIndex - 1];
      setCurrentBlockIndex(prev => prev - 1);
      setCurrentQuestionIndex(prevBlock.questions.length - 1);
    }
    scrollToEditor()
  }, [questionBlocks, currentBlockIndex, currentQuestionIndex])

  const handlePrevBlock = useCallback(() => {
    if (questionBlocks.length === 0) return;
    if (currentBlockIndex > 0) {
      setCurrentBlockIndex(prev => prev - 1);
      setCurrentQuestionIndex(0);
      scrollToEditor();
    }
  }, [questionBlocks, currentBlockIndex]);

  const handleNextBlock = useCallback(() => {
    if (questionBlocks.length === 0) return;
    if (currentBlockIndex < questionBlocks.length - 1) {
      setCurrentBlockIndex(prev => prev + 1);
      setCurrentQuestionIndex(0);
      scrollToEditor();
    }
  }, [questionBlocks, currentBlockIndex]);

  const handleDeleteCurrentQuestion = useCallback(() => {
    if (questionBlocks.length === 0) return;
    setQuestionBlocks(prev => {
      const newBlocks = [...prev];
      const block = newBlocks[currentBlockIndex];
      if (!block) return prev;

      if (block.questions.length > 1) {
        const newQuestions = block.questions.filter((_, idx) => idx !== currentQuestionIndex);
        newBlocks[currentBlockIndex] = {
          ...block,
          questions: newQuestions,
          is_group: newQuestions.length > 1
        };
        if (currentQuestionIndex >= newQuestions.length) {
          setCurrentQuestionIndex(Math.max(0, newQuestions.length - 1));
        }
      } else {
        newBlocks.splice(currentBlockIndex, 1);
        if (currentBlockIndex >= newBlocks.length) {
          setCurrentBlockIndex(Math.max(0, newBlocks.length - 1));
        }
        setCurrentQuestionIndex(0);
      }

      if (newBlocks.length === 0) {
        setCurrentBlockIndex(0);
        setCurrentQuestionIndex(0);
        return [createDefaultBlankBlock()];
      }

      return newBlocks;
    });
    toast.success("Đã xóa câu hỏi");
  }, [questionBlocks, currentBlockIndex, currentQuestionIndex]);

  const handleAddSubQuestion = useCallback(() => {
    setQuestionBlocks(prev => {
      const currentBlock = prev[currentBlockIndex];
      if (!currentBlock) return prev;

      const templateQuestion: Question = {
        type_question: 'group',
        content: '',
        type: 'Trắc nghiệm',
        grade: currentBlock.questions[0]?.grade || 9,
        topic: currentBlock.questions[0]?.topic || '',
        difficulty_level: 'Thông hiểu',
        difficulty_point: 5.0,
        point: 1,
        tags: currentBlock.questions[0]?.tags || [],
        options: ['', '', '', ''],
        correct_answer: '',
        solution_guide: '',
      };

      const newQuestions = [...currentBlock.questions, templateQuestion];
      const newBlocks = [...prev];
      newBlocks[currentBlockIndex] = {
        ...currentBlock,
        is_group: true,
        questions: newQuestions,
      };
      return newBlocks;
    });
    const block = questionBlocks[currentBlockIndex];
    if (block) {
      setCurrentQuestionIndex(block.questions.length);
    }
    toast.success("Đã thêm câu hỏi con mới");
  }, [currentBlockIndex, questionBlocks]);

  const updateQuestion = useCallback((field: keyof Question, value: any) => {
    setQuestionBlocks(prev => {
      const currentBlock = prev[currentBlockIndex];
      if (!currentBlock || !currentBlock.questions[currentQuestionIndex]) {
        return prev;
      }
      
      const newBlocks = [...prev];
      
      if (field === 'gg_drive' || field === 'book_name') {
        // Đồng bộ nguồn Tham khảo cho TẤT CẢ các câu hỏi trong tất cả các block
        return newBlocks.map(block => ({
          ...block,
          questions: block.questions.map(q => ({
            ...q,
            gg_drive: value,
            book_name: value
          }))
        }));
      } else if (field === 'cate') {
        // Đồng bộ Phân loại (Bài tập / Đề thi) cho TẤT CẢ các câu hỏi khi có thay đổi
        return newBlocks.map(block => ({
          ...block,
          questions: block.questions.map(q => ({
            ...q,
            cate: value
          }))
        }));
      } else {
        const newQuestions = [...currentBlock.questions];
        newQuestions[currentQuestionIndex] = {
          ...newQuestions[currentQuestionIndex],
          [field]: value
        };
        newBlocks[currentBlockIndex] = {
          ...currentBlock,
          questions: newQuestions
        };
        return newBlocks;
      }
    });
  }, [currentBlockIndex, currentQuestionIndex])

  const updateBlock = useCallback((field: keyof QuestionBlock, value: any) => {
    setQuestionBlocks(prev => {
      const currentBlock = prev[currentBlockIndex];
      if (!currentBlock) {
        return prev;
      }
      
      const newBlocks = [...prev];
      newBlocks[currentBlockIndex] = {
        ...currentBlock,
        [field]: value
      };
      
      return newBlocks;
    });
  }, [currentBlockIndex])

  const handleVerifyQuestions = useCallback(async () => {
    const items: Array<{
      id: string
      type: string
      content: string
      options: string[]
      correctAnswer: string
      solutionGuide: any
    }> = []

    questionBlocks.forEach((block, bi) => {
      block.questions.forEach((q, qi) => {
        const key = `${bi}-${qi}`
        if (verifyMap[key]) return
        items.push({
          id: key,
          type: q.type || 'Trắc nghiệm',
          content: q.content || '',
          options: Array.isArray(q.options) ? q.options : [],
          correctAnswer: q.correct_answer || '',
          solutionGuide: q.solution_guide || null,
        })
      })
    })

    if (items.length === 0) {
      toast.success('Tất cả câu hỏi đã được kiểm tra!')
      return
    }

    setIsVerifying(true)
    try {
      const token = typeof window !== 'undefined' ? localStorage.getItem('token') : null
      const baseUrl = process.env.NEXT_PUBLIC_API_URL || '/api/v1'
      const res = await fetch(`${baseUrl}/questions/verify-ai`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
        credentials: 'include',
        body: JSON.stringify({ questions: items.slice(0, 20) }),
      })
      const data = await res.json()
      if (!res.ok) {
        throw new Error(data?.error || 'Không thể kiểm tra câu hỏi bằng AI')
      }
      const next = { ...verifyMap }
      let passed = 0
      let rejected = 0
      for (const r of data.results || []) {
        if (r?.id) {
          const status = r.status === 'reject' ? 'reject' : 'pass'
          next[r.id] = { status, reason: r.reason || '' }
          if (status === 'reject') rejected++
          else passed++
        }
      }
      setVerifyMap(next)
      if (rejected > 0) {
        toast.error(`Kiểm tra xong: ${passed} câu đạt, ${rejected} câu bị loại!`)
      } else {
        toast.success(`Kiểm tra xong: ${passed} câu đều đạt chuẩn!`)
      }
    } catch (err: any) {
      toast.error(err?.message || 'Lỗi khi gọi AI kiểm tra câu hỏi')
    } finally {
      setIsVerifying(false)
    }
  }, [questionBlocks, verifyMap])

  const handleSave = useCallback(async () => {
    if (questionBlocks.length === 0) {
      toast.error("Không có câu hỏi nào để lưu!");
      return;
    }

    // Đồng bộ nguồn Tham khảo (nếu có) cho tất cả các câu hỏi
    const referenceLink = (
      questionBlocks[0]?.questions?.[0]?.gg_drive || 
      questionBlocks[0]?.questions?.[0]?.book_name || 
      (questionBlocks[0] as any)?.gg_drive || 
      ''
    ).trim();

    if (referenceLink) {
      questionBlocks.forEach(b => {
        b.questions.forEach(q => {
          if (!q.gg_drive?.trim()) q.gg_drive = referenceLink;
          if (!q.book_name?.trim()) q.book_name = referenceLink;
        });
      });
    }

    try {
      setIsSaving(true);

      if (editId) {
        // If editing a group question, we assume the backend endpoint handles the whole hierarchy or we just send the single root Question if 'single'
        const block = questionBlocks[0];
        const isGroup = (block.is_group === true || 
          block.type_question === 'group' || 
          (!!block.shared_content && block.shared_content.trim() !== '')) && 
          (block.questions && block.questions.length > 1);
        
        let payload: Partial<Question>;
        if (isGroup) {
          const firstSub = block.questions.length > 0 ? block.questions[0] : null;
          const groupDiagram = extractDiagramSvg(block.diagram_svg || firstSub?.diagram_svg, firstSub?.solution_guide) || null;
          payload = {
            id: editId,
            type_question: 'group',
            content: block.shared_content,
            diagram_svg: groupDiagram,
            grade: firstSub?.grade || 0,
            topic: firstSub?.topic || '',
            difficulty_level: firstSub?.difficulty_level || 'Nhận biết',
            subQuestions: block.questions.map(q => {
              let cleanSol = q.solution_guide;
              if (cleanSol && typeof cleanSol === 'object') {
                cleanSol = { ...cleanSol, diagram_svg: null };
              }
              return {
                ...q,
                diagram_svg: null,
                solution_guide: cleanSol
              };
            })
          };
        } else {
          const singleDiagram = extractDiagramSvg(block.questions[0]?.diagram_svg || block.diagram_svg, block.questions[0]?.solution_guide) || null;
          payload = {
            ...block.questions[0],
            diagram_svg: singleDiagram,
            id: editId,
            type_question: 'single'
          };
        }
        
        const result = await apiUpdateQuestion(editId, payload);
        if (result) {
          toast.success('Cập nhật câu hỏi thành công!');
        } else {
          throw new Error('Cập nhật thất bại. Backend trả về lỗi hoặc thiếu thông tin.');
        }
      } else {
        const payload = questionBlocks.map(block => {
          const isGroup = (block.is_group === true || 
            block.type_question === 'group' || 
            (!!block.shared_content && block.shared_content.trim() !== '')) && 
            (block.questions && block.questions.length > 1);

          if (isGroup) {
            const groupDiagram = extractDiagramSvg(block.diagram_svg || block.questions[0]?.diagram_svg, block.questions[0]?.solution_guide) || null;
            return {
              shared_content: block.shared_content,
              diagram_svg: groupDiagram,
              type_question: 'group' as const,
              is_group: true,
              point: block.point || block.questions.length || 1,
              questions: block.questions.map(q => {
                let cleanSol = q.solution_guide;
                if (cleanSol && typeof cleanSol === 'object') {
                  cleanSol = { ...cleanSol, diagram_svg: null };
                }
                return {
                  ...q,
                  type_question: 'group' as const,
                  diagram_svg: null,
                  solution_guide: cleanSol,
                  grade: typeof q.grade === 'string' ? parseInt(q.grade) : (q.grade || 0),
                  difficulty_point: q.difficulty_point || 0,
                  point: q.point || 1,
                };
              })
            };
          }

          // Câu hỏi đơn
          const singleDiagram = extractDiagramSvg(block.questions[0]?.diagram_svg || block.diagram_svg, block.questions[0]?.solution_guide) || null;
          return {
            shared_content: null,
            diagram_svg: singleDiagram,
            type_question: 'single' as const,
            is_group: false,
            point: block.point || 1,
            questions: block.questions.map(q => ({
              ...q,
              type_question: 'single' as const,
              diagram_svg: extractDiagramSvg(q.diagram_svg || block.diagram_svg, q.solution_guide) || singleDiagram,
              grade: typeof q.grade === 'string' ? parseInt(q.grade) : (q.grade || 0),
              difficulty_point: q.difficulty_point || 0,
              point: q.point || 1,
            }))
          };
        });

        await apiFetch('/questions/bulk', {
          method: 'POST',
          body: JSON.stringify(payload)
        });
      }
      
      router.back();
    } catch (error: any) {
      console.error("Lỗi khi lưu:", error);
      toast.error("Lỗi khi lưu: " + error.message);
    } finally {
      setIsSaving(false);
    }
  }, [questionBlocks, router, editId])

  const currentBlock = questionBlocks[currentBlockIndex] || null;
  const currentQuestion = currentBlock?.questions[currentQuestionIndex] || null;
  const totalBlocks = questionBlocks.length;
  const isGroup = (currentBlock?.is_group === true || 
    currentBlock?.type_question === 'group' ||
    (!!currentBlock?.shared_content && currentBlock.shared_content.trim() !== '')) && 
    (currentBlock?.questions && currentBlock.questions.length > 1);
  const currentSubIndex = currentQuestionIndex + 1;
  const totalSubInBlock = currentBlock?.questions.length || 1;

  const isFirstQuestion = currentBlockIndex === 0 && currentQuestionIndex === 0;
  const isLastQuestion = currentBlockIndex === totalBlocks - 1 && currentQuestionIndex === totalSubInBlock - 1;

  return (
    <div className="bg-slate-50 min-h-screen font-display pb-20 lg:pb-0">
      {/* Header */}
      <header className="sticky top-0 z-50 bg-white border-b border-slate-200 w-full">
        <div className="max-w-7xl mx-auto px-4 lg:px-6 py-4 flex items-center justify-between">
          <div className="flex items-center gap-4">
            <Link 
              href="/dashboard/questions" 
              aria-label="Quay lại danh sách câu hỏi"
              className="min-w-[44px] min-h-[44px] w-11 h-11 flex items-center justify-center hover:bg-slate-100 rounded-xl transition-colors text-slate-500 cursor-pointer"
            >
              <ArrowLeft className="w-5 h-5" />
            </Link>
            <div className="flex items-center gap-3">
              <h1 className="text-xl font-semibold text-slate-800">{editId ? 'Sửa câu hỏi' : 'Thêm câu hỏi thông minh'}</h1>
            </div>
          </div>
          
          <div className="flex items-center gap-3">
            <Button
              type="button"
              variant="outline"
              onClick={handleVerifyQuestions}
              disabled={isVerifying || isSaving || questionBlocks.length === 0}
              className="min-h-[44px] px-4 flex items-center gap-2 rounded-xl font-bold text-xs border-primary/30 text-primary hover:bg-primary/5"
            >
              {isVerifying ? <Loader2 className="w-4 h-4 animate-spin" /> : null}
              {isVerifying ? "Đang kiểm tra..." : "Kiểm tra câu hỏi"}
            </Button>
            <Button onClick={handleSave} disabled={isSaving || questionBlocks.length === 0} className="min-h-[44px] px-6 flex items-center gap-2 shadow-sm shadow-primary/20 rounded-xl font-bold text-xs">
              {isSaving ? <Loader2 className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
              {isSaving ? "Đang lưu..." : (editId ? "Cập nhật" : "Lưu vào ngân hàng")}
            </Button>
          </div>
        </div>
      </header>

      {/* Main Layout */}
      <main className="max-w-7xl mx-auto p-4 lg:p-6 pb-28 lg:pb-28">
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-8 items-start">
          
          {/* Left Column - Input and Editor */}
          <div className="lg:col-span-8 space-y-6">
            {verifyMap[`${currentBlockIndex}-${currentQuestionIndex}`] && (() => {
              const v = verifyMap[`${currentBlockIndex}-${currentQuestionIndex}`]
              const isRejected = v.status === 'reject'
              return (
                <div className={`px-4 py-3 rounded-2xl border text-xs sm:text-sm font-semibold flex items-center justify-between gap-3 ${
                  isRejected
                    ? 'bg-rose-50 border-rose-200 text-rose-800'
                    : 'bg-emerald-50 border-emerald-200 text-emerald-800'
                }`}>
                  <span>
                    {isRejected
                      ? `Bị loại: ${v.reason || 'AI phát hiện đáp án hoặc lời giải chưa chính xác.'}`
                      : 'Đạt: AI xác nhận đáp án và lời giải hợp lệ.'}
                  </span>
                </div>
              )
            })()}
            <JsonInputSection 
              onProcessJson={handleProcessJson}
              onAiExtract={() => setIsAiModalOpen(true)}
              currentGlobalIndex={currentBlockIndex + 1}
              totalQuestions={totalBlocks}
              currentQuestion={currentQuestion}
              onNext={handleNext}
              onPrev={handlePrev}
              initialValue={extractedJson}
            />

            <div ref={editorRef} className="scroll-mt-24">
              <QuestionEditorSection 
                currentBlock={currentBlock}
                currentQuestion={currentQuestion}
                updateBlock={updateBlock}
                updateQuestion={updateQuestion}
                currentQuestionIndex={currentQuestionIndex}
                onSelectSubQuestion={(idx) => setCurrentQuestionIndex(idx)}
                onAddSubQuestion={handleAddSubQuestion}
              />
            </div>
          </div>

          {/* Right Column - Sidebar Settings */}
          <div className="lg:col-span-4">
            <QuestionSettingsSidebar 
              currentQuestion={currentQuestion}
              updateQuestion={updateQuestion}
            />
          </div>

        </div>
      </main>

      {/* Floating Action Bar (Navigation Controls) */}
      {totalBlocks > 0 && (
        <div className="fixed bottom-6 left-1/2 -translate-x-1/2 bg-white border border-slate-200/80 shadow-2xl rounded-2xl px-3 py-2 flex items-center gap-2 sm:gap-3 z-50 animate-in slide-in-from-bottom-6 max-w-[calc(100vw-24px)] overflow-x-auto">
          <button 
            className="min-w-[44px] min-h-[44px] w-11 h-11 flex items-center justify-center hover:bg-slate-100 rounded-xl transition-colors text-slate-600 disabled:opacity-30 disabled:hover:bg-transparent cursor-pointer shrink-0" 
            onClick={handlePrevBlock}
            disabled={currentBlockIndex === 0}
            title="Câu lớn trước đó"
            aria-label="Câu lớn trước đó"
          >
            <ChevronsLeft className="w-5 h-5" />
          </button>
          <button 
            className="min-w-[44px] min-h-[44px] w-11 h-11 flex items-center justify-center hover:bg-slate-100 rounded-xl transition-colors text-slate-600 disabled:opacity-30 disabled:hover:bg-transparent cursor-pointer shrink-0" 
            onClick={handlePrev}
            disabled={isFirstQuestion}
            title="Câu trước"
            aria-label="Câu trước"
          >
            <ChevronLeft className="w-5 h-5" />
          </button>
          
          <div className="px-3 sm:px-5 py-1 flex items-center gap-2 sm:gap-3 border-x border-slate-200 shrink-0">
            <span className="text-sm font-black text-primary uppercase tracking-wider whitespace-nowrap">
              Câu {currentBlockIndex + 1}
            </span>
            {isGroup && (
              <span className="px-2 py-0.5 bg-red-100 text-red-600 text-xs font-bold rounded-lg uppercase tracking-wider border border-red-200 hidden sm:inline-block whitespace-nowrap">
                Chùm ({currentSubIndex}/{totalSubInBlock})
              </span>
            )}
            <span className="text-xs font-bold text-slate-500 uppercase tracking-wider whitespace-nowrap">
              / {totalBlocks}
            </span>
          </div>
          
          <button 
            className="min-w-[44px] min-h-[44px] w-11 h-11 flex items-center justify-center hover:bg-slate-100 rounded-xl transition-colors text-slate-600 disabled:opacity-30 disabled:hover:bg-transparent cursor-pointer shrink-0" 
            onClick={handleNext}
            disabled={isLastQuestion}
            title="Câu tiếp theo"
            aria-label="Câu tiếp theo"
          >
            <ChevronRight className="w-5 h-5" />
          </button>
          <button 
            className="min-w-[44px] min-h-[44px] w-11 h-11 flex items-center justify-center hover:bg-slate-100 rounded-xl transition-colors text-slate-600 disabled:opacity-30 disabled:hover:bg-transparent cursor-pointer shrink-0" 
            onClick={handleNextBlock}
            disabled={currentBlockIndex === totalBlocks - 1}
            title="Câu lớn tiếp theo"
            aria-label="Câu lớn tiếp theo"
          >
            <ChevronsRight className="w-5 h-5" />
          </button>
          
          <div className="w-px h-6 bg-slate-200 mx-1 shrink-0"></div>
          <button 
            className="min-w-[44px] min-h-[44px] px-3 flex items-center gap-1.5 hover:bg-primary/10 text-primary rounded-xl transition-colors font-bold text-xs cursor-pointer shrink-0" 
            title="Thêm câu hỏi mới"
            aria-label="Thêm câu hỏi mới"
            onClick={handleAddNewQuestion}
          >
            <Plus className="w-4 h-4" />
            <span className="hidden sm:inline">Thêm câu</span>
          </button>
          <button 
            className="min-w-[44px] min-h-[44px] w-11 h-11 flex items-center justify-center text-red-500 hover:bg-red-50 rounded-xl transition-colors cursor-pointer shrink-0" 
            title="Xóa câu này"
            aria-label="Xóa câu này"
            onClick={handleDeleteCurrentQuestion}
          >
            <Trash2 className="w-5 h-5" />
          </button>
        </div>
      )}

      {/* AI Extraction Modal */}
      <AiQuestionExtractModal
        isOpen={isAiModalOpen}
        onClose={() => setIsAiModalOpen(false)}
        onExtracted={handleAiExtracted}
        defaultGrade={currentQuestion?.grade || (questionBlocks[0]?.questions[0]?.grade)}
      />
    </div>
  )
}
