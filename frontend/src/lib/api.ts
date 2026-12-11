const isServer = typeof window === 'undefined';
function getApiBaseUrl() {
  if (isServer && process.env.BACKEND_URL) {
    const backend = process.env.BACKEND_URL.replace(/\/+$/, '');
    return backend.endsWith('/api/v1') ? backend : `${backend}/api/v1`;
  }
  const publicUrl = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080/api/v1';
  return publicUrl;
}
const API_BASE_URL = getApiBaseUrl();

import { Question } from '@/types/question'

export interface ApiOptions extends RequestInit {
  url_is_refresh?: boolean;
}

export async function apiFetch(endpoint: string, options: ApiOptions = {}) {
  let url = `${API_BASE_URL}${endpoint}`
  // Support absolute URLs for retry mechanism
  if (endpoint.startsWith('http')) {
    url = endpoint
  }
  
  const headers = new Headers(options.headers || {})
  
  // Set default content type to JSON if not uploading FormData
  if (!headers.has('Content-Type') && !(options.body instanceof FormData)) {
    headers.set('Content-Type', 'application/json')
  }

  let response: Response;
  try {
    response = await fetch(url, {
      ...options,
      headers,
      credentials: 'include',
    });
  } catch (netErr: any) {
    const method = (options.method || 'GET').toUpperCase();
    const isIdempotent = ['GET', 'HEAD', 'OPTIONS'].includes(method);
    if (!isIdempotent) {
      throw new Error(`Chưa thể kết nối tới máy chủ. Bạn vui lòng kiểm tra lại đường truyền mạng hoặc thử lại sau ít phút nhé.`);
    }

    // Retry once after short delay for network glitches / cold start on idempotent methods
    await new Promise(res => setTimeout(res, 300));
    try {
      response = await fetch(url, {
        ...options,
        headers,
        credentials: 'include',
      });
    } catch (secondErr: any) {
      throw new Error(`Chưa thể kết nối tới máy chủ. Bạn vui lòng kiểm tra lại đường truyền mạng hoặc thử lại sau ít phút nhé.`);
    }
  }

  if (!response.ok) {
    let errorData: any = null
    try {
      const clone = response.clone()
      errorData = await clone.json()
    } catch (_) {}

    const isConcurrentKick = errorData?.code === 'CONCURRENT_SESSION_TERMINATED' || 
      (typeof errorData?.error === 'string' && errorData.error.includes('thiết bị khác'))

    if (isConcurrentKick && typeof window !== 'undefined') {
      localStorage.removeItem('user')
      document.cookie = 'userRole=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/;'
      document.cookie = 'userGrade=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/;'
      document.cookie = 'userExpiresAt=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/;'
      document.cookie = 'accessToken=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/;'
      document.cookie = 'refreshToken=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/;'

      if (window.location.pathname !== '/login') {
        window.location.href = '/login?reason=concurrent_session'
      }
      const error: any = new Error(errorData?.error || 'Tài khoản của bạn đã được đăng nhập từ một thiết bị khác.')
      error.status = 401
      error.data = errorData
      error.code = 'CONCURRENT_SESSION_TERMINATED'
      throw error
    }

    const isAuthEndpoint = endpoint.includes('/auth/login') || endpoint.includes('/auth/register') || endpoint.includes('/auth/refresh')
    if (response.status === 401 && typeof window !== 'undefined' && !options.url_is_refresh && !isAuthEndpoint) {
      // Try refresh token
      // Try refresh token via HttpOnly cookies
      try {
        const refreshRes = await fetch(`${API_BASE_URL}/auth/refresh`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include'
        })
        
        if (refreshRes.ok) {
          // Backend sets the new accessToken cookie automatically
          // Retry original request
          const retryRes = await fetch(url, {
            ...options,
            headers,
            credentials: 'include'
          })
          if (retryRes.ok) {
            return retryRes.json()
          }
          response = retryRes
        } else {
          let refreshErrorData: any = null
          try {
            refreshErrorData = await refreshRes.json()
          } catch (_) {}

          const isRefreshConcurrentKick = refreshErrorData?.code === 'CONCURRENT_SESSION_TERMINATED' ||
            (typeof refreshErrorData?.error === 'string' && refreshErrorData.error.includes('thiết bị khác'))

          // Refresh failed, clear client user data and cookies
          localStorage.removeItem('user')
          document.cookie = 'userRole=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/;'
          document.cookie = 'userGrade=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/;'
          document.cookie = 'userExpiresAt=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/;'
          document.cookie = 'accessToken=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/;'
          document.cookie = 'refreshToken=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/;'

          const currentPath = window.location.pathname
          const isProtectedRoute = currentPath.startsWith('/dashboard') || 
                                   currentPath.startsWith('/student') || 
                                   currentPath.startsWith('/profile') || 
                                   currentPath.startsWith('/exam') ||
                                   currentPath.startsWith('/lectures')
          
          if (currentPath !== '/login') {
            if (isRefreshConcurrentKick) {
              window.location.href = '/login?reason=concurrent_session'
            } else if (isProtectedRoute) {
              window.location.href = '/login'
            }
          }
        }
      } catch (e) {
        console.warn("Refresh token error", e)
      }
    }

    if (!errorData) {
      try {
        errorData = await response.json()
      } catch (e) {
        errorData = response.statusText
      }
    }
    
    let errorMessage = `API Error: ${response.status}`
    if (errorData && typeof errorData === 'object' && errorData.error) {
      errorMessage = errorData.error
    } else if (typeof errorData === 'string') {
      errorMessage = errorData
    } else {
      errorMessage = `${errorMessage} - ${JSON.stringify(errorData)}`
    }
    
    const error: any = new Error(errorMessage)
    error.status = response.status
    error.data = errorData
    throw error
  }

  return response.json()
}

