import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import crypto from 'node:crypto'
import { verifyAccessToken, getVerifiedServerSession, normalizeGrade } from './serverAuth'

const TEST_SECRET = 'test-jwt-secret-key-for-unit-tests'

function base64UrlEncode(input: string | Buffer): string {
  return Buffer.from(input)
    .toString('base64')
    .replace(/=/g, '')
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
}

function signTestJwt(
  payload: Record<string, any>,
  secret = TEST_SECRET,
  header: Record<string, any> = { alg: 'HS256', typ: 'JWT' }
): string {
  const h = base64UrlEncode(JSON.stringify(header))
  const p = base64UrlEncode(JSON.stringify(payload))
  const sig = base64UrlEncode(crypto.createHmac('sha256', secret).update(`${h}.${p}`).digest())
  return `${h}.${p}.${sig}`
}

describe('serverAuth JWT verification', () => {
  const originalEnv = process.env

  beforeEach(() => {
    process.env = { ...originalEnv, JWT_SECRET: TEST_SECRET, NODE_ENV: 'test' }
  })

  afterEach(() => {
    process.env = originalEnv
    vi.restoreAllMocks()
  })

  it('verifies a valid HS256 access token and extracts normalized claims', () => {
    const token = signTestJwt({
      userId: 'user-123',
      role: 'student',
      grade: 'Lớp 7',
      vipExpiresAt: '2027-05-01T00:00:00Z',
      sessionId: 'sess-1',
      tokenType: 'access',
      exp: Math.floor(Date.now() / 1000) + 3600,
    })

    const session = verifyAccessToken(token)
    expect(session).toEqual({
      userId: 'user-123',
      role: 'student',
      grade: '7',
      vipExpiresAt: '2027-05-01T00:00:00Z',
      sessionId: 'sess-1',
    })
  })

  it('rejects tokens with invalid signature or tampered payload', () => {
    const token = signTestJwt({
      userId: 'user-123',
      role: 'student',
      grade: '6',
      tokenType: 'access',
      exp: Math.floor(Date.now() / 1000) + 3600,
    })

    const parts = token.split('.')
    const tamperedPayload = base64UrlEncode(
      JSON.stringify({
        userId: 'user-123',
        role: 'admin',
        grade: '9',
        tokenType: 'access',
        exp: Math.floor(Date.now() / 1000) + 3600,
      })
    )
    const tampered = `${parts[0]}.${tamperedPayload}.${parts[2]}`

    expect(verifyAccessToken(tampered)).toBeNull()
    expect(verifyAccessToken(signTestJwt({ userId: 'u1', role: 'admin', exp: 9999999999 }, 'wrong-secret'))).toBeNull()
  })

  it('rejects unsigned alg=none tokens, expired tokens, and refresh tokens', () => {
    const algNone = signTestJwt(
      { userId: 'u1', role: 'admin', tokenType: 'access', exp: Math.floor(Date.now() / 1000) + 3600 },
      TEST_SECRET,
      { alg: 'none', typ: 'JWT' }
    )
    expect(verifyAccessToken(algNone)).toBeNull()

    const expired = signTestJwt({
      userId: 'u1',
      role: 'student',
      tokenType: 'access',
      exp: Math.floor(Date.now() / 1000) - 60,
    })
    expect(verifyAccessToken(expired)).toBeNull()

    const refresh = signTestJwt({
      userId: 'u1',
      role: '',
      tokenType: 'refresh',
      exp: Math.floor(Date.now() / 1000) + 3600,
    })
    expect(verifyAccessToken(refresh)).toBeNull()
  })

  it('fails closed in production when JWT_SECRET is missing', () => {
    process.env = { ...originalEnv, NODE_ENV: 'production' }
    delete process.env.JWT_SECRET

    const token = signTestJwt(
      { userId: 'u1', role: 'admin', tokenType: 'access', exp: Math.floor(Date.now() / 1000) + 3600 },
      'toan6789_secure_jwt_secret_key_default'
    )
    expect(verifyAccessToken(token)).toBeNull()
  })

  it('ignores spoofed userRole/userGrade cookies in getVerifiedServerSession', () => {
    const token = signTestJwt({
      userId: 'student-1',
      role: 'student',
      grade: '6',
      tokenType: 'access',
      exp: Math.floor(Date.now() / 1000) + 3600,
    })

    const fakeCookieStore = {
      get: (name: string) => {
        if (name === 'accessToken') return { value: token }
        if (name === 'userRole') return { value: 'admin' }
        if (name === 'userGrade') return { value: '9' }
        return undefined
      },
    }

    const session = getVerifiedServerSession(fakeCookieStore)
    expect(session?.role).toBe('student')
    expect(session?.grade).toBe('6')
  })

  it('normalizes grade formats cleanly', () => {
    expect(normalizeGrade('Lớp 8')).toBe('8')
    expect(normalizeGrade('Khối 9')).toBe('9')
    expect(normalizeGrade('5')).toBe('5')
    expect(normalizeGrade('tot_nghiep')).toBe('tot_nghiep')
    expect(normalizeGrade('invalid')).toBe('')
    expect(normalizeGrade('')).toBe('')
  })
})
