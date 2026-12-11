import React from 'react'
import type { Metadata } from 'next'
import { cookies } from 'next/headers'
import { redirect } from 'next/navigation'
import Sidebar, { SidebarRole } from '@/components/layout/Sidebar'
import { TeacherFilterManager } from '@/components/filters/TeacherFilterManager'
import { getVerifiedServerSession } from '@/lib/serverAuth'
import { getStudentHomePath } from '@/lib/routeGuard'

export const metadata: Metadata = {
  title: 'Quản trị hệ thống',
  robots: {
    index: false,
    follow: false,
  },
}

export default async function DashboardTeacherLayout({
  children,
}: {
  children: React.ReactNode
}) {
  const cookieStore = await cookies()
  const session = getVerifiedServerSession(cookieStore)
  if (!session) {
    redirect('/login')
  }
  if (session.role !== 'admin' && session.role !== 'teacher') {
    redirect(getStudentHomePath(session.grade))
  }
  const role: SidebarRole = session.role === 'admin' ? 'admin' : 'teacher'

  return (
    <div className="flex flex-1 max-w-7xl mx-auto w-full gap-4">
      <Sidebar role={role} filterNode={<TeacherFilterManager />} />
      <main className="flex-1 bg-slate-50 py-4 pr-4 min-w-0">
        {children}
      </main>
    </div>
  )
}