export async function uploadTempImage(file: File | Blob): Promise<string> {
  if (file.size > 5 * 1024 * 1024) {
    throw new Error('Dung lượng ảnh vượt quá giới hạn tối đa 5MB. Vui lòng chọn ảnh nhỏ hơn.')
  }
  const filename = file instanceof File ? file.name : 'upload.png'

  const doUpload = async () => {
    const formData = new FormData()
    formData.append('file', file, filename)
    return await apiFetch('/uploads/temp', {
      method: 'POST',
      body: formData,
    })
  }

  try {
    const response = await doUpload()
    if (response.status === 'success' && response.data?.url) {
      return response.data.url
    }
    throw new Error(response.error || 'Upload failed')
  } catch (err: any) {
    // Retry once in case of token refresh or temporary network glitch
    try {
      const retryResponse = await doUpload()
      if (retryResponse.status === 'success' && retryResponse.data?.url) {
        return retryResponse.data.url
      }
      throw new Error(retryResponse.error || 'Upload failed')
    } catch (retryErr: any) {
      throw new Error(retryErr?.message || err?.message || 'Tải ảnh thất bại! Vui lòng thử lại.')
    }
  }
}

// Helper to convert object URL (blob:http...) to File and upload
export async function uploadObjectUrlIfNeeded(url: string | null): Promise<string | null> {
  if (!url || !url.startsWith('blob:')) {
    return url;
  }
  
  try {
    const response = await fetch(url)
    const blob = await response.blob()
    return await uploadTempImage(blob)
  } catch (error) {
    console.error("Failed to upload object URL:", error)
    return url // fallback to original
  }
}

export async function recognizeHandwriting(file: File | Blob): Promise<string> {
  const formData = new FormData();
  const filename = file instanceof File ? file.name : 'solution.jpg';
  formData.append('file', file, filename);

  const res = await apiFetch('/ocr', {
    method: 'POST',
    body: formData,
  });

  return res?.text || '';
}

export interface RefineGeometrySVGParams {
  content?: string
  solution_guide?: string
  current_svg?: string
  custom_prompt?: string
  target?: 'question' | 'solution'
}

