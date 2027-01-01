'use client'

import React, { useState, useEffect, useCallback } from 'react'
import Link from 'next/link'
import { ShortItem } from '@/data/blogData'
import MathText from '@/components/ui/MathText'
import { extractYouTubeVideoId, isImageUrl } from '@/lib/youtubeUtils'
import { 
  BookOpen, Check, Bookmark,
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
    <div className="grid grid-cols-1 lg:grid-cols-[4fr_6fr] gap-5 lg:gap-6">
      {/* Left Column: Clean 9:16 Shorts / Image Player (40%) */}
      <div className="flex flex-col items-center gap-3.5">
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

        {/* Right Column: Clean Borderless Step-by-Step Math Notes (60%) */}
        <div className="flex flex-col">
          <div className="space-y-4">
            {/* Header of Notes */}
            <div className="flex items-start justify-between gap-3 pb-3 border-b border-slate-100">
              <h3 className="text-lg sm:text-xl font-extrabold text-slate-900 leading-snug min-w-0 flex-1">
                {currentShort.title}
              </h3>

              <button
                type="button"
                onClick={handleSaveNotebook}
                title={saved ? 'Đã lưu sổ tay' : 'Lưu sổ tay'}
                aria-label={saved ? 'Đã lưu sổ tay' : 'Lưu sổ tay'}
                className="inline-flex items-center justify-center w-10 h-10 rounded-xl border border-slate-200 text-slate-600 hover:text-primary hover:border-primary/40 bg-white hover:bg-slate-50 transition-all cursor-pointer shadow-2xs shrink-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
              >
                {saved ? (
                  <Check className="w-4 h-4 text-emerald-600" />
                ) : (
                  <Bookmark className="w-4 h-4" />
                )}
              </button>
            </div>

            {/* Note Content Body: flat step-by-step layout without heavy inner boxes */}
            <div className="text-slate-800 text-sm sm:text-[15px] leading-relaxed space-y-3 [&_.step-box]:!bg-transparent [&_.step-box]:!border-0 [&_.step-box]:!border-l-[3px] [&_.step-box]:!border-l-primary [&_.step-box]:!rounded-none [&_.step-box]:!p-0 [&_.step-box]:!pl-3.5 [&_.step-box]:!my-3 [&_.step-box_strong]:text-primary [&_.step-box_p]:text-slate-700 [&_.formula-highlight]:!bg-transparent [&_.formula-highlight]:!border-0 [&_.formula-highlight]:!p-0 [&_.formula-highlight]:!shadow-none [&_div]:!shadow-none [&_code]:bg-slate-100 [&_code]:px-1.5 [&_code]:py-0.5 [&_code]:rounded-md [&_code]:text-primary [&_code]:font-mono">
              <MathText content={currentShort.notes || '<p class="text-slate-400 italic">Chưa có ghi chú cho nội dung này.</p>'} />
            </div>
          </div>
        </div>
    </div>
  )
}
