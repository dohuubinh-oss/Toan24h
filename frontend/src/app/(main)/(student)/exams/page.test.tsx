import { describe, it, expect, vi, beforeEach } from 'vitest'
import crypto from 'node:crypto'
import ExamsRedirectPage from './page'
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

describe('ExamsRedirectPage (/exams)', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('redirects to /login when no valid verified session exists even if userGrade cookie is set', async () => {
    vi.mocked(cookies).mockResolvedValueOnce({
      get: vi.fn((key: string) => {
        if (key === 'userGrade') return { value: '9' }
        return undefined
      }),
    } as any)

    await ExamsRedirectPage()
    expect(navigation.redirect).toHaveBeenCalledWith('/login')
  })

  it('redirects student without grade to /lectures', async () => {
    const token = signTestJwt({
      userId: 'stu-nograde',
      role: 'student',
      grade: '',
      tokenType: 'access',
      exp: Math.floor(Date.now() / 1000) + 3600,
    })

    vi.mocked(cookies).mockResolvedValueOnce({
      get: vi.fn((key: string) => (key === 'accessToken' ? { value: token } : undefined)),
    } as any)

    await ExamsRedirectPage()
    expect(navigation.redirect).toHaveBeenCalledWith('/lectures')
  })

  it('redirects to /exams/lop/${grade} based on verified JWT grade', async () => {
    const token = signTestJwt({
      userId: 'stu-9',
      role: 'student',
      grade: '9',
      tokenType: 'access',
      exp: Math.floor(Date.now() / 1000) + 3600,
    })

    vi.mocked(cookies).mockResolvedValueOnce({
      get: vi.fn((key: string) => {
        if (key === 'accessToken') return { value: token }
        if (key === 'userGrade') return { value: '6' }
        return undefined
      }),
    } as any)

    await ExamsRedirectPage()
    expect(navigation.redirect).toHaveBeenCalledWith('/exams/lop/9')
  })
})