export async function refineGeometrySVG(params: RefineGeometrySVGParams): Promise<string> {
  const response = await apiFetch('/questions/refine-diagram-svg', {
    method: 'POST',
    body: JSON.stringify(params),
  })

  if (response.status === 'success' && response.diagram_svg) {
    return response.diagram_svg
  }

  let errorMsg = response.error || 'Chưa thể dựng hình vẽ minh họa tự động.'
  const lower = errorMsg.toLowerCase()
  if (lower.includes('quota') || lower.includes('429') || lower.includes('resource_exhausted')) {
    errorMsg = 'Hệ thống AI đang tiếp nhận nhiều yêu cầu cùng lúc. Thầy cô vui lòng thử lại sau giây lát hoặc dán ảnh chụp từ GeoGebra.'
  } else if (lower.includes('timeout') || lower.includes('deadline')) {
    errorMsg = 'Quá thời gian phản hồi từ máy chủ AI. Thầy cô vui lòng bấm thử lại hoặc bổ sung thêm mô tả ngắn gọn.'
  } else if (lower.includes('failed to fetch') || lower.includes('network')) {
    errorMsg = 'Không thể kết nối đến máy chủ. Thầy cô vui lòng kiểm tra kết nối mạng và thử lại.'
  }

  throw new Error(errorMsg)
}


import { extractDiagramSvg } from './diagram-utils'
export { extractDiagramSvg }

export async function getQuestions(page: number = 1, limit: number = 20, filters?: { ids?: string[], grade?: string, topic?: string, type?: string, difficulty?: string, q?: string, cate?: string, mode?: string }): Promise<{data: Question[], total: number, totalPages?: number}> {
  let url = `/questions?page=${page}&limit=${limit}`
  if (filters) {
    if (filters.ids && filters.ids.length > 0) url += `&ids=${filters.ids.join(',')}`;
    if (filters.grade) url += `&grade=${filters.grade.replace(/\D/g, '')}`; // extract only number
    if (filters.topic) url += `&topic=${encodeURIComponent(filters.topic)}`;
    if (filters.type) url += `&type=${encodeURIComponent(filters.type)}`;
    if (filters.difficulty) url += `&difficulty=${encodeURIComponent(filters.difficulty)}`;
    if (filters.q) url += `&q=${encodeURIComponent(filters.q)}`;
    if (filters.cate) url += `&cate=${encodeURIComponent(filters.cate)}`;
    if (filters.mode) url += `&mode=${encodeURIComponent(filters.mode)}`;
  }
  const response = await apiFetch(url)
  if (response.status === 'success' && response.data) {
    const items = response.data.items || (Array.isArray(response.data) ? response.data : [])
    const total = response.data.total || items.length

    const questions = items.map((q: any) => {
      // Parse tags and options if they are stringified JSON (from Go backend)
      let parsedTags = []
      let parsedOptions = []
      
      try {
        parsedTags = typeof q.tags === 'string' ? JSON.parse(q.tags || '[]') : (q.tags || [])
      } catch(e) {
        console.error("Failed to parse tags", q.tags)
      }

      try {
        parsedOptions = typeof q.options === 'string' ? JSON.parse(q.options || '[]') : (q.options || [])
      } catch(e) {
        console.error("Failed to parse options", q.options)
      }

      let subQuestions = []
      if (q.subQuestions && Array.isArray(q.subQuestions)) {
        subQuestions = q.subQuestions.map((sub: any) => {
          let pTags = []
          let pOpts = []
          try {
            pTags = typeof sub.tags === 'string' ? JSON.parse(sub.tags || '[]') : (sub.tags || [])
          } catch(e) {}
          try {
            pOpts = typeof sub.options === 'string' ? JSON.parse(sub.options || '[]') : (sub.options || [])
          } catch(e) {}
          const subDiagram = extractDiagramSvg(sub.diagram_svg || sub.diagramSvg, sub.solutionGuide || sub.solution_guide);
          return {
            ...sub,
            diagram_svg: subDiagram,
            type_question: sub.typeQuestion,
            correct_answer: sub.correctAnswer,
            solution_guide: sub.solutionGuide,
            difficulty_level: sub.difficultyLevel,
            difficulty_point: sub.difficultyPoint,
            short_answer: sub.shortAnswer ?? (sub as any).short_answer ?? sub.quickSolveTips,
            shortAnswer: sub.shortAnswer ?? (sub as any).short_answer ?? sub.quickSolveTips,
            quick_solve_tips: sub.quickSolveTips ?? sub.shortAnswer,
            quickSolveTips: sub.quickSolveTips ?? sub.shortAnswer,
            general_method: sub.generalMethod,
            hint: sub.hint,
            mistakes: sub.mistakes,
            book_name: sub.bookName,
            tags: pTags,
            options: pOpts
          }
        })
      }

      const questionDiagram = extractDiagramSvg(q.diagram_svg || q.diagramSvg, q.solutionGuide || q.solution_guide);
      return {
        ...q,
        diagram_svg: questionDiagram,
        type_question: q.typeQuestion,
        correct_answer: q.correctAnswer,
        solution_guide: q.solutionGuide,
        difficulty_level: q.difficultyLevel,
        difficulty_point: q.difficultyPoint,
        short_answer: q.shortAnswer ?? (q as any).short_answer ?? q.quickSolveTips,
        shortAnswer: q.shortAnswer ?? (q as any).short_answer ?? q.quickSolveTips,
        quick_solve_tips: q.quickSolveTips ?? q.shortAnswer,
        quickSolveTips: q.quickSolveTips ?? q.shortAnswer,
        general_method: q.generalMethod,
        hint: q.hint,
        mistakes: q.mistakes,
        book_name: q.bookName,
        tags: parsedTags,
        options: parsedOptions,
        subQuestions: subQuestions
      } as Question
    })

    const totalPages = response.data.totalPages || response.data.pages || Math.ceil(total / limit);
    return { data: questions, total, totalPages }
  }
  return { data: [], total: 0, totalPages: 0 }
}

