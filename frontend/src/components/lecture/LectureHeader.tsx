'use client'
import React, { useState, useEffect } from 'react'
import { ChevronRight, Calendar, Bookmark, Tags, PenTool, Edit3, ExternalLink } from 'lucide-react'
import Link from 'next/link'
import { toggleBookmark as toggleBookmarkApi, getBookmarkedLectures } from '@/lib/bookmarkApi'
import { toast } from '@/components/ui/ToastProvider'

export interface LectureAuthor {
  id?: string;
  fullName?: string;
  telegramAvt?: string;
  role?: string;
}

interface LectureHeaderProps {
  initialBookmarked?: boolean;
  title: string;
  grade: string;
  category: string;
  createdAt: string;
  id?: string;
  author?: LectureAuthor;
  gg_link?: string;
  practiceIds?: string;
}

export default function LectureHeader({ initialBookmarked = false, title, grade, category, createdAt, id, author, gg_link, practiceIds }: LectureHeaderProps) {
  const [isBookmarked, setIsBookmarked] = useState(initialBookmarked);
  const [isLoading, setIsLoading] = useState(false);
  const [isTeacherOrAdmin, setIsTeacherOrAdmin] = useState(false);

  useEffect(() => {
    if (typeof window !== 'undefined') {
      const match = document.cookie.match(/(?:^|; )userRole=([^;]*)/);
      const role = match ? decodeURIComponent(match[1]) : '';
      let isStaff = role === 'admin' || role === 'teacher';
      if (!isStaff) {
        try {
          const userStr = localStorage.getItem('user');
          if (userStr) {
            const user = JSON.parse(userStr);
            isStaff = user.role === 'admin' || user.role === 'teacher';
          }
        } catch {
          // ignore
        }
      }
      setIsTeacherOrAdmin(isStaff);
    }
  }, []);

  useEffect(() => {
    if (id && typeof window !== 'undefined' && document.cookie.includes('userRole=')) {
      getBookmarkedLectures().then(bookmarks => {
        const found = bookmarks.some((b: any) => b.lectureId === id)
        setIsBookmarked(found)
      }).catch(err => console.error("Failed to fetch bookmarks:", err))
    }
  }, [id])

  const toggleBookmark = async () => {
    if (!id) return;
    if (typeof window !== 'undefined' && !document.cookie.includes('userRole=')) {
      toast.error("Vui lòng đăng nhập để lưu bài viết.")
      return;
    }
    
    setIsLoading(true);
    try {
      const res = await toggleBookmarkApi(id);
      if (res.is_bookmarked) {
        setIsBookmarked(true);
      } else {
        setIsBookmarked(false);
      }
    } catch (error) {
      console.error("Failed to toggle bookmark", error);
      toast.error("Có lỗi xảy ra, vui lòng thử lại sau.");
    } finally {
      setIsLoading(false);
    }
  };

  const authorName = author?.fullName?.trim() ? author.fullName : 'Nhóm Toan6789'
  const authorAvt = author?.telegramAvt || (author?.fullName ? `https://api.dicebear.com/7.x/avataaars/svg?seed=${encodeURIComponent(author.fullName)}` : null)

  return (
    <div className="space-y-8">
      {/* Breadcrumbs */}
      <nav className="flex items-center gap-2 text-sm text-slate-500 min-w-0">
        <Link className="hover:text-primary transition-colors shrink-0" href="/dashboard">Trang chủ</Link>
        <ChevronRight size={16} className="shrink-0" />
        <Link className="hover:text-primary transition-colors shrink-0" href={`/lectures/lop/${grade}`}>Toán Lớp {grade}</Link>
        <ChevronRight size={16} className="shrink-0" />
        <span className="text-ink font-medium truncate">{title}</span>
      </nav>

      {/* Article Header */}
      <div className="space-y-4">
        <h1 className="text-3xl md:text-4xl font-extrabold text-ink leading-tight">
          {title}
        </h1>
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex flex-wrap items-center gap-4 text-sm text-slate-500">
            <div className="flex items-center gap-2">
              {authorAvt ? (
                <img
                  src={authorAvt}
                  alt={authorName}
                  className="size-6 rounded-full object-cover border border-slate-200"
                />
              ) : (
                <div className="size-6 rounded-full bg-blue-600 text-white flex items-center justify-center text-[10px] font-bold">
                  T
                </div>
              )}
              <span className="font-semibold text-slate-700">{authorName}</span>
            </div>
            <span>•</span>
            <div className="flex items-center gap-1">
              <Calendar size={16} />
              <span>{new Date(createdAt).toLocaleDateString('vi-VN')}</span>
            </div>
            <span>•</span>
            <div className="flex items-center gap-1 text-primary bg-primary/10 px-2 py-0.5 rounded-full font-medium">
              <Tags size={16} />
              <span>{category} - Khối {grade}</span>
            </div>
          </div>
          <div className="flex items-center gap-2">
            {id && (
              <Link 
                href={`/practices/lop/${grade}?lecture=${id}&lectureName=${encodeURIComponent(title)}${practiceIds ? `&practiceIds=${encodeURIComponent(practiceIds)}` : ''}`}
                className="flex items-center justify-center gap-2 px-4 py-2 min-h-[44px] font-bold rounded-lg transition-all border text-sm bg-primary text-white hover:bg-primary/90 border-transparent shadow-sm"
              >
                <PenTool size={18} />
                Bài thực hành
              </Link>
            )}
            {id && isTeacherOrAdmin && (
              <Link 
                href={`/dashboard/lectures/create?editId=${id}`}
                className="flex items-center justify-center gap-2 px-4 py-2 min-h-[44px] font-bold rounded-lg transition-all border text-sm bg-slate-800 text-white hover:bg-slate-700 border-transparent shadow-sm"
              >
                <Edit3 size={18} />
                Sửa bài giảng
              </Link>
            )}
            {isTeacherOrAdmin && gg_link && (gg_link.startsWith('http://') || gg_link.startsWith('https://')) && (
              <a
                href={gg_link}
                target="_blank"
                rel="noopener noreferrer"
                title="Mở tài liệu Google Drive"
                className="flex items-center justify-center gap-2 px-4 py-2 min-h-[44px] font-bold rounded-lg transition-all border text-sm bg-blue-50 text-blue-600 hover:bg-blue-100 border-blue-200 shadow-sm"
              >
                <ExternalLink size={18} />
                <span>Mở Drive</span>
              </a>
            )}
            <button 
              onClick={toggleBookmark}
              disabled={isLoading}
              className={`flex items-center justify-center gap-2 px-4 py-2 min-h-[44px] font-bold rounded-lg transition-all border text-sm ${
                isBookmarked 
                  ? 'bg-amber-50 text-amber-600 border-amber-200 hover:bg-amber-100' 
                  : 'bg-slate-100 text-ink border-slate-200 hover:bg-slate-200'
              } ${isLoading ? 'opacity-50 cursor-not-allowed' : ''}`}
            >
              <Bookmark 
                size={18} 
                className={isBookmarked ? 'fill-amber-500 text-amber-500' : ''} 
              />
              {isBookmarked ? 'Đã lưu' : 'Lưu bài viết'}
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}
