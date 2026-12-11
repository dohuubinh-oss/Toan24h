import { NextResponse } from 'next/server'
import type { NextRequest } from 'next/server'
import { verifyAccessToken } from '@/lib/serverAuth'
import { evaluateRouteAccess } from '@/lib/routeGuard'

const AUTH_COOKIE_NAMES = ['accessToken', 'refreshToken', 'userRole', 'userGrade', 'userExpiresAt']

export function proxy(request: NextRequest) {
  const path = request.nextUrl.pathname
  const token = request.cookies.get('accessToken')?.value

  const session = verifyAccessToken(token)
  const decision = evaluateRouteAccess(path, session)

  if (decision.action === 'redirect') {
    const response = NextResponse.redirect(new URL(decision.location, request.url))
    if (decision.clearAuthCookies) {
      for (const name of AUTH_COOKIE_NAMES) {
        response.cookies.delete(name)
      }
    }
    return response
  }

  return NextResponse.next()
}

// Cấu hình matcher để middleware kiểm tra trên các route học tập & quản lý
export const config = {
  matcher: [
    '/lectures/:path*',
    '/practices/:path*',
    '/dashboard/:path*',
    '/profile/:path*',
    '/exam/:path*',
    '/exams/:path*',
    '/student/:path*',
  ],
}