export async function deleteQuestion(id: string): Promise<boolean> {
  try {
    const response = await apiFetch(`/questions/${id}`, {
      method: 'DELETE'
    })
    return response.status === 'success'
  } catch (error) {
    console.error(`Failed to delete question ${id}:`, error)
    return false
  }
}

export async function getQuestion(id: string): Promise<Question | null> {
  try {
    const response = await apiFetch(`/questions/${id}`)
    if (response.status === 'success' && response.data) {
      const q = response.data
      
      let parsedTags = []
      let parsedOptions = []
      try { parsedTags = typeof q.tags === 'string' ? JSON.parse(q.tags || '[]') : (q.tags || []) } catch(e) {}
      try { parsedOptions = typeof q.options === 'string' ? JSON.parse(q.options || '[]') : (q.options || []) } catch(e) {}
      
      let subQuestions = []
      if (q.subQuestions && Array.isArray(q.subQuestions)) {
        subQuestions = q.subQuestions.map((sub: any) => {
          let pTags = []
          let pOpts = []
          try { pTags = typeof sub.tags === 'string' ? JSON.parse(sub.tags || '[]') : (sub.tags || []) } catch(e) {}
          try { pOpts = typeof sub.options === 'string' ? JSON.parse(sub.options || '[]') : (sub.options || []) } catch(e) {}
          const subDiagram = extractDiagramSvg(sub.diagram_svg || sub.diagramSvg, sub.solutionGuide || sub.solution_guide);
          return {
            ...sub,
            diagram_svg: subDiagram,
            type_question: sub.typeQuestion,
            correct_answer: sub.correctAnswer,
            solution_guide: sub.solutionGuide,
            difficulty_level: sub.difficultyLevel,
            difficulty_point: sub.difficultyPoint,
            short_answer: sub.shortAnswer ?? (sub as any).short_answer ?? sub.quickSolveTips,
            shortAnswer: sub.shortAnswer ?? (sub as any).short_answer ?? sub.quickSolveTips,
            quick_solve_tips: sub.quickSolveTips ?? sub.shortAnswer,
            quickSolveTips: sub.quickSolveTips ?? sub.shortAnswer,
            general_method: sub.generalMethod,
            hint: sub.hint,
            mistakes: sub.mistakes,
            book_name: sub.bookName,
            tags: pTags,
            options: pOpts
          }
        })
      }

      const questionDiagram = extractDiagramSvg(q.diagram_svg || q.diagramSvg, q.solutionGuide || q.solution_guide);
      return {
        ...q,
        diagram_svg: questionDiagram,
        type_question: q.typeQuestion,
        correct_answer: q.correctAnswer,
        solution_guide: q.solutionGuide,
        difficulty_level: q.difficultyLevel,
        difficulty_point: q.difficultyPoint,
        short_answer: q.shortAnswer ?? (q as any).short_answer ?? q.quickSolveTips,
        shortAnswer: q.shortAnswer ?? (q as any).short_answer ?? q.quickSolveTips,
        quick_solve_tips: q.quickSolveTips ?? q.shortAnswer,
        quickSolveTips: q.quickSolveTips ?? q.shortAnswer,
        general_method: q.generalMethod,
        hint: q.hint,
        mistakes: q.mistakes,
        book_name: q.bookName,
        tags: parsedTags,
        options: parsedOptions,
        subQuestions: subQuestions
      } as Question
    }
    return null
  } catch (error) {
    console.error(`Failed to get question ${id}:`, error)
    return null
  }
}

