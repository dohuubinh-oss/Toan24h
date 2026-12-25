import { isValidStudyGrade, type VerifiedSession } from './serverAuth'
import { isVipEnabled } from './featureFlags'

export type GuardDecision =
  | { action: 'allow' }
  | { action: 'redirect'; location: string; clearAuthCookies?: boolean }

export type GradeSection = 'lectures' | 'practices' | 'exams'

const GRADE_SECTIONS: readonly GradeSection[] = ['lectures', 'practices', 'exams']

const STAFF_SECTION_HOME: Record<GradeSection, string> = {
  lectures: '/dashboard/lectures',
  practices: '/dashboard/exams',
  exams: '/dashboard/exams',
}

function isVipExpired(session: VerifiedSession, nowMs: number): boolean {
  if (session.role === 'admin' || session.role === 'teacher') {
    return false
  }
  if (!session.vipExpiresAt) {
    return false
  }
  const expiresMs = new Date(session.vipExpiresAt).getTime()
  return !Number.isNaN(expiresMs) && expiresMs < nowMs
}

export function getStudentHomePath(grade: string): string {
  return isValidStudyGrade(grade) ? `/lectures/lop/${grade}` : '/student'
}

export function resolveSectionRootRedirect(section: GradeSection, session: VerifiedSession | null): string | null {
  if (!session) {
    return '/login'
  }
  if (session.role === 'admin' || session.role === 'teacher') {
    return STAFF_SECTION_HOME[section]
  }
  if (session.role === 'student') {
    if (session.grade === 'tot_nghiep') {
      return '/student'
    }
    if (isValidStudyGrade(session.grade)) {
      return `/${section}/lop/${session.grade}`
    }
    return section === 'lectures' ? null : '/lectures'
  }
  return null
}

export function getStudentGradeRedirect(
  section: GradeSection,
  urlGrade: string | undefined,
  session: VerifiedSession | null
): string | null {
  if (!session || session.role !== 'student') {
    return null
  }
  if (session.grade === 'tot_nghiep') {
    return '/student'
  }
  if (!isValidStudyGrade(session.grade)) {
    return '/lectures'
  }
  if (urlGrade !== session.grade) {
    return `/${section}/lop/${session.grade}`
  }
  return null
}

/**
 * Evaluates route access & grade/role redirections using strictly verified JWT session claims.
 */
export function evaluateRouteAccess(
  pathname: string,
  session: VerifiedSession | null,
  nowMs: number = Date.now()
): GuardDecision {
  if (!session) {
    return { action: 'redirect', location: '/login', clearAuthCookies: true }
  }

  if (isVipEnabled() && isVipExpired(session, nowMs)) {
    if (
      pathname !== '/' &&
      pathname !== '/upgrade' &&
      !pathname.startsWith('/login') &&
      !pathname.startsWith('/register')
    ) {
      return { action: 'redirect', location: '/upgrade' }
    }
  }

  if (pathname.startsWith('/dashboard/users') && session.role !== 'admin') {
    if (session.role === 'teacher') {
      return { action: 'redirect', location: '/dashboard/questions' }
    }
    return { action: 'redirect', location: getStudentHomePath(session.grade) }
  }

  const isStaff = session.role === 'admin' || session.role === 'teacher'
  if (isStaff) {
    for (const section of GRADE_SECTIONS) {
      if (pathname === `/${section}`) {
        return { action: 'redirect', location: STAFF_SECTION_HOME[section] }
      }
    }
    return { action: 'allow' }
  }

  if (session.role === 'student') {
    if (pathname.startsWith('/dashboard')) {
      return { action: 'redirect', location: getStudentHomePath(session.grade) }
    }

    for (const section of GRADE_SECTIONS) {
      if (pathname === `/${section}`) {
        const target = resolveSectionRootRedirect(section, session)
        return target ? { action: 'redirect', location: target } : { action: 'allow' }
      }

      const gradePrefix = `/${section}/lop/`
      if (pathname.startsWith(gradePrefix)) {
        const target = getStudentGradeRedirect(section, pathname.split('/')[3], session)
        if (target) {
          return { action: 'redirect', location: target }
        }
      }
    }
  }

  return { action: 'allow' }
}
