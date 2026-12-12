import { render, screen, fireEvent, waitFor, act } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import ProfilePage from './page'
import * as api from '@/lib/api'
import { toast } from '@/components/ui/ToastProvider'

const mockPush = vi.fn()
vi.mock('next/navigation', () => ({
  useRouter: vi.fn(() => ({
    push: mockPush,
  })),
}))

vi.mock('@/lib/api', () => ({
  apiFetch: vi.fn(),
  uploadUserAvatar: vi.fn(),
}))

vi.mock('@/components/ui/ToastProvider', () => ({
  toast: {
    error: vi.fn(),
    success: vi.fn(),
    info: vi.fn(),
    warning: vi.fn(),
  },
  useToast: () => ({
    error: vi.fn(),
    success: vi.fn(),
    info: vi.fn(),
    warning: vi.fn(),
  }),
  ToastProvider: ({ children }: any) => <>{children}</>,
}))

// Mock window.confirm
global.confirm = vi.fn(() => true)

// Mock navigator.clipboard
Object.assign(navigator, {
  clipboard: {
    writeText: vi.fn().mockResolvedValue(undefined),
  },
})

describe('ProfilePage Component - Dual Telegram', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
  })

  it('renders dual Telegram linking cards when neither is linked', async () => {
    const mockUser = {
      id: 'user-123',
      email: 'student@example.com',
      fullName: 'Nguyễn Văn A',
      role: 'student',
      grade: '9',
      points: 150,
      telegramId: null,
      telegramId2: null,
    }

    vi.mocked(api.apiFetch).mockResolvedValueOnce({
      data: mockUser,
    } as any)

    render(<ProfilePage />)

    await waitFor(() => {
      expect(screen.getByText('Telegram 1 (Học sinh)')).toBeInTheDocument()
      expect(screen.getByText('Telegram 2 (Phụ huynh)')).toBeInTheDocument()
      expect(screen.getByRole('button', { name: /Liên kết Telegram Học sinh/i })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: /Liên kết Telegram Phụ huynh/i })).toBeInTheDocument()
    })
  })

  it('displays connected info for both slots and allows unlinking', async () => {
    const mockUser = {
      id: 'user-123',
      email: 'student@example.com',
      fullName: 'Nguyễn Văn A',
      role: 'student',
      grade: '9',
      points: 150,
      telegramId: 111222,
      telegramUsername: 'student_tg',
      telegramId2: 333444,
      telegramUsername2: 'parent_tg',
    }

    vi.mocked(api.apiFetch).mockResolvedValueOnce({
      data: mockUser,
    } as any)

    render(<ProfilePage />)

    await waitFor(() => {
      expect(screen.getByText('@student_tg')).toBeInTheDocument()
      expect(screen.getByText('@parent_tg')).toBeInTheDocument()
    })

    // Unlink slot 2 (Parent)
    vi.mocked(api.apiFetch).mockResolvedValueOnce({
      message: 'Hủy liên kết thành công',
      slot: 2,
    } as any)
    vi.mocked(api.apiFetch).mockResolvedValueOnce({
      data: { ...mockUser, telegramId2: null, telegramUsername2: null },
    } as any)

    const unlinkBtns = screen.getAllByTitle(/Hủy liên kết Telegram/i)
    expect(unlinkBtns.length).toBe(2)

    fireEvent.click(unlinkBtns[1]) // Slot 2

    await waitFor(() => {
      expect(api.apiFetch).toHaveBeenCalledWith('/users/me/unlink-telegram', {
        method: 'POST',
        body: JSON.stringify({ slot: 2 }),
      })
    })
  })
})

describe('ProfilePage Component - Grade Badge', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
  })

  it('renders grade badge and opens contact modal when clicked', async () => {
    const mockStudent = {
      id: 'student-grade5',
      email: 'grade5@example.com',
      fullName: 'Học sinh Lớp 5',
      role: 'student',
      grade: '5',
      points: 50,
    }

    vi.mocked(api.apiFetch).mockResolvedValueOnce({
      data: mockStudent,
    } as any)

    render(<ProfilePage />)

    await waitFor(() => {
      expect(screen.queryByRole('combobox')).not.toBeInTheDocument()
      expect(screen.getAllByText('Lớp 5').length).toBeGreaterThanOrEqual(1)
    })

    // Click grade badge to open contact modal
    const gradeBtn = screen.getByRole('button', { name: 'Lớp 5' })
    await act(async () => {
      fireEvent.click(gradeBtn)
    })

    expect(screen.getByRole('heading', { name: /Yêu cầu Đổi Khối lớp/i })).toBeInTheDocument()
    expect(screen.getByText(/@toan6789_admin/i)).toBeInTheDocument()
  })
})

describe('ProfilePage Component - Permanent Account Deletion', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
  })

  it('renders Danger Zone with "Yêu cầu xóa tài khoản vĩnh viễn" button', async () => {
    const mockUser = {
      id: 'user-delete-1',
      email: 'delete_me@example.com',
      fullName: 'Người Dùng Sắp Xóa',
      role: 'student',
      grade: '8',
    }

    vi.mocked(api.apiFetch).mockResolvedValueOnce({
      data: mockUser,
    } as any)

    render(<ProfilePage />)

    await waitFor(() => {
      expect(screen.getByText('Khu vực nguy hiểm')).toBeInTheDocument()
      expect(screen.getByRole('button', { name: /Yêu cầu xóa tài khoản vĩnh viễn/i })).toBeInTheDocument()
    })
  })

  it('opens confirm modal and calls delete account API when confirmed', async () => {
    const mockUser = {
      id: 'user-delete-1',
      email: 'delete_me@example.com',
      fullName: 'Người Dùng Sắp Xóa',
      role: 'student',
      grade: '8',
    }

    // 1. Initial user profile load
    vi.mocked(api.apiFetch).mockResolvedValueOnce({
      data: mockUser,
    } as any)

    render(<ProfilePage />)

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /Yêu cầu xóa tài khoản vĩnh viễn/i })).toBeInTheDocument()
    })

    // Click delete request button
    const deleteBtn = screen.getByRole('button', { name: /Yêu cầu xóa tài khoản vĩnh viễn/i })
    await act(async () => {
      fireEvent.click(deleteBtn)
    })

    // Expect modal with title and warning description
    expect(screen.getAllByText('Yêu cầu xóa tài khoản vĩnh viễn').length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText(/Thao tác này là xóa vật lý \(Hard delete\) và không thể khôi phục\./i)).toBeInTheDocument()

    // 2. DELETE /users/me response
    vi.mocked(api.apiFetch).mockResolvedValueOnce({
      message: 'Tài khoản và toàn bộ dữ liệu của bạn đã được xóa vĩnh viễn.',
    } as any)

    // Click confirm button
    const confirmBtn = screen.getByRole('button', { name: /Xác nhận xóa vĩnh viễn/i })
    await act(async () => {
      fireEvent.click(confirmBtn)
    })

    await waitFor(() => {
      expect(api.apiFetch).toHaveBeenCalledWith('/users/me', {
        method: 'DELETE',
      })
      expect(toast.success).toHaveBeenCalledWith(expect.stringContaining('Tài khoản và toàn bộ dữ liệu của bạn đã được xóa vĩnh viễn.'))
      expect(mockPush).toHaveBeenCalledWith('/login?deleted=true')
    })
  })
})
