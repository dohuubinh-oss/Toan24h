'use client'

import React, { useState, useEffect, useCallback } from 'react'
import Link from 'next/link'
import { ShortItem } from '@/data/blogData'
import MathText from '@/components/ui/MathText'
import { extractYouTubeVideoId, isImageUrl } from '@/lib/youtubeUtils'
import { 
  BookOpen, Check, Bookmark, ArrowRight,
  Image as ImageIcon, ChevronLeft, ChevronRight 
} from 'lucide-react'

export interface ShortsPlaylistStageProps {
  shorts: ShortItem[]
  postTitle?: string
  authorName?: string
  activeIndex?: number
  onActiveIndexChange?: (index: number) => void
}

export function ShortsPlaylistStage({
  shorts = [],
  postTitle,
  authorName = 'Ban biên tập Toan6789',
  activeIndex,
  onActiveIndexChange,
}: ShortsPlaylistStageProps) {
  const [internalIndex, setInternalIndex] = useState(0)
  const [saved, setSaved] = useState(false)

  const currentIndex = activeIndex ?? internalIndex
  const setCurrentIndex = useCallback(
    (updater: number | ((prev: number) => number)) => {
      const next = typeof updater === 'function' ? updater(currentIndex) : updater
      if (onActiveIndexChange) {
        onActiveIndexChange(next)
      }
      if (activeIndex === undefined) {
        setInternalIndex(next)
      }
    },
    [activeIndex, currentIndex, onActiveIndexChange]
  )

  const total = shorts.length
  const currentShort = shorts[currentIndex] || null

  const handlePrev = useCallback(() => {
    if (total === 0) return
    setCurrentIndex((prev) => (prev - 1 + total) % total)
  }, [total, setCurrentIndex])

  const handleNext = useCallback(() => {
    if (total === 0) return
    setCurrentIndex((prev) => (prev + 1) % total)
  }, [total, setCurrentIndex])

  // Keyboard navigation: ArrowLeft / ArrowRight
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      // Don't trigger if user is typing in an input or textarea
      const target = e.target as HTMLElement
      if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)) {
        return
      }

      if (e.key === 'ArrowLeft') {
        handlePrev()
      } else if (e.key === 'ArrowRight') {
        handleNext()
      }
    }

    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [handlePrev, handleNext])

  if (!shorts || shorts.length === 0 || !currentShort) {
    return (
      <div className="bg-white rounded-3xl border border-slate-200/80 p-10 text-center text-slate-500 shadow-xs">
        <BookOpen className="w-10 h-10 text-slate-300 mx-auto mb-3" />
        <h3 className="font-bold text-slate-700">Chưa có nội dung nào trong playlist</h3>
        <p className="text-xs text-slate-400 mt-1">Playlist này đang được cập nhật các mẹo giải nhanh và hình ảnh công thức.</p>
      </div>
    )
  }

  const isImage = isImageUrl(currentShort.youtubeUrl || currentShort.imageUrl) || (!currentShort.videoId && !!currentShort.youtubeUrl)
  const mediaUrl = currentShort.imageUrl || currentShort.youtubeUrl || ''

  const handleSaveNotebook = () => {
    if (currentShort.notes && typeof navigator !== 'undefined' && navigator.clipboard) {
      const cleanText = currentShort.notes.replace(/<[^>]+>/g, '').trim()
      navigator.clipboard.writeText(cleanText)
    }
    setSaved(true)
    setTimeout(() => setSaved(false), 2000)
  }

  const effectiveVideoId = currentShort.videoId || extractYouTubeVideoId(currentShort.youtubeUrl || '')
  const embedUrl = effectiveVideoId
    ? `https://www.youtube-nocookie.com/embed/${effectiveVideoId}?autoplay=1&rel=0&modestbranding=1`
    : ''

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 lg:gap-6 bg-white p-4 sm:p-5 lg:p-6 rounded-3xl border border-slate-200/80 shadow-sm">
      {/* Left Column: Clean 9:16 Shorts / Image Player (4 cols on lg) */}
      <div className="lg:col-span-4 flex flex-col items-center gap-4">
        <div className="w-full max-w-[320px] aspect-[9/16] bg-slate-950 rounded-2xl overflow-hidden relative shadow-md border border-slate-200/60 flex flex-col justify-between">
            {/* Top brand header overlay */}
            <div className="absolute top-0 inset-x-0 p-3 z-20 bg-gradient-to-b from-black/80 via-black/40 to-transparent flex items-center justify-between pointer-events-none">
              <span className="text-xs font-bold text-white tracking-wider flex items-center gap-1.5">
                {isImage ? (
                  <>
                    <ImageIcon className="w-3.5 h-3.5 text-blue-400" />
                    ẢNH BÀI HỌC
                  </>
                ) : (
                  <>
                    <span className="w-2 h-2 rounded-full bg-red-500 animate-pulse"></span>
                    SHORTS TIP
                  </>
                )}
              </span>
              <span className="text-xs font-semibold text-white/95 bg-white/20 backdrop-blur-md px-2.5 py-0.5 rounded-full">
                {currentIndex + 1} / {total}
              </span>
            </div>

            {/* Media Area: YouTube Embed or Image */}
            <div className="relative w-full h-full flex items-center justify-center bg-slate-950 overflow-hidden">
              {isImage ? (
                <>
                  {/* Blurred backdrop image */}
                  <img
                    src={mediaUrl}
                    alt={currentShort.title}
                    className="absolute inset-0 w-full h-full object-cover blur-xl opacity-35 scale-110 pointer-events-none"
                  />
                  {/* Sharp main image */}
                  <img
                    src={mediaUrl}
                    alt={currentShort.title}
                    className="relative z-10 w-full h-full object-contain drop-shadow-md select-none"
                  />
                </>
              ) : (
                <iframe
                  key={effectiveVideoId || currentIndex}
                  src={embedUrl}
                  title={`YouTube Shorts Player - ${currentShort.title}`}
                  className="w-full h-full object-cover border-0"
                  allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture; web-share"
                  allowFullScreen
                />
              )}
            </div>

            {/* Bottom floating title overlay */}
            <div className="absolute bottom-0 inset-x-0 p-3.5 z-20 bg-gradient-to-t from-black/95 via-black/60 to-transparent pointer-events-none">
              <div className="text-white text-xs sm:text-sm font-bold line-clamp-2 leading-snug drop-shadow-sm">
                {currentShort.title}
              </div>
            </div>
          </div>

          {/* Minimal Prev / Counter / Next Controls */}
          <div className="flex items-center justify-between w-full max-w-[320px] gap-2">
            <button
              type="button"
              onClick={handlePrev}
              disabled={total <= 1}
              className="flex items-center justify-center gap-1.5 px-3.5 py-2.5 rounded-xl bg-white border border-slate-200 text-slate-700 hover:text-primary hover:border-primary/40 text-xs font-bold transition-all shadow-2xs min-h-[44px] disabled:opacity-40 disabled:pointer-events-none cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
              aria-label="Xem video hoặc ảnh trước đó"
            >
              <ChevronLeft className="w-4 h-4" />
              <span>Trước</span>
            </button>

            <span className="text-xs font-bold text-slate-700 bg-slate-50 border border-slate-200/80 px-3.5 py-2 rounded-xl tabular-nums min-h-[44px] inline-flex items-center justify-center">
              {currentIndex + 1} / {total}
            </span>

            <button
              type="button"
              onClick={handleNext}
              disabled={total <= 1}
              className="flex items-center justify-center gap-1.5 px-3.5 py-2.5 rounded-xl bg-primary text-white hover:bg-blue-700 text-xs font-bold transition-all shadow-xs min-h-[44px] disabled:opacity-40 disabled:pointer-events-none cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2"
              aria-label="Xem video hoặc ảnh tiếp theo"
            >
              <span>Tiếp</span>
              <ChevronRight className="w-4 h-4" />
            </button>
          </div>
        </div>

        {/* Right Column: Airy Synchronized Math Notes & Cheatsheet (8 cols on lg) */}
        <div className="lg:col-span-8 flex flex-col justify-between bg-slate-50/50 rounded-2xl p-5 sm:p-8 border border-slate-200/70">
          <div className="space-y-5">
            {/* Header of Notes */}
            <div className="flex flex-wrap items-start justify-between gap-3 pb-4 border-b border-slate-200/70">
              <div className="min-w-0 flex-1">
                <span className="badge-tag">
                  GHI CHÚ BÀI HỌC
                </span>
                <h3 className="text-lg sm:text-2xl font-extrabold text-slate-900 mt-1.5 leading-snug">
                  {currentShort.title}
                </h3>
              </div>

              <button
                type="button"
                onClick={handleSaveNotebook}
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl border border-slate-200 text-slate-700 hover:text-primary hover:border-primary/40 text-xs font-semibold bg-white hover:bg-slate-50 transition-all cursor-pointer min-h-[44px] shadow-2xs shrink-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
              >
                {saved ? (
                  <>
                    <Check className="w-4 h-4 text-emerald-600" />
                    <span className="text-emerald-600 font-bold">Đã lưu sổ tay</span>
                  </>
                ) : (
                  <>
                    <Bookmark className="w-4 h-4 text-slate-500" />
                    <span>Lưu sổ tay</span>
                  </>
                )}
              </button>
            </div>

            {/* Note Content Body */}
            <div className="text-slate-800 text-sm sm:text-[15px] leading-relaxed [&_.step-box_strong]:text-primary [&_.step-box_p]:text-slate-700 [&_code]:bg-white [&_code]:border [&_code]:border-slate-200/80 [&_code]:px-1.5 [&_code]:py-0.5 [&_code]:rounded-md [&_code]:text-primary [&_code]:font-mono">
              <MathText content={currentShort.notes || '<p class="text-slate-400 italic">Chưa có ghi chú cho nội dung này.</p>'} />
            </div>
          </div>

          {/* Action button & minimal footer */}
          <div className="space-y-3 pt-6 mt-6 border-t border-slate-200/70">
            <Link
              href="/practices"
              className="w-full min-h-[44px] rounded-xl bg-primary hover:bg-blue-700 text-white font-bold text-sm transition-all shadow-sm shadow-primary/20 flex items-center justify-center gap-2 cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2"
            >
              <span>Luyện tập 3 câu tương tự</span>
              <ArrowRight className="w-4 h-4" />
            </Link>

            <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500 pt-1">
              <span>Dùng phím <strong>&larr;</strong> / <strong>&rarr;</strong> để chuyển nhanh giữa các phần</span>
              <span className="font-medium text-slate-600">{authorName}</span>
            </div>
          </div>
        </div>
    </div>
  )
}
