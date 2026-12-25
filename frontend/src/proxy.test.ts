import { describe, it, expect, beforeEach, afterEach } from 'vitest'
import { NextRequest } from 'next/server'
import crypto from 'node:crypto'
import { proxy } from './proxy'

const TEST_SECRET = 'test-proxy-jwt-secret'

function signJwt(payload: Record<string, any>): string {
  const enc = (v: unknown) =>
    Buffer.from(JSON.stringify(v)).toString('base64').replace(/=/g, '').replace(/\+/g, '-').replace(/\//g, '_')
  const h = enc({ alg: 'HS256', typ: 'JWT' })
  const p = enc(payload)
  const sig = Buffer.from(crypto.createHmac('sha256', TEST_SECRET).update(`${h}.${p}`).digest())
    .toString('base64')
    .replace(/=/g, '')
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
  return `${h}.${p}.${sig}`
}

function makeRequest(pathname: string, cookiesMap: Record<string, string>): NextRequest {
  const cookieHeader = Object.entries(cookiesMap)
    .map(([k, v]) => `${k}=${v}`)
    .join('; ')
  return new NextRequest(`http://localhost:3000${pathname}`, {
    headers: cookieHeader ? { cookie: cookieHeader } : {},
  })
}

describe('proxy middleware security & grade guard', () => {
  const origEnv = process.env

  beforeEach(() => {
    process.env = { ...origEnv, JWT_SECRET: TEST_SECRET, NODE_ENV: 'test' }
  })

  afterEach(() => {
    process.env = origEnv
  })

  it('ignores spoofed userRole/userGrade/userExpiresAt cookies and enforces verified JWT claims', () => {
    const studentToken = signJwt({
      userId: 'stu-6',
      role: 'student',
      grade: '6',
      vipExpiresAt: new Date(Date.now() + 86400_000).toISOString(),
      tokenType: 'access',
      exp: Math.floor(Date.now() / 1000) + 3600,
    })

    // Attempt 1: Spoof userRole=admin to reach /dashboard/users
    const reqAdminSpoof = makeRequest('/dashboard/users', {
      accessToken: studentToken,
      userRole: 'admin',
      userGrade: '9',
    })
    const res1 = proxy(reqAdminSpoof)
    expect(res1.status).toBe(307)
    expect(res1.headers.get('location')).toBe('http://localhost:3000/lectures/lop/6')

    // Attempt 2: Spoof userGrade=9 to reach /exams/lop/9
    const reqExamSpoof = makeRequest('/exams/lop/9', {
      accessToken: studentToken,
      userRole: 'student',
      userGrade: '9',
    })
    const res2 = proxy(reqExamSpoof)
    expect(res2.status).toBe(307)
    expect(res2.headers.get('location')).toBe('http://localhost:3000/exams/lop/6')
  })

  it('redirects to /login and clears cookies when accessToken signature is forged', () => {
    const req = makeRequest('/dashboard/users', {
      accessToken: 'forged.jwt.token',
      userRole: 'admin',
    })
    const res = proxy(req)
    expect(res.status).toBe(307)
    expect(res.headers.get('location')).toBe('http://localhost:3000/login')
    const setCookies = res.headers.get('set-cookie') || ''
    expect(setCookies).toContain('accessToken=')
    expect(setCookies).toContain('userRole=')
  })

  it('redirects to /upgrade when vipExpiresAt in JWT is expired even if userExpiresAt cookie is spoofed', () => {
    const prev = process.env.NEXT_PUBLIC_ENABLE_VIP
    process.env.NEXT_PUBLIC_ENABLE_VIP = 'true'
    try {
      const expiredToken = signJwt({
        userId: 'stu-6',
        role: 'student',
        grade: '6',
        vipExpiresAt: new Date(Date.now() - 86400_000).toISOString(),
        tokenType: 'access',
        exp: Math.floor(Date.now() / 1000) + 3600,
      })

      const req = makeRequest('/exams/lop/6', {
        accessToken: expiredToken,
        userRole: 'student',
        userGrade: '6',
        userExpiresAt: new Date(Date.now() + 86400_000).toISOString(),
      })
      const res = proxy(req)
      expect(res.status).toBe(307)
      expect(res.headers.get('location')).toBe('http://localhost:3000/upgrade')
    } finally {
      process.env.NEXT_PUBLIC_ENABLE_VIP = prev
    }
  })
})
