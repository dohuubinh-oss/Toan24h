import crypto from 'node:crypto'

export type StudyGrade = '5' | '6' | '7' | '8' | '9'

export interface VerifiedSession {
  userId: string
  role: string
  grade: string
  vipExpiresAt: string
  sessionId?: string
}

export interface CookieStoreLike {
  get(name: string): { value: string } | undefined
}

const VALID_STUDY_GRADES = new Set<string>(['5', '6', '7', '8', '9'])
const DEV_DEFAULT_JWT_SECRET = 'toan6789_secure_jwt_secret_key_default'

export function getJwtSecret(): string {
  const envSecret = process.env.JWT_SECRET?.trim()
  if (envSecret) {
    return envSecret
  }
  if (process.env.NODE_ENV !== 'production') {
    return DEV_DEFAULT_JWT_SECRET
  }
  return ''
}

export function isValidStudyGrade(grade: string | undefined | null): grade is StudyGrade {
  return !!grade && VALID_STUDY_GRADES.has(grade)
}

export function normalizeGrade(raw: string | undefined | null): string {
  if (!raw) return ''
  const cleaned = raw
    .trim()
    .toLowerCase()
    .replace(/^(lớp|lop|khối|khoi)\s+/i, '')
    .trim()

  if (VALID_STUDY_GRADES.has(cleaned)) {
    return cleaned
  }
  if (cleaned === 'tot_nghiep' || cleaned === 'chuyen') {
    return cleaned
  }
  return ''
}

function decodeBase64Url(segment: string): string | null {
  try {
    const padded = segment.replace(/-/g, '+').replace(/_/g, '/')
    const mod = padded.length % 4
    const base64 = mod === 0 ? padded : padded + '='.repeat(4 - mod)
    return Buffer.from(base64, 'base64').toString('utf8')
  } catch {
    return null
  }
}

function encodeBase64Url(buf: Buffer): string {
  return buf.toString('base64').replace(/=/g, '').replace(/\+/g, '-').replace(/\//g, '_')
}

/**
 * Verifies a backend-issued HS256 JWT access token in constant time.
 * Never trusts client-writable cookies such as userRole, userGrade, or userExpiresAt.
 */
export function verifyAccessToken(
  token: string | undefined | null,
  secretOverride?: string
): VerifiedSession | null {
  if (!token || typeof token !== 'string') {
    return null
  }

  const secret = secretOverride !== undefined ? secretOverride : getJwtSecret()
  if (!secret) {
    return null
  }

  const parts = token.split('.')
  if (parts.length !== 3) {
    return null
  }

  const [encodedHeader, encodedPayload, encodedSignature] = parts
  if (!encodedHeader || !encodedPayload || !encodedSignature) {
    return null
  }

  const headerJson = decodeBase64Url(encodedHeader)
  if (!headerJson) {
    return null
  }

  let header: { alg?: string; typ?: string }
  try {
    header = JSON.parse(headerJson)
  } catch {
    return null
  }

  if (header.alg !== 'HS256') {
    return null
  }

  const expectedSig = encodeBase64Url(
    crypto.createHmac('sha256', secret).update(`${encodedHeader}.${encodedPayload}`).digest()
  )

  const sigBuf = Buffer.from(encodedSignature, 'utf8')
  const expectedBuf = Buffer.from(expectedSig, 'utf8')
  if (sigBuf.length !== expectedBuf.length || !crypto.timingSafeEqual(sigBuf, expectedBuf)) {
    return null
  }

  const payloadJson = decodeBase64Url(encodedPayload)
  if (!payloadJson) {
    return null
  }

  let payload: {
    userId?: string
    sub?: string
    role?: string
    grade?: string
    vipExpiresAt?: string
    sessionId?: string
    tokenType?: string
    exp?: number
  }
  try {
    payload = JSON.parse(payloadJson)
  } catch {
    return null
  }

  if (typeof payload.exp !== 'number' || !Number.isFinite(payload.exp) || payload.exp * 1000 <= Date.now()) {
    return null
  }

  if (payload.tokenType && payload.tokenType !== 'access') {
    return null
  }

  const userId = payload.userId || payload.sub
  if (!userId || typeof userId !== 'string') {
    return null
  }

  const session: VerifiedSession = {
    userId,
    role: typeof payload.role === 'string' ? payload.role : '',
    grade: normalizeGrade(payload.grade),
    vipExpiresAt: typeof payload.vipExpiresAt === 'string' ? payload.vipExpiresAt : '',
  }

  if (typeof payload.sessionId === 'string' && payload.sessionId) {
    session.sessionId = payload.sessionId
  }

  return session
}

export function getVerifiedServerSession(cookieStore: CookieStoreLike): VerifiedSession | null {
  const token = cookieStore.get('accessToken')?.value
  return verifyAccessToken(token)
}