export async function updateQuestion(id: string, data: Partial<Question>): Promise<Question | null> {
  try {
    const shortVal = data.short_answer ?? data.shortAnswer ?? data.quick_solve_tips ?? (data as any).quickSolveTips
    // Convert snake_case back to camelCase for backend
    const payload = {
      ...data,
      tags: Array.isArray(data.tags) ? JSON.stringify(data.tags) : (data.tags || '[]'),
      options: Array.isArray(data.options) ? JSON.stringify(data.options) : (data.options || '[]'),
      typeQuestion: data.type_question ?? (data as any).typeQuestion,
      correctAnswer: data.correct_answer ?? (data as any).correctAnswer,
      solutionGuide: data.solution_guide ?? (data as any).solutionGuide,
      difficultyLevel: data.difficulty_level ?? (data as any).difficultyLevel,
      difficultyPoint: data.difficulty_point ?? (data as any).difficultyPoint,
      shortAnswer: shortVal,
      short_answer: shortVal,
      quickSolveTips: shortVal,
      generalMethod: data.general_method ?? (data as any).generalMethod,
      hint: data.hint,
      mistakes: data.mistakes,
      bookName: data.book_name ?? (data as any).bookName,
      diagram_svg: data.diagram_svg ?? (data as any).diagramSvg ?? null,
      diagramSvg: data.diagram_svg ?? (data as any).diagramSvg ?? null,
      subQuestions: data.subQuestions ? data.subQuestions.map((sub: any) => {
        const subShort = sub.short_answer ?? sub.shortAnswer ?? sub.quick_solve_tips ?? sub.quickSolveTips
        return {
          ...sub,
          tags: Array.isArray(sub.tags) ? JSON.stringify(sub.tags) : (sub.tags || '[]'),
          options: Array.isArray(sub.options) ? JSON.stringify(sub.options) : (sub.options || '[]'),
          typeQuestion: sub.type_question ?? sub.typeQuestion,
          correctAnswer: sub.correct_answer ?? sub.correctAnswer,
          solutionGuide: sub.solution_guide ?? sub.solutionGuide,
          difficultyLevel: sub.difficulty_level ?? sub.difficultyLevel,
          difficultyPoint: sub.difficulty_point ?? sub.difficultyPoint,
          shortAnswer: subShort,
          short_answer: subShort,
          quickSolveTips: subShort,
          generalMethod: sub.general_method ?? sub.generalMethod,
          bookName: sub.book_name ?? sub.bookName,
          diagram_svg: sub.diagram_svg ?? sub.diagramSvg ?? null,
          diagramSvg: sub.diagram_svg ?? sub.diagramSvg ?? null,
        }
      }) : undefined
    }
    
    // Clean up snake_case keys if necessary, or just send both. The backend will map properly if JSON tags align.
    const response = await apiFetch(`/questions/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
    
    if (response.status === 'success') {
      return getQuestion(id) // Re-fetch to ensure mapped format is correct
    }
    return null
  } catch (error) {
    console.error(`Failed to update question ${id}:`, error)
    return null
  }
}

export async function createExam(payload: any): Promise<any> {
  const response = await apiFetch('/exams', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
  return response
}

export async function checkOrphanQuestions(examId: string, questionIds: string[]): Promise<any[]> {
  const response = await apiFetch(`/exams/${examId}/check-orphans`, {
    method: 'POST',
    body: JSON.stringify({ questionIds }),
  })
  return response?.orphanQuestions || []
}

export async function updateExam(id: string, payload: any, deleteOrphanQuestionIds?: string[]): Promise<any> {
  const bodyPayload = deleteOrphanQuestionIds && deleteOrphanQuestionIds.length > 0
    ? { ...payload, deleteOrphanQuestionIds }
    : payload

  const response = await apiFetch(`/exams/${id}`, {
    method: 'PUT',
    body: JSON.stringify(bodyPayload),
  })
  return response
}

export async function getExams(params?: { grade?: string; type?: string; lecture_id?: string }): Promise<any[]> {
  try {
    let query = '';
    if (params) {
      const q = new URLSearchParams();
      if (params.grade) q.append('grade', params.grade);
      if (params.type) q.append('type', params.type);
      if (params.lecture_id) q.append('lecture_id', params.lecture_id);
      const str = q.toString();
      if (str) query = `?${str}`;
    }
    const response = await apiFetch(`/exams${query}`, { cache: 'no-store' })
    if (response.data) {
      return response.data
    }
    return []
	} catch (error) {
		console.error("Failed to fetch exams:", error)
		return []
	}
}

export async function deleteExam(id: string): Promise<boolean> {
  try {
    await apiFetch(`/exams/${id}`, { method: 'DELETE' })
    return true
  } catch (error) {
    console.error("Failed to delete exam:", error)
    return false
  }
}

export async function deleteLecture(id: string): Promise<boolean> {
  try {
    await apiFetch(`/lectures/${id}`, { method: 'DELETE' })
    return true
  } catch (error) {
    console.error("Failed to delete lecture:", error)
    return false
  }
}

export async function sendCheatWarning(examId: string, level: number) {
  return apiFetch('/notifications/cheat', {
    method: 'POST',
    body: JSON.stringify({ examId, level }),
    headers: { 'Content-Type': 'application/json' },
  })
}

export async function getExamById(id: string): Promise<any> {
  try {
    const response = await apiFetch(`/exams/${id}`)
    if (response.data) {
      return response.data
    }
    return null
  } catch (error) {
    console.error(`Failed to fetch exam ${id}:`, error)
    return null
  }
}

export async function submitExam(examId: string, answers: any[]): Promise<any> {
  const payload = { answers }
  const response = await apiFetch(`/exams/${examId}/submit`, {
    method: 'POST',
    body: JSON.stringify(payload),
  })
  return response
}

import { Submission } from '@/types/practice'

export async function getExamResultById(id: string): Promise<{ submission: Submission, questions: Question[] } | null> {
  try {
    const response = await apiFetch(`/exam-results/${id}`)
    if (response.data) {
      return response.data
    }
    return null
  } catch (error) {
    console.error(`Failed to fetch exam result ${id}:`, error)
    return null
  }
}

export async function getMyExamResults(token?: string): Promise<Submission[]> {
  try {
    const headers: any = {}
    if (token) {
      headers['Authorization'] = `Bearer ${token}`
    }
    const response = await apiFetch(`/exam-results`, { headers, cache: 'no-store' })
    if (response.data) {
      return response.data
    }
    return []
  } catch (error: any) {
    if (
      error?.status === 401 ||
      error?.message?.includes('Invalid or expired token') || 
      error?.message?.includes('Authorization') || 
      error?.message?.includes('401')
    ) {
      // Silently return empty array on auth failure during SSR
      return []
    }
    console.warn(`Failed to fetch my exam results:`, error)
    return []
  }
}

export async function getPendingAppeals(): Promise<any[]> {
  try {
    const response = await apiFetch(`/appeals`)
    if (response.data) {
      return response.data
    }
    return []
  } catch (error) {
    console.error(`Failed to fetch pending appeals:`, error)
    return []
  }
}

export async function resolveAppeal(submissionId: string, data: { detailId: string, status: string, newScore: number, teacherFeedback: string }): Promise<any> {
  const response = await apiFetch(`/appeals/${submissionId}/resolve`, {
    method: 'POST',
    body: JSON.stringify(data),
  })
  return response
}

export async function submitAppeal(resultId: string, detailId: string, appealMessage: string): Promise<any> {
  const response = await apiFetch(`/exam-results/${resultId}/appeal`, {
    method: 'POST',
    body: JSON.stringify({ detailId, appealMessage }),
  })
  return response
}

export async function reportQuestion(questionId: string, message: string): Promise<any> {
  const response = await apiFetch(`/questions/${questionId}/report`, {
    method: 'POST',
    body: JSON.stringify({ message }),
  })
  return response
}

export async function getReportedQuestions(): Promise<any[]> {
  try {
    const response = await apiFetch(`/questions/reported`)
    if (response.status === 'success' && response.data) {
      return response.data
    }
    return []
  } catch (error) {
    console.error(`Failed to fetch reported questions:`, error)
    return []
  }
}

export async function resolveReportedQuestion(id: string, teacherFeedback: string = ""): Promise<boolean> {
  try {
    const response = await apiFetch(`/questions/reported/${id}/resolve`, {
      method: "POST",
      body: JSON.stringify({ teacherFeedback })
    })
    return response.status === "success"
  } catch (error) {
    console.error(`Failed to resolve reported question ${id}:`, error)
    return false
  }
}

export async function getNeedsReviewSubmissions(): Promise<any[]> {
  try {
    const response = await apiFetch(`/submissions/needs-review`)
    if (response.status === 'success' && response.data) {
      return response.data
    }
    return []
  } catch (error) {
    console.error(`Failed to fetch needs review submissions:`, error)
    return []
  }
}

export async function submitTeacherGradingReview(submissionId: string, payload: any): Promise<any> {
  const response = await apiFetch(`/submissions/${submissionId}/grade-review`, {
    method: 'POST',
    body: JSON.stringify(payload),
  })
  return response
}

export async function getWeeklyLeaderboard(grade?: string, token?: string): Promise<any> {
  try {
    const query = grade ? `?grade=${encodeURIComponent(grade)}` : '';
    const headers: any = {};
    if (token) {
      headers['Authorization'] = `Bearer ${token}`;
    }
    const response = await apiFetch(`/leaderboard${query}`, { headers, cache: 'no-store' });
    if (response && response.status === 'success' && response.data) {
      return response.data;
    }
    return null;
  } catch (error) {
    // Safe fallback when backend is unreachable or returns non-200
    return null;
  }
}

export async function uploadUserAvatar(file: File): Promise<string> {
  if (file.size > 5 * 1024 * 1024) {
    throw new Error('Dung lượng ảnh đại diện vượt quá giới hạn tối đa 5MB.')
  }
  const formData = new FormData();
  formData.append('file', file);
  const res = await apiFetch('/users/me/avatar', {
    method: 'POST',
    body: formData,
  });
  return res.data?.avatarUrl || res.avatarUrl;
}

export interface FaqChatSource {
  id: string
  question: string
  category: string
}

export interface FaqChatResponse {
  answer: string
  sources?: FaqChatSource[]
}

export async function sendFaqChatMessage(message: string): Promise<FaqChatResponse> {
  const res = await apiFetch('/chat/faq', {
    method: 'POST',
    body: JSON.stringify({ message }),
  })
  if (res && res.success && res.data) {
    return res.data
  }
  throw new Error(res?.error || 'Không nhận được phản hồi từ hệ thống.')
}

export interface MobileUploadSessionResponse {
  sessionId: string
  uploadType: 'ocr' | 'diagram'
  expiresIn: number
}

export async function createMobileUploadSession(
  uploadType: 'ocr' | 'diagram' = 'ocr'
): Promise<MobileUploadSessionResponse> {
  const res = await apiFetch('/mobile-upload/sessions', {
    method: 'POST',
    body: JSON.stringify({ uploadType }),
  })
  if (!res?.sessionId) {
    throw new Error(res?.error || 'Không thể khởi tạo phiên tải ảnh từ điện thoại.')
  }
  return res
}




