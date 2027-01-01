import React from 'react'
import { BookOpen, ChevronDown, Play, FileEdit, Lightbulb } from 'lucide-react'
import { DangToanItem } from '@/components/lecture/creator/LectureCreatorContext'
import MathText from '@/components/ui/MathText'
import { AiGenerateQuestionButton } from '@/components/lecture/AiGenerateFromDangToanModal'

interface LectureConceptProps {
  basicConcept: string;
  isStaff?: boolean;
  grade?: string | number;
  topic?: string;
  title?: string;
}

const stripDangPrefix = (name: string): string => {
  return name.replace(/^\s*dạng\s+\d+\s*[:.\-–—]\s*/i, '').trim()
}

const stripBaiPrefix = (name: string): string => {
  return name.replace(/^\s*bài\s+\d+\s*[:.\-–—]\s*/i, '').trim()
}

const stripHtmlForPrompt = (html: string): string => {
  return html
    .replace(/<img[^>]*>/gi, '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
}

interface LectureExamplesProps {
  examples?: DangToanItem[];
  isStaff?: boolean;
  grade?: string | number;
  topic?: string;
}

const getMediaUrl = (url: string) => {
  if (!url) return '';
  if (url.startsWith('http')) return url;
  const baseUrl = process.env.NEXT_PUBLIC_API_URL ? process.env.NEXT_PUBLIC_API_URL.replace('/api/v1', '') : 'https://api.toan6789.vn';
  return baseUrl + url;
}

export function LectureConcept({ basicConcept, isStaff = false, grade = '', topic = '', title = '' }: LectureConceptProps) {
  if (!basicConcept) return null;

  return (
    <section className="bg-white rounded-2xl border border-slate-200 shadow-sm overflow-hidden flex flex-col mb-6">
      <details className="group" open>
        <summary className="p-4 bg-white flex flex-wrap items-center justify-between gap-4 cursor-pointer list-none">
          <div className="flex items-center gap-2 px-2 text-primary">
            <BookOpen size={20} />
            <h2 className="text-sm font-bold uppercase tracking-widest text-slate-700">1. Tóm tắt lý thuyết &amp; Khái niệm</h2>
          </div>
          <div className="flex items-center gap-2 ml-auto">
            {isStaff && (
              <AiGenerateQuestionButton
                grade={grade}
                topic={topic || title}
                dangToanName={`Kiến thức về ${stripBaiPrefix(title || topic)}`}
                methodContent={stripHtmlForPrompt(basicConcept)}
              />
            )}
            <ChevronDown className="text-slate-400 transition-transform duration-300 group-open:rotate-180" size={20} />
          </div>
        </summary>
        <div className="p-0 flex-grow">
          <div className="flex flex-col h-full">
            <div className="flex-grow">
              <MathText 
                className="prose max-w-none text-slate-800 [&_img]:!w-full [&_img]:!min-w-full [&_img]:!max-w-full [&_img]:!h-auto [&_img]:block [&_img]:m-0 [&_p:has(img)]:w-full [&_p:has(img)]:m-0 [&_p:not(:has(img))]:px-6 [&_p:not(:has(img))]:py-3 [&_h1]:px-6 [&_h2]:px-6 [&_h3]:px-6 [&_ul]:px-6 [&_ol]:px-6"
                content={basicConcept}
              />
            </div>
          </div>
        </div>
      </details>
    </section>
  )
}

export function LectureExamples({ examples = [], isStaff = false, grade = '', topic = '' }: LectureExamplesProps) {
  if (!examples || !Array.isArray(examples) || examples.length === 0) return null;

  const validExamples = examples.filter(dt => {
    const hasName = Boolean((dt.mathType || (dt as any).dangToanName)?.trim())
    const hasMethods = Array.isArray(dt.methods) && dt.methods.some(m => 
      Boolean(m.methodName?.trim() || (m.solution || (m as any).methodContent)?.trim() || m.exercise?.content?.trim())
    )
    return hasName || hasMethods
  })

  if (validExamples.length === 0) return null;

  return (
    <section className="bg-white rounded-2xl border border-slate-200 shadow-sm overflow-hidden flex flex-col mb-6">
      <details className="group" open>
        <summary className="p-4 bg-white flex flex-wrap items-center justify-between gap-4 cursor-pointer list-none">
          <div className="flex items-center gap-2 px-2 text-primary">
            <FileEdit size={20} />
            <h2 className="text-sm font-bold uppercase tracking-widest text-slate-700">2. Phân tích bài tập mẫu</h2>
          </div>
          <div className="flex items-center gap-2 ml-auto">
            <ChevronDown className="text-slate-400 transition-transform duration-300 group-open:rotate-180" size={20} />
          </div>
        </summary>
        <div className="px-6 pb-6 pt-2 flex-grow">
          <div className="flex flex-col h-full">
            <div className="flex-grow space-y-8">
              {validExamples.map((dt, i) => (
                <div key={dt.id} className="space-y-8">
                  <div className="relative overflow-hidden bg-primary/10 px-6 py-3 rounded-xl flex w-full items-center gap-2 flex-wrap">
                    <div className="absolute left-0 top-0 bottom-0 w-[4px] bg-primary"></div>
                    <span className="font-bold text-primary text-base shrink-0">Dạng {i + 1}:</span>
                    <MathText 
                      content={stripDangPrefix(dt.mathType || (dt as any).dangToanName || '') || `Dạng ${i + 1}`}
                      className="font-bold text-slate-800 text-base"
                    />
                    {isStaff && (
                      <AiGenerateQuestionButton
                        grade={grade}
                        topic={topic}
                        dangToanName={stripDangPrefix(dt.mathType || (dt as any).dangToanName || '') || `Dạng ${i + 1}`}
                        methodContent={
                          Array.isArray(dt.methods)
                            ? dt.methods
                                .map((m) => m.solution || (m as any).methodContent || '')
                                .filter(Boolean)
                                .join('\n\n')
                            : ''
                        }
                      />
                    )}
                  </div>

                  {Array.isArray(dt.methods) && dt.methods.map((method, j) => (
                    <div key={method.id} className="space-y-6 mt-6 first:mt-4">
                      <div className="space-y-3 mb-6">
                        <div className="flex items-center gap-2">
                          <Lightbulb size={20} className="text-primary" />
                          <h4 className="font-bold text-slate-800">{method.methodName || `Phương pháp ${j + 1}`}</h4>
                        </div>
                        {(method.solution || (method as any).methodContent) && (
                           <MathText 
                             className="prose max-w-none text-[16px] [&_p]:text-[16px] [&_li]:text-[16px] leading-relaxed text-slate-600"
                             content={method.solution || (method as any).methodContent}
                           />
                        )}
                      </div>
                      
                      {method.exercise && method.exercise.content && (
                        <div className="space-y-6 w-full mt-4">
                          <MathText 
                            className="prose max-w-none text-[17px] [&_p]:text-[17px] [&_li]:text-[17px] leading-relaxed text-slate-800"
                            content={method.exercise.content.replace(/<p[^>]*>\s*Đề bài:\s*<\/p>/gi, '')}
                          />
                        </div>
                      )}
                    </div>

                  ))}
                </div>
              ))}
            </div>
          </div>
        </div>
      </details>
    </section>
  )
}
