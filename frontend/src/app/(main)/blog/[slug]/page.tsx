'use client'

import React, { useState, useEffect, useMemo } from 'react'
import Link from 'next/link'
import Image from 'next/image'
import { 
  ArrowLeft, ArrowRight, Calendar, Clock, Share2, Sparkles, BookOpen, 
  ChevronRight, List, CheckCircle2, Play, Image as ImageIcon
} from 'lucide-react'
import { getBlogPosts, BlogPost, extractH1Headings } from '@/data/blogData'
import { fetchPublishedBlogs } from '@/lib/blogApi'
import MathText from '@/components/ui/MathText'
import { useToast } from '@/components/ui/ToastProvider'
import { ShortsPlaylistStage } from '@/components/blog/ShortsPlaylistStage'
import { parseShortsPlaylist, getMediaThumbnail, isImageUrl } from '@/lib/youtubeUtils'
import { getAvatarInitial } from '@/lib/utils'
import HomeFooter from '@/components/home/HomeFooter'

export default function BlogDetailPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = React.use(params)
  const toast = useToast()
  const [posts, setPosts] = useState<BlogPost[]>([])
  const [loaded, setLoaded] = useState(false)
  const [isAdminOrTeacher, setIsAdminOrTeacher] = useState(false)
  const [activeShortIndex, setActiveShortIndex] = useState(0)
  const [visiblePlaylistCount, setVisiblePlaylistCount] = useState(10)
  const [coverLoaded, setCoverLoaded] = useState(false)
  const [activeFocusIndex, setActiveFocusIndex] = useState(0)
  const [isPageLongerThanViewport, setIsPageLongerThanViewport] = useState(false)

  useEffect(() => {
    let active = true
    setPosts(getBlogPosts())
    setLoaded(true)
    fetchPublishedBlogs({ limit: 100 })
      .then((res) => {
        if (active && res.data.length > 0) setPosts(res.data)
      })
      .catch(() => {})

    try {
      const getCookie = (name: string) => {
        const value = `; ${document.cookie}`
        const parts = value.split(`; ${name}=`)
        if (parts.length === 2) return parts.pop()?.split(';').shift()
        return undefined
      }

      const role = getCookie('userRole')
      let roleMatch = role === 'admin' || role === 'teacher'
      if (!roleMatch) {
        try {
          const userStored = localStorage.getItem('user')
          if (userStored) {
            const parsed = JSON.parse(userStored)
            if (parsed.role === 'admin' || parsed.role === 'teacher') {
              roleMatch = true
            }
          }
        } catch (_) {}
      }
      setIsAdminOrTeacher(roleMatch)
    } catch (_) {}
    return () => {
      active = false
    }
  }, [])

  const post = posts.find(p => p.slug === slug)

  const postHeadings = useMemo(() => {
    return post?.content ? extractH1Headings(post.content) : []
  }, [post?.content])

  useEffect(() => {
    const checkScrollable = () => {
      setIsPageLongerThanViewport(
        document.documentElement.scrollHeight > window.innerHeight + 40
      )
    }
    checkScrollable()
    const timer = window.setTimeout(checkScrollable, 300)
    window.addEventListener('resize', checkScrollable)
    return () => {
      window.clearTimeout(timer)
      window.removeEventListener('resize', checkScrollable)
    }
  }, [post?.id, postHeadings.length])

  if (!loaded) {
    return (
      <div className="min-h-screen bg-slate-50 flex items-center justify-center p-6">
        <div className="flex items-center gap-3 text-slate-600 font-semibold text-sm">
          <BookOpen className="w-5 h-5 text-primary animate-pulse" />
          <span>Đang tải bài viết...</span>
        </div>
      </div>
    )
  }

  // Ẩn bài nháp đối với học sinh hoặc khách
  if (!post || (post.isPublished === false && !isAdminOrTeacher)) {
    return (
      <div className="min-h-screen bg-slate-50 flex flex-col justify-between">
        <main className="flex-1 flex items-center justify-center p-6 text-center">
          <div className="bg-white p-8 sm:p-12 rounded-3xl border border-slate-200/80 shadow-xs max-w-md space-y-4">
            <BookOpen className="w-12 h-12 text-slate-300 mx-auto" />
            <h2 className="text-xl font-bold text-slate-800">Không tìm thấy bài viết</h2>
            <p className="text-xs text-slate-500">Bài viết bạn tìm kiếm không tồn tại hoặc chưa được xuất bản công khai.</p>
            <Link 
              href="/blog"
              className="inline-flex items-center gap-2 px-5 py-2.5 bg-primary text-white text-xs font-bold rounded-xl shadow-xs hover:bg-primary/90 transition-all min-h-[42px]"
            >
              <ArrowLeft className="w-4 h-4" />
              Quay lại trang Blog
            </Link>
          </div>
        </main>
        <HomeFooter />
      </div>
    )
  }

  // Find previous and next posts
  const currentIndex = posts.findIndex(p => p.id === post.id)
  const prevPost = currentIndex > 0 ? posts[currentIndex - 1] : null
  const nextPost = currentIndex < posts.length - 1 ? posts[currentIndex + 1] : null

  // Get related posts (excluding current post)
  const relatedPosts = posts
    .filter(p => p.id !== post.id)
    .slice(0, 4)

  const handleShare = () => {
    if (navigator.clipboard) {
      navigator.clipboard.writeText(window.location.href)
      toast.success("Đã sao chép liên kết bài viết!")
    }
  }

  const isShortsPlaylist = post.postType === 'shorts_playlist'
  const playlistShorts = isShortsPlaylist ? parseShortsPlaylist(post.playlistData || post.content) : []
  const shortsRelatedPosts = isShortsPlaylist ? relatedPosts.slice(0, 3) : relatedPosts

  return (
    <div className="min-h-screen bg-slate-50 flex flex-col justify-between">
      <main className="py-6 sm:py-8 px-4 sm:px-6 lg:px-8 flex-1">
        <div className="max-w-7xl mx-auto space-y-6">
        
        {/* Breadcrumb Navigation - Consistent with /blog and system */}
        <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500 font-medium pb-1">
          <Link href="/dashboard" className="hover:text-primary transition-colors cursor-pointer">Trang chủ</Link>
          <ChevronRight className="w-3.5 h-3.5 text-slate-300" />
          <Link href="/blog" className="hover:text-primary transition-colors cursor-pointer">Góc học tập & Blog</Link>
          <ChevronRight className="w-3.5 h-3.5 text-slate-300" />
          <Link href={`/blog?category=${post.category}`} className="text-slate-600 hover:text-primary transition-colors font-semibold">
            {post.categoryLabel}
          </Link>
          <ChevronRight className="w-3.5 h-3.5 text-slate-300" />
          <span className="text-primary font-bold line-clamp-1 max-w-[240px] sm:max-w-md">{post.title}</span>
        </div>

        {/* Banner xem trước bài nháp dành cho Giáo viên & Quản trị viên */}
        {post.isPublished === false && (
          <div className="p-4 bg-amber-50 border border-amber-300 rounded-2xl flex flex-col sm:flex-row sm:items-center justify-between gap-3 text-amber-900 shadow-xs">
            <div className="flex items-center gap-2 text-xs sm:text-sm font-semibold">
              <span className="px-2.5 py-1 bg-amber-500 text-white rounded-lg text-xs font-bold shrink-0">Bản nháp</span>
              <span>Bạn đang xem trước bài viết chưa xuất bản (chỉ hiển thị cho Giáo viên & Admin).</span>
            </div>
            <Link
              href={`/dashboard/blog/create?id=${post.id}`}
              className="inline-flex items-center justify-center px-4 py-2 bg-amber-600 hover:bg-amber-700 text-white rounded-xl text-xs font-bold shrink-0 transition-colors shadow-xs"
            >
              Chỉnh sửa & Xuất bản
            </Link>
          </div>
        )}

        {/* 2-Column Academic Portal Grid Layout (8 cols Content + 4 cols Sticky Sidebar) */}
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-8 items-start">
          
          {/* Main Content Area (8 Cols) */}
          <div className="lg:col-span-8 space-y-5">
            {isShortsPlaylist ? (
              <>
                <article className="bg-white rounded-3xl border border-slate-200/80 shadow-xs overflow-hidden p-6 sm:p-10 space-y-6">
                  {/* Category badge & tags */}
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <span className="px-3 py-1 rounded-full bg-primary/10 text-primary font-bold text-xs uppercase tracking-wider">
                      {post.categoryLabel}
                    </span>

                    {post.tags && post.tags.length > 0 && (
                      <div className="flex flex-wrap gap-1.5">
                        {post.tags.map((tag, idx) => (
                          <span key={idx} className="text-xs font-semibold text-slate-500 bg-slate-100 px-2.5 py-0.5 rounded-md">
                            #{tag}
                          </span>
                        ))}
                      </div>
                    )}
                  </div>

                  {/* Title */}
                  <h1 className="text-2xl sm:text-3xl lg:text-4xl font-extrabold text-slate-900 leading-snug tracking-tight">
                    {post.title}
                  </h1>

                  {/* Author, Date, Shorts count & Share Bar */}
                  <div className="flex flex-wrap items-center justify-between gap-4 py-3 border-y border-slate-100">
                    <div className="flex items-center gap-3">
                      {post.author.avatar ? (
                        <img
                          src={post.author.avatar}
                          alt={post.author.name}
                          className="w-11 h-11 rounded-full object-cover border-2 border-primary/20 bg-slate-100"
                          onError={(e) => {
                            e.currentTarget.style.display = 'none';
                            const fallback = e.currentTarget.nextElementSibling as HTMLElement;
                            if (fallback) fallback.style.display = 'flex';
                          }}
                        />
                      ) : null}
                      <div
                        className={`w-11 h-11 rounded-full bg-primary/10 text-primary border border-primary/20 items-center justify-center font-bold text-xs uppercase shrink-0 ${post.author.avatar ? 'hidden' : 'flex'}`}
                      >
                        {getAvatarInitial(post.author.name)}
                      </div>
                      <div>
                        <h4 className="text-xs font-bold text-slate-900 flex items-center gap-1.5">
                          <span>{post.author.name}</span>
                          <span className="text-xs px-1.5 py-0.2 bg-blue-50 text-primary font-bold rounded">Tác giả</span>
                        </h4>
                        <p className="text-xs text-slate-600 font-medium">{post.author.role}</p>
                      </div>
                    </div>

                    <div className="flex items-center gap-4">
                      <div className="flex items-center gap-3 sm:gap-4 text-xs text-slate-600 font-medium">
                        <span className="flex items-center gap-1.5">
                          <Calendar className="w-3.5 h-3.5 text-slate-500" />
                          {post.publishedAt}
                        </span>
                        <span className="flex items-center gap-1.5 font-semibold text-primary">
                          <Play className="w-3.5 h-3.5" />
                          {playlistShorts.length} Shorts
                        </span>
                      </div>

                      <button
                        onClick={handleShare}
                        className="flex items-center gap-2 px-3.5 py-2 min-h-[38px] rounded-xl bg-slate-100 text-slate-700 hover:bg-slate-200 hover:text-primary text-xs font-bold transition-all cursor-pointer border border-slate-200/60"
                        aria-label="Chia sẻ bài viết"
                      >
                        <Share2 className="w-4 h-4" />
                        Chia sẻ
                      </button>
                    </div>
                  </div>

                  {/* Interactive Shorts Stage */}
                  <div className="pt-2">
                    <ShortsPlaylistStage
                      shorts={playlistShorts}
                      postTitle={post.title}
                      authorName={post.author.name}
                      activeIndex={activeShortIndex}
                      onActiveIndexChange={setActiveShortIndex}
                    />
                  </div>

                  {/* Inline Practice Strip (unified with theory blog detail) */}
                  <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-2xl border border-primary/20 bg-primary/5 p-4">
                    <div className="space-y-0.5">
                      <p className="text-xs font-extrabold text-primary uppercase tracking-wider">
                        Áp dụng nhanh kiến thức này
                      </p>
                      <p className="text-xs sm:text-sm font-semibold text-slate-800">
                        Luyện 3 câu mức độ dễ (~2 phút) để nhớ sâu công thức.
                      </p>
                    </div>
                    <Link
                      href="/practices"
                      className="inline-flex items-center justify-center gap-1.5 px-4 py-2.5 rounded-xl bg-primary text-white hover:bg-blue-700 text-xs font-bold min-h-[40px] shrink-0 transition-all shadow-xs"
                    >
                      <span>Luyện 3 câu ngay</span>
                      <ArrowRight className="w-3.5 h-3.5" />
                    </Link>
                  </div>
                </article>

                {/* Secondary Bottom Banner */}
                <div className="bg-white border border-slate-200/80 rounded-2xl p-5 flex flex-col sm:flex-row items-center justify-between gap-4 shadow-2xs">
                  <div className="text-center sm:text-left space-y-0.5">
                    <h4 className="text-sm font-extrabold text-slate-900">
                      Chinh phục trọn bộ đề thi vào 10
                    </h4>
                    <p className="text-xs text-slate-500">
                      Kho đề thi chọn lọc theo chuẩn cấu trúc mới, kèm lời giải chi tiết.
                    </p>
                  </div>
                  <Link
                    href="/exams"
                    className="px-4 py-2 rounded-xl border border-slate-200 text-slate-700 hover:border-primary/40 hover:text-primary font-bold text-xs transition-all shrink-0 min-h-[40px] inline-flex items-center gap-1.5"
                  >
                    <span>Khám phá đề thi</span>
                    <ArrowRight className="w-3.5 h-3.5" />
                  </Link>
                </div>
              </>
            ) : (
            <>
            {/* Article Main Card */}
            <article className="bg-white rounded-3xl border border-slate-200/80 shadow-xs overflow-hidden p-6 sm:p-10 space-y-6">
              
              {/* Category badge & tags */}
              <div className="flex flex-wrap items-center justify-between gap-3">
                <span className="px-3 py-1 rounded-full bg-primary/10 text-primary font-bold text-xs uppercase tracking-wider">
                  {post.categoryLabel}
                </span>

                {post.tags && post.tags.length > 0 && (
                  <div className="flex flex-wrap gap-1.5">
                    {post.tags.map((tag, idx) => (
                      <span key={idx} className="text-xs font-semibold text-slate-500 bg-slate-100 px-2.5 py-0.5 rounded-md">
                        #{tag}
                      </span>
                    ))}
                  </div>
                )}
              </div>

              {/* Title */}
              <h1 className="text-2xl sm:text-3xl lg:text-4xl font-extrabold text-slate-900 leading-snug tracking-tight">
                {post.title}
              </h1>

              {/* Author, Date, ReadTime & Share Bar */}
              <div className="flex flex-wrap items-center justify-between gap-4 py-3 border-y border-slate-100">
                {/* Left: Author */}
                <div className="flex items-center gap-3">
                  {post.author.avatar ? (
                    <img 
                      src={post.author.avatar} 
                      alt={post.author.name}
                      className="w-11 h-11 rounded-full object-cover border-2 border-primary/20 bg-slate-100"
                      onError={(e) => {
                        e.currentTarget.style.display = 'none';
                        const fallback = e.currentTarget.nextElementSibling as HTMLElement;
                        if (fallback) fallback.style.display = 'flex';
                      }}
                    />
                  ) : null}
                  <div 
                    className={`w-11 h-11 rounded-full bg-primary/10 text-primary border border-primary/20 items-center justify-center font-bold text-xs uppercase shrink-0 ${post.author.avatar ? 'hidden' : 'flex'}`}
                  >
                    {getAvatarInitial(post.author.name)}
                  </div>
                  <div>
                    <h4 className="text-xs font-bold text-slate-900 flex items-center gap-1.5">
                      <span>{post.author.name}</span>
                      <span className="text-xs px-1.5 py-0.2 bg-blue-50 text-primary font-bold rounded">Tác giả</span>
                    </h4>
                    <p className="text-xs text-slate-600 font-medium">{post.author.role}</p>
                  </div>
                </div>

                {/* Right: Date, ReadTime & Share */}
                <div className="flex items-center gap-4">
                  <div className="flex items-center gap-3 sm:gap-4 text-xs text-slate-600 font-medium">
                    <span className="flex items-center gap-1.5">
                      <Calendar className="w-3.5 h-3.5 text-slate-500" />
                      {post.publishedAt}
                    </span>
                    <span className="flex items-center gap-1.5">
                      <Clock className="w-3.5 h-3.5 text-slate-500" />
                      {post.readTime}
                    </span>
                  </div>

                  <button
                    onClick={handleShare}
                    className="flex items-center gap-2 px-3.5 py-2 min-h-[38px] rounded-xl bg-slate-100 text-slate-700 hover:bg-slate-200 hover:text-primary text-xs font-bold transition-all cursor-pointer border border-slate-200/60"
                    aria-label="Chia sẻ bài viết"
                  >
                    <Share2 className="w-4 h-4" />
                    Chia sẻ
                  </button>
                </div>
              </div>

              {/* Media & Content Area */}
              {isShortsPlaylist ? (
                <div className="pt-2">
                  <ShortsPlaylistStage 
                    shorts={parseShortsPlaylist(post.playlistData || post.content)}
                    postTitle={post.title}
                    authorName={post.author.name}
                    activeIndex={activeShortIndex}
                    onActiveIndexChange={setActiveShortIndex}
                  />
                </div>
              ) : (
                <div className="space-y-6 pt-2">
                  {post.coverImage && (
                    <div className="relative w-full aspect-video sm:aspect-21/9 rounded-2xl overflow-hidden bg-slate-100 shadow-xs border border-slate-200/70">
                      {!coverLoaded && (
                        <div className="absolute inset-0 z-10 flex flex-col items-center justify-center gap-2 bg-slate-100 animate-pulse">
                          <BookOpen className="w-6 h-6 text-slate-400" />
                          <span className="text-xs font-semibold text-slate-500">
                            Đang tải sơ đồ tư duy bài học...
                          </span>
                        </div>
                      )}
                      <Image
                        src={post.coverImage}
                        alt={post.title}
                        fill
                        priority
                        sizes="(max-width: 1024px) 100vw, 896px"
                        className={`object-cover transition-opacity duration-300 ${coverLoaded ? 'opacity-100' : 'opacity-0'}`}
                        onLoad={() => setCoverLoaded(true)}
                      />
                    </div>
                  )}
                  <div className="text-slate-800 leading-relaxed text-sm sm:text-base font-sans [&_p:first-child]:mt-0 [&_img]:w-full [&_img]:h-auto [&_img]:rounded-2xl [&_img]:mb-6 [&_img]:object-cover [&_img]:shadow-xs">
                    <MathText content={post.content} />
                  </div>

                  {/* Inline Practice Strip */}
                  <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-2xl border border-primary/20 bg-primary/5 p-4">
                    <div className="space-y-0.5">
                      <p className="text-xs font-extrabold text-primary uppercase tracking-wider">
                        Áp dụng nhanh kiến thức này
                      </p>
                      <p className="text-xs sm:text-sm font-semibold text-slate-800">
                        Luyện 3 câu mức độ dễ (~2 phút) để nhớ sâu công thức.
                      </p>
                    </div>
                    <Link
                      href="/practices"
                      className="inline-flex items-center justify-center gap-1.5 px-4 py-2.5 rounded-xl bg-primary text-white hover:bg-blue-700 text-xs font-bold min-h-[40px] shrink-0 transition-all shadow-xs"
                    >
                      <span>Luyện 3 câu ngay</span>
                      <ArrowRight className="w-3.5 h-3.5" />
                    </Link>
                  </div>
                </div>
              )}

            </article>

            {/* Previous / Next Post Navigation Card */}
            {(prevPost || nextPost) && (
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                {prevPost ? (
                  <Link
                    href={`/blog/${prevPost.slug}`}
                    className="bg-white rounded-2xl border border-slate-200/80 p-4 hover:border-primary/40 hover:shadow-sm transition-all group flex flex-col justify-between"
                  >
                    <span className="text-xs font-bold text-slate-500 group-hover:text-primary flex items-center gap-1">
                      <ArrowLeft className="w-3.5 h-3.5" />
                      Bài viết trước
                    </span>
                    <p className="text-xs sm:text-sm font-bold text-slate-900 group-hover:text-primary transition-colors line-clamp-2 mt-2">
                      {prevPost.title}
                    </p>
                  </Link>
                ) : <div className="hidden sm:block" />}

                {nextPost && (
                  <Link
                    href={`/blog/${nextPost.slug}`}
                    className="bg-white rounded-2xl border border-slate-200/80 p-4 hover:border-primary/40 hover:shadow-sm transition-all group flex flex-col justify-between text-right"
                  >
                    <span className="text-xs font-bold text-slate-400 group-hover:text-primary flex items-center justify-end gap-1">
                      Bài viết tiếp theo
                      <ArrowRight className="w-3.5 h-3.5" />
                    </span>
                    <p className="text-xs sm:text-sm font-bold text-slate-900 group-hover:text-primary transition-colors line-clamp-2 mt-2">
                      {nextPost.title}
                    </p>
                  </Link>
                )}
              </div>
            )}

              {/* Back to Blog List Link */}
            <div className="flex items-center justify-between pt-2">
              <Link
                href="/blog"
                className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-white border border-slate-200 text-slate-700 hover:text-primary hover:border-primary/30 text-xs font-bold transition-all shadow-2xs min-h-[40px]"
              >
                <ArrowLeft className="w-4 h-4" />
                <span>Quay lại danh sách Blog</span>
              </Link>
            </div>
            </>
            )}
          </div>

          {/* Right Sticky Sidebar (4 Cols) */}
          <aside className="lg:col-span-4 flex flex-col gap-6 lg:sticky lg:top-24">
            {/* Quick Table of Contents / Highlights Widget (Ẩn trên mobile; bài lý thuyết chỉ hiện khi trang dài hơn màn hình và có H1) */}
            {(isShortsPlaylist || (isPageLongerThanViewport && postHeadings.length > 0)) && (
            <div className="order-2 hidden md:block bg-white rounded-3xl border border-slate-200/80 p-5 shadow-xs space-y-3">
              <h3 className="text-xs font-bold text-slate-500 uppercase tracking-wider flex items-center gap-1.5 border-b border-slate-100 pb-2">
                <List className="w-4 h-4 text-primary" />
                <span>{isShortsPlaylist ? 'Danh sách bài học trong Playlist' : 'Trọng tâm bài giảng'}</span>
              </h3>
              
              {isShortsPlaylist ? (() => {
                const allShorts = parseShortsPlaylist(post.playlistData || post.content)
                const visibleShorts = allShorts.slice(0, visiblePlaylistCount)
                return (
                  <div
                    className="space-y-2 max-h-[520px] overflow-y-auto pr-1"
                    onScroll={(e) => {
                      const el = e.currentTarget
                      if (
                        visiblePlaylistCount < allShorts.length &&
                        el.scrollTop + el.clientHeight >= el.scrollHeight - 48
                      ) {
                        setVisiblePlaylistCount((prev) => Math.min(prev + 10, allShorts.length))
                      }
                    }}
                  >
                    {visibleShorts.map((short, idx) => {
                      const isActive = idx === activeShortIndex
                      const thumbUrl = getMediaThumbnail(short)
                      const itemIsImage = isImageUrl(short.youtubeUrl || short.imageUrl) || (!short.videoId && !!short.youtubeUrl)
                      return (
                        <button
                          key={short.id || idx}
                          type="button"
                          onClick={() => setActiveShortIndex(idx)}
                          className={`w-full text-left p-2 rounded-xl border transition-all flex items-center gap-2.5 cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary ${
                            isActive
                              ? 'bg-primary/10 border-primary/30 shadow-2xs'
                              : 'bg-slate-50/70 hover:bg-primary/5 border-transparent hover:border-primary/20'
                          }`}
                        >
                          <span className="w-4 flex items-center justify-center shrink-0 text-xs font-semibold text-slate-500">
                            {isActive ? (
                              <Play className="w-3.5 h-3.5 text-primary fill-primary" />
                            ) : (
                              idx + 1
                            )}
                          </span>

                          <div className="relative w-24 aspect-video rounded-lg overflow-hidden bg-slate-900 shrink-0">
                            <img
                              src={thumbUrl}
                              alt={short.title || `Bài học ${idx + 1}`}
                              className="w-full h-full object-cover"
                              loading="lazy"
                            />
                            {short.duration && !itemIsImage && (
                              <span className="absolute bottom-1 right-1 px-1 py-0.5 rounded bg-black/80 text-white text-[10px] font-semibold leading-none tabular-nums">
                                {short.duration}
                              </span>
                            )}
                            {itemIsImage && (
                              <span className="absolute bottom-1 right-1 p-0.5 rounded bg-black/70 text-white">
                                <ImageIcon className="w-3 h-3" />
                              </span>
                            )}
                          </div>

                          <div className="min-w-0 flex-1 space-y-0.5">
                            <p className={`text-xs font-bold line-clamp-2 leading-snug ${isActive ? 'text-primary' : 'text-slate-800'}`}>
                              {short.title || `Mẹo giải số ${idx + 1}`}
                            </p>
                            <p className="text-[11px] text-slate-500 truncate">
                              {post.author.name}
                            </p>
                          </div>
                        </button>
                      )
                    })}
                    {visiblePlaylistCount < allShorts.length && (
                      <p className="text-center text-[11px] text-slate-400 py-2">
                        Cuộn xuống để tải thêm ({visiblePlaylistCount}/{allShorts.length})
                      </p>
                    )}
                  </div>
                )
              })() : postHeadings.length > 0 ? (
                <ul className="space-y-0.5 text-xs max-h-72 overflow-y-auto pr-1">
                  {postHeadings.map((heading, idx) => {
                    const isActive = activeFocusIndex === idx
                    return (
                      <li key={heading.id || idx}>
                        <button
                          type="button"
                          onClick={() => {
                            setActiveFocusIndex(idx)
                            const target = document.getElementById(heading.id)
                            if (target) {
                              target.scrollIntoView({ behavior: 'smooth', block: 'start' })
                            }
                          }}
                          className={`w-full text-left pl-3 py-2 border-l-2 transition-all flex items-center gap-2.5 cursor-pointer ${
                            isActive
                              ? 'border-[#2563EB] text-[#2563EB] font-bold'
                              : 'border-slate-200 text-slate-500 font-medium hover:text-slate-800 hover:border-slate-300'
                          }`}
                        >
                          <span className="tabular-nums shrink-0">
                            {String(idx + 1).padStart(2, '0')}
                          </span>
                          <span className="line-clamp-2">{heading.title}</span>
                        </button>
                      </li>
                    )
                  })}
                </ul>
              ) : null}
            </div>
            )}

            {/* Related Articles in Sidebar */}
            {shortsRelatedPosts.length > 0 && (
              <div className="order-1 bg-white rounded-3xl border border-slate-200/80 p-5 shadow-xs space-y-3.5">
                <h3 className="text-xs font-bold text-slate-500 uppercase tracking-wider flex items-center justify-between border-b border-slate-100 pb-2">
                  <span className="flex items-center gap-1.5">
                    <Sparkles className="w-4 h-4 text-primary" />
                    <span>Bài viết liên quan</span>
                  </span>
                  <Link href="/blog" className="text-primary text-xs font-bold hover:underline">
                    Xem tất cả
                  </Link>
                </h3>

                <div className="space-y-3">
                  {shortsRelatedPosts.map(rel => (
                    <Link
                      key={rel.id}
                      href={`/blog/${rel.slug}`}
                      className="flex gap-3 group items-start hover:bg-slate-50 p-2 rounded-xl transition-all"
                    >
                      <div className="relative w-16 h-16 rounded-xl overflow-hidden bg-slate-100 shrink-0 border border-slate-100">
                        <Image
                          src={rel.coverImage}
                          alt={rel.title}
                          fill
                          sizes="64px"
                          loading="lazy"
                          className="object-cover group-hover:scale-105 transition-transform duration-300"
                        />
                      </div>
                      <div className="space-y-1 min-w-0 flex-1">
                        <span className="text-xs font-bold text-primary bg-primary/10 px-1.5 py-0.2 rounded inline-block">
                          {rel.categoryLabel}
                        </span>
                        <h4 className="text-xs font-bold text-slate-900 group-hover:text-primary transition-colors line-clamp-2 leading-snug">
                          {rel.title}
                        </h4>
                        <p className="text-xs text-slate-400 flex items-center gap-1">
                          <Clock className="w-3 h-3" />
                          {rel.readTime}
                        </p>
                      </div>
                    </Link>
                  ))}
                </div>
              </div>
            )}

          </aside>

        </div>

      </div>
    </main>

    {/* Footer */}
    <HomeFooter />
  </div>
  )
}
