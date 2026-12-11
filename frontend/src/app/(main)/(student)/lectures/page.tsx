import { redirect } from 'next/navigation';
import { cookies } from 'next/headers';
import { getVerifiedServerSession } from '@/lib/serverAuth';
import { resolveSectionRootRedirect } from '@/lib/routeGuard';

export default async function LecturesRedirectPage() {
  const cookieStore = await cookies();
  const session = getVerifiedServerSession(cookieStore);

  const target = resolveSectionRootRedirect('lectures', session);
  if (target) {
    redirect(target);
  }

  // Nếu chưa có lớp, không redirect.
  // Modal chọn lớp từ layout.tsx sẽ hiện lên che toàn bộ trang.
  return (
    <div className="flex h-full items-center justify-center min-h-[500px]">
      {/* Giao diện trống trong lúc Modal đang bật */}
    </div>
  );
}
