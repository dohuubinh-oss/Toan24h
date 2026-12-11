import React from 'react'
import Sidebar from '@/components/layout/Sidebar'
import { cookies } from 'next/headers'
import GradeSelectionModal from '@/components/auth/GradeSelectionModal'
import PromotionRewardModal from '@/components/student/PromotionRewardModal'
import { StudentLectureFilterProvider } from '@/contexts/StudentLectureFilterContext'
import { StudentExamFilterProvider } from '@/contexts/StudentExamFilterContext'
import StudentFilterManager from '@/components/student/StudentFilterManager'
import StudentBottomNav from '@/components/layout/StudentBottomNav'
import { getVerifiedServerSession, isValidStudyGrade } from '@/lib/serverAuth'

export default async function DashboardStudentLayout({
  children,
}: {
  children: React.ReactNode
}) {
  const cookieStore = await cookies()
  const session = getVerifiedServerSession(cookieStore)

  const isStudent = session?.role === 'student'
  const hasGrade = isValidStudyGrade(session?.grade) || session?.grade === 'tot_nghiep'
  const showModal = isStudent && !hasGrade

  return (
    <StudentLectureFilterProvider>
      <StudentExamFilterProvider>
        <div className="flex flex-1 max-w-7xl mx-auto w-full gap-4">
          <Sidebar role="student" filterNode={<StudentFilterManager />} />
          <main className="flex-1 bg-slate-50 p-4 md:py-4 md:pr-4 md:pl-0 pb-20 md:pb-4 min-w-0">
            {children}
          </main>
          {showModal && <GradeSelectionModal show={true} />}
          <PromotionRewardModal />
          <StudentBottomNav />
        </div>
      </StudentExamFilterProvider>
    </StudentLectureFilterProvider>
  )
}
