import { cookies } from 'next/headers'
import { redirect } from 'next/navigation'
import { getVerifiedServerSession } from '@/lib/serverAuth'
import { resolveSectionRootRedirect } from '@/lib/routeGuard'

export default async function ExamsRedirectPage() {
  const cookieStore = await cookies()
  const session = getVerifiedServerSession(cookieStore)

  const target = resolveSectionRootRedirect('exams', session)
  redirect(target || '/lectures')
}
