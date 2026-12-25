import React from 'react'
import LectureHeader from '@/components/lecture/LectureHeader'
import { LectureConcept, LectureExamples } from '@/components/lecture/LectureContent'
import LectureDetailSidebar from '@/components/lecture/LectureDetailSidebar'
import DynamicWatermark from '@/components/common/DynamicWatermark'
import { getLectureById } from '@/lib/lectureApi'
import { notFound, redirect } from 'next/navigation'
import { cookies } from 'next/headers'
import Link from 'next/link'
import { PenTool, ArrowLeft, BookOpen } from 'lucide-react'
import LectureAntiCheatTracker from '@/components/lecture/LectureAntiCheatTracker'
import { getVerifiedServerSession } from '@/lib/serverAuth'
import { getStudentGradeRedirect } from '@/lib/routeGuard'

export default async function GradeLecturePage({
  params,
  searchParams,
}: {
  params: Promise<{ grade: string, id: string }>
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>
}) {
  const resolvedParams = await params;
  const { grade, id } = resolvedParams;
  const resolvedSearchParams = await searchParams;
  const returnUrl = resolvedSearchParams?.returnUrl as string | undefined;
  const examId = resolvedSearchParams?.examId as string | undefined;

  const cookieStore = await cookies()
  const session = getVerifiedServerSession(cookieStore)
  const gradeRedirect = getStudentGradeRedirect('lectures', grade, session)
  if (gradeRedirect) {
    redirect(gradeRedirect)
  }

  let lecture = null;
  try {
    lecture = await getLectureById(id);
  } catch (error) {
    console.error("Unexpected error fetching lecture:", error);
  }

  if (!lecture) {
    notFound();
  }

  let examples = [];
  try {
    examples = JSON.parse(lecture.examples || '[]');
  } catch {
    examples = [];
  }

  return (
    <div className="max-w-7xl mx-auto w-full px-4 py-8 space-y-8 relative">
      <DynamicWatermark />
      {examId && <LectureAntiCheatTracker examId={examId} />}

      {returnUrl && (
        <div className="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4 p-4 bg-indigo-50/80 border border-indigo-200 rounded-2xl shadow-sm">
          <div className="flex items-center gap-3 text-indigo-950 font-medium">
            <ArrowLeft className="w-5 h-5 text-indigo-600 shrink-0" />
            <span className="text-sm">Bạn đang tham khảo bài giảng này trong quá trình làm bài tập.</span>
          </div>
          <Link
            href={returnUrl}
            className="flex items-center gap-2 px-4 py-2 bg-primary text-white font-bold rounded-xl hover:bg-primary/90 transition-all text-sm shadow-sm active:scale-95 shrink-0"
          >
            <ArrowLeft className="w-4 h-4" />
            Trở về bài tập đang làm
          </Link>
        </div>
      )}

      <LectureHeader 
        title={lecture.title}
        grade={lecture.grade}
        category={lecture.category}
        createdAt={lecture.createdAt}
        id={lecture.id}
        author={lecture.author}
        gg_link={lecture.gg_link}
        practiceIds={lecture.practiceIds}
      />

      {/* Card Giải thích khái niệm / Tóm tắt nội dung ôn tập */}
      <LectureConcept
        basicConcept={lecture.basicConcept}
        isStaff={session?.role === 'teacher' || session?.role === 'admin'}
        grade={lecture.grade}
        topic={lecture.category || lecture.title}
        title={lecture.title}
      />

      {(!lecture.basicConcept && (!examples || examples.length === 0)) && (
        <div className="bg-white rounded-2xl border border-slate-200 p-8 sm:p-12 text-center text-slate-500 shadow-sm flex flex-col items-center justify-center">
          <div className="w-16 h-16 bg-emerald-50 rounded-full flex items-center justify-center mb-4 text-emerald-600">
            <BookOpen className="w-8 h-8" />
          </div>
          <h3 className="text-lg font-bold text-slate-800">Tóm tắt nội dung ôn tập đang được cập nhật</h3>
          <p className="text-sm mt-1 mb-6 text-slate-500 max-w-md">
            Sơ đồ và kiến thức tóm tắt trọng tâm đang được thầy cô hoàn thiện. Bạn có thể bấm vào nút bên dưới để luyện tập và giải đề thi ngay!
          </p>
          <Link 
            href={`/practices/lop/${grade}?lecture=${id}&lectureName=${encodeURIComponent(lecture.title)}${lecture.practiceIds ? `&practiceIds=${encodeURIComponent(lecture.practiceIds)}` : ''}`}
            className="inline-flex items-center gap-2 px-6 py-3 font-bold rounded-xl text-white bg-primary hover:bg-primary/90 shadow-md transition-all hover:-translate-y-0.5"
          >
            <PenTool size={20} />
            Bắt đầu làm bài thi & Đề ôn
          </Link>
        </div>
      )}

      <div className="grid grid-cols-12 gap-8">
        <div className="col-span-12 lg:col-span-8 space-y-8">
          {/* Card Phân tích bài tập mẫu trong layout chia cột */}
          <LectureExamples
            examples={examples}
            isStaff={session?.role === 'teacher' || session?.role === 'admin'}
            grade={lecture.grade}
            topic={lecture.category || lecture.title}
          />
          {/* Nút hành động cuối bài giảng */}
          <div className="pt-2 flex flex-col sm:flex-row gap-4">
            {returnUrl && (
              <Link 
                href={returnUrl}
                className="flex-1 flex items-center justify-center gap-3 px-6 py-4 font-bold rounded-xl transition-all text-lg bg-slate-100 text-slate-700 hover:bg-slate-200 shadow-md hover:shadow-lg hover:-translate-y-1"
              >
                <ArrowLeft size={24} />
                Trở về bài thi
              </Link>
            )}
            <Link 
              href={`/practices/lop/${grade}?lecture=${id}&lectureName=${encodeURIComponent(lecture.title)}${lecture.practiceIds ? `&practiceIds=${encodeURIComponent(lecture.practiceIds)}` : ''}`}
              className="flex-1 flex items-center justify-center gap-3 px-6 py-4 font-bold rounded-xl transition-all text-lg bg-primary text-white hover:bg-primary/90 shadow-md hover:shadow-lg hover:-translate-y-1"
            >
              <PenTool size={24} />
              Làm bài tập & Đề thi
            </Link>
          </div>
        </div>
        <div className="col-span-12 lg:col-span-4 space-y-8">
          <LectureDetailSidebar />
        </div>
      </div>
    </div>
  )
}
