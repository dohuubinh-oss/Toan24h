import { describe, it, expect, vi, beforeEach } from 'vitest'
import crypto from 'node:crypto'
import PracticesRedirectPage from './page'
import * as navigation from 'next/navigation'
import { cookies } from 'next/headers'

vi.mock('next/headers', () => ({
  cookies: vi.fn(),
}))

vi.mock('next/navigation', () => ({
  redirect: vi.fn(),
}))

function signTestJwt(payload: Record<string, any>): string {
  const secret = process.env.JWT_SECRET || 'toan6789_secure_jwt_secret_key_default'
  const enc = (v: unknown) =>
    Buffer.from(JSON.stringify(v)).toString('base64').replace(/=/g, '').replace(/\+/g, '-').replace(/\//g, '_')
  const h = enc({ alg: 'HS256', typ: 'JWT' })
  const p = enc(payload)
  const sig = Buffer.from(crypto.createHmac('sha256', secret).update(`${h}.${p}`).digest())
    .toString('base64')
    .replace(/=/g, '')
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
  return `${h}.${p}.${sig}`
}

describe('PracticesRedirectPage (/practices)', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('redirects student to verified JWT grade instead of hardcoded grade 5', async () => {
    const token = signTestJwt({
      userId: 'stu-8',
      role: 'student',
      grade: '8',
      tokenType: 'access',
      exp: Math.floor(Date.now() / 1000) + 3600,
    })

    vi.mocked(cookies).mockResolvedValueOnce({
      get: vi.fn((key: string) => {
        if (key === 'accessToken') return { value: token }
        if (key === 'userGrade') return { value: '5' } // spoofed/stale cookie ignored
        return undefined
      }),
    } as any)

    await PracticesRedirectPage()
    expect(navigation.redirect).toHaveBeenCalledWith('/practices/lop/8')
  })

  it('redirects student without grade to /lectures instead of hardcoded grade 5', async () => {
    const token = signTestJwt({
      userId: 'stu-no-grade',
      role: 'student',
      grade: '',
      tokenType: 'access',
      exp: Math.floor(Date.now() / 1000) + 3600,
    })

    vi.mocked(cookies).mockResolvedValueOnce({
      get: vi.fn((key: string) => (key === 'accessToken' ? { value: token } : undefined)),
    } as any)

    await PracticesRedirectPage()
    expect(navigation.redirect).toHaveBeenCalledWith('/lectures')
  })

  it('redirects staff (teacher/admin) to /dashboard/exams', async () => {
    const token = signTestJwt({
      userId: 'tch-1',
      role: 'teacher',
      grade: '',
      tokenType: 'access',
      exp: Math.floor(Date.now() / 1000) + 3600,
    })

    vi.mocked(cookies).mockResolvedValueOnce({
      get: vi.fn((key: string) => (key === 'accessToken' ? { value: token } : undefined)),
    } as any)

    await PracticesRedirectPage()
    expect(navigation.redirect).toHaveBeenCalledWith('/dashboard/exams')
  })
})
