import { describe, it, expect } from 'vitest'
import { evaluateRouteAccess } from './routeGuard'
import type { VerifiedSession } from './serverAuth'

const futureVip = new Date(Date.now() + 86400_000).toISOString()
const pastVip = new Date(Date.now() - 86400_000).toISOString()

const student6: VerifiedSession = {
  userId: 'stu-6',
  role: 'student',
  grade: '6',
  vipExpiresAt: futureVip,
}

const teacher: VerifiedSession = {
  userId: 'tch-1',
  role: 'teacher',
  grade: '',
  vipExpiresAt: pastVip,
}

const admin: VerifiedSession = {
  userId: 'adm-1',
  role: 'admin',
  grade: '',
  vipExpiresAt: pastVip,
}

describe('evaluateRouteAccess', () => {
  it('redirects unauthenticated or invalid session to /login and clears cookies', () => {
    expect(evaluateRouteAccess('/lectures/lop/6', null)).toEqual({
      action: 'redirect',
      location: '/login',
      clearAuthCookies: true,
    })
  })

  it('redirects expired student to /upgrade except on /upgrade itself', () => {
    const prev = process.env.NEXT_PUBLIC_ENABLE_VIP
    process.env.NEXT_PUBLIC_ENABLE_VIP = 'true'
    try {
      const expiredStudent: VerifiedSession = { ...student6, vipExpiresAt: pastVip }
      expect(evaluateRouteAccess('/exams/lop/6', expiredStudent)).toEqual({
        action: 'redirect',
        location: '/upgrade',
      })
      expect(evaluateRouteAccess('/upgrade', expiredStudent)).toEqual({ action: 'allow' })
    } finally {
      process.env.NEXT_PUBLIC_ENABLE_VIP = prev
    }
  })

  it('does not block teacher or admin by vipExpiresAt', () => {
    expect(evaluateRouteAccess('/dashboard/exams', teacher)).toEqual({ action: 'allow' })
    expect(evaluateRouteAccess('/dashboard/users', admin)).toEqual({ action: 'allow' })
  })

  it('enforces role guards on /dashboard routes', () => {
    expect(evaluateRouteAccess('/dashboard/users', teacher)).toEqual({
      action: 'redirect',
      location: '/dashboard/questions',
    })
    expect(evaluateRouteAccess('/dashboard/users', student6)).toEqual({
      action: 'redirect',
      location: '/lectures/lop/6',
    })
    expect(evaluateRouteAccess('/dashboard/exams', student6)).toEqual({
      action: 'redirect',
      location: '/lectures/lop/6',
    })
    expect(evaluateRouteAccess('/dashboard', { ...student6, grade: '' })).toEqual({
      action: 'redirect',
      location: '/student',
    })
  })

  it('redirects staff from /lectures, /practices, and /exams roots to dashboard', () => {
    expect(evaluateRouteAccess('/lectures', teacher)).toEqual({
      action: 'redirect',
      location: '/dashboard/lectures',
    })
    expect(evaluateRouteAccess('/exams', admin)).toEqual({
      action: 'redirect',
      location: '/dashboard/exams',
    })
    expect(evaluateRouteAccess('/practices', teacher)).toEqual({
      action: 'redirect',
      location: '/dashboard/exams',
    })
    expect(evaluateRouteAccess('/exams/lop/9', teacher)).toEqual({ action: 'allow' })
  })

  it('enforces grade guard uniformly for student across /lectures, /practices, and /exams', () => {
    // Section roots redirect to student's grade
    expect(evaluateRouteAccess('/lectures', student6)).toEqual({
      action: 'redirect',
      location: '/lectures/lop/6',
    })
    expect(evaluateRouteAccess('/practices', student6)).toEqual({
      action: 'redirect',
      location: '/practices/lop/6',
    })
    expect(evaluateRouteAccess('/exams', student6)).toEqual({
      action: 'redirect',
      location: '/exams/lop/6',
    })

    // Matching grade routes are allowed (including nested detail routes)
    expect(evaluateRouteAccess('/lectures/lop/6', student6)).toEqual({ action: 'allow' })
    expect(evaluateRouteAccess('/lectures/lop/6/lec-abc', student6)).toEqual({ action: 'allow' })
    expect(evaluateRouteAccess('/practices/lop/6', student6)).toEqual({ action: 'allow' })
    expect(evaluateRouteAccess('/exams/lop/6', student6)).toEqual({ action: 'allow' })

    // Accessing other grades or malformed grade slugs redirects straight to student's grade
    expect(evaluateRouteAccess('/lectures/lop/9', student6)).toEqual({
      action: 'redirect',
      location: '/lectures/lop/6',
    })
    expect(evaluateRouteAccess('/lectures/lop/9/lec-abc', student6)).toEqual({
      action: 'redirect',
      location: '/lectures/lop/6',
    })
    expect(evaluateRouteAccess('/practices/lop/5', student6)).toEqual({
      action: 'redirect',
      location: '/practices/lop/6',
    })
    expect(evaluateRouteAccess('/exams/lop/9', student6)).toEqual({
      action: 'redirect',
      location: '/exams/lop/6',
    })
    expect(evaluateRouteAccess('/exams/lop/abc', student6)).toEqual({
      action: 'redirect',
      location: '/exams/lop/6',
    })
  })

  it('routes student without grade to /lectures for grade selection modal', () => {
    const noGradeStudent: VerifiedSession = { ...student6, grade: '' }
    expect(evaluateRouteAccess('/lectures', noGradeStudent)).toEqual({ action: 'allow' })
    expect(evaluateRouteAccess('/practices', noGradeStudent)).toEqual({
      action: 'redirect',
      location: '/lectures',
    })
    expect(evaluateRouteAccess('/exams', noGradeStudent)).toEqual({
      action: 'redirect',
      location: '/lectures',
    })
    expect(evaluateRouteAccess('/exams/lop/6', noGradeStudent)).toEqual({
      action: 'redirect',
      location: '/lectures',
    })
  })

  it('redirects graduated student (tot_nghiep) safely to /student', () => {
    const gradStudent: VerifiedSession = { ...student6, grade: 'tot_nghiep' }
    expect(evaluateRouteAccess('/exams/lop/9', gradStudent)).toEqual({
      action: 'redirect',
      location: '/student',
    })
    expect(evaluateRouteAccess('/student', gradStudent)).toEqual({ action: 'allow' })
  })
})
