import { BLOG_CATEGORIES, BlogCategoryType, BlogPost } from '@/data/blogData'
import { apiFetch } from './api'

interface BackendBlogPost {
  id: string
  slug: string
  title: string
  summary?: string
  content: string
  postType?: 'standard' | 'shorts_playlist'
  playlistData?: string
  category: BlogCategoryType
  coverImage?: string
  authorName?: string
  authorAvatar?: string
  authorRole?: string
  readTime?: string
  featured?: boolean
  tags?: string | string[]
  isPublished?: boolean
  publishedAt?: string
  createdAt?: string
}

const CATEGORY_LABEL_MAP = new Map(BLOG_CATEGORIES.map((c) => [c.id, c.label]))

function parseTags(tags: string | string[] | undefined): string[] {
  if (Array.isArray(tags)) return tags
  if (!tags) return []
  try {
    const parsed = JSON.parse(tags)
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

export function mapBackendBlogPost(raw: BackendBlogPost): BlogPost {
  return {
    id: raw.id,
    slug: raw.slug,
    title: raw.title,
    summary: raw.summary,
    content: raw.content,
    postType: raw.postType || 'standard',
    playlistData: raw.playlistData,
    category: raw.category,
    categoryLabel: CATEGORY_LABEL_MAP.get(raw.category) || raw.category,
    coverImage: raw.coverImage || '',
    author: {
      name: raw.authorName || 'Toan6789',
      avatar: raw.authorAvatar || '',
      role: raw.authorRole || 'Biên tập viên Toan6789',
    },
    publishedAt: raw.publishedAt || raw.createdAt || '',
    readTime: raw.readTime || '5 phút đọc',
    featured: raw.featured ?? false,
    tags: parseTags(raw.tags),
    isPublished: raw.isPublished ?? false,
  }
}

export async function fetchPublishedBlogs(params?: {
  category?: string
  featured?: boolean
  q?: string
  page?: number
  limit?: number
}): Promise<{ data: BlogPost[]; total: number }> {
  const qs = new URLSearchParams()
  if (params?.category && params.category !== 'all') qs.set('category', params.category)
  if (params?.featured) qs.set('featured', 'true')
  if (params?.q) qs.set('q', params.q)
  if (params?.page) qs.set('page', String(params.page))
  if (params?.limit) qs.set('limit', String(params.limit))
  const suffix = qs.toString() ? `?${qs.toString()}` : ''
  const res = await apiFetch(`/blogs${suffix}`)
  const json = (await res.json()) as { data: BackendBlogPost[]; total: number }
  return {
    data: (json.data || []).map(mapBackendBlogPost),
    total: json.total || 0,
  }
}

export async function fetchPublishedBlogBySlug(slug: string): Promise<BlogPost> {
  const res = await apiFetch(`/blogs/${encodeURIComponent(slug)}`)
  const json = (await res.json()) as { data: BackendBlogPost }
  return mapBackendBlogPost(json.data)
}

export async function createBlogPost(payload: {
  slug: string
  title: string
  summary?: string
  content: string
  postType?: 'standard' | 'shorts_playlist'
  playlistData?: string
  category: BlogCategoryType
  coverImage?: string
  authorName?: string
  authorAvatar?: string
  authorRole?: string
  readTime?: string
  featured?: boolean
  tags?: string[]
  isPublished?: boolean
}): Promise<BlogPost> {
  const res = await apiFetch('/dashboard/blogs', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
  const json = (await res.json()) as { data: BackendBlogPost }
  return mapBackendBlogPost(json.data)
}

export async function updateBlogPost(
  id: string,
  payload: Parameters<typeof createBlogPost>[0]
): Promise<BlogPost> {
  const res = await apiFetch(`/dashboard/blogs/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  })
  const json = (await res.json()) as { data: BackendBlogPost }
  return mapBackendBlogPost(json.data)
}

export async function deleteBlogPost(id: string): Promise<void> {
  await apiFetch(`/dashboard/blogs/${id}`, { method: 'DELETE' })
}
