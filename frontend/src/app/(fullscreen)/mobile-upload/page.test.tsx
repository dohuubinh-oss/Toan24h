import React from 'react'
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import MobileUploadPage from './page'

let mockSearchParams = new URLSearchParams('session=srv-123&type=diagram')

vi.mock('next/navigation', () => ({
  useSearchParams: () => mockSearchParams,
}))

describe('MobileUploadPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockSearchParams = new URLSearchParams('session=srv-123&type=diagram')
    global.URL.createObjectURL = vi.fn().mockReturnValue('blob:mock-preview')
    global.URL.revokeObjectURL = vi.fn()
    vi.stubGlobal(
      'Image',
      class MockImage {
        onload: (() => void) | null = null
        onerror: (() => void) | null = null
        set src(_val: string) {
          queueMicrotask(() => {
            if (this.onerror) this.onerror()
          })
        }
      }
    )
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('forwards type=diagram query parameter when uploading diagram image', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ message: 'ok', diagramUrl: '/uploads/temp/srv-123_diagram.jpg', uploadType: 'diagram' }),
    })
    global.fetch = fetchMock as any

    const { container } = render(<MobileUploadPage />)

    expect(screen.getByRole('heading', { name: 'Chụp ảnh hình vẽ' })).toBeInTheDocument()

    const input = container.querySelector('#mobile-camera-input') as HTMLInputElement
    const file = new File(['img-bytes'], 'diagram.jpg', { type: 'image/jpeg' })
    fireEvent.change(input, { target: { files: [file] } })

    const submitBtn = screen.getByRole('button', { name: /Gửi.*lên máy tính/i })
    await waitFor(() => expect(submitBtn).not.toBeDisabled())
    fireEvent.click(submitBtn)

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringMatching(/\/mobile-upload\/srv-123\?type=diagram$/),
        expect.objectContaining({ method: 'POST' })
      )
    })

    expect(await screen.findByText(/Gửi thành công!/i)).toBeInTheDocument()
  })

  it('forwards type=ocr query parameter by default', async () => {
    mockSearchParams = new URLSearchParams('session=srv-456')
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ message: 'ok', text: 'x = 1', pageCount: 1 }),
    })
    global.fetch = fetchMock as any

    const { container } = render(<MobileUploadPage />)

    const input = container.querySelector('#mobile-camera-input') as HTMLInputElement
    const file = new File(['img-bytes'], 'page1.jpg', { type: 'image/jpeg' })
    fireEvent.change(input, { target: { files: [file] } })

    const submitBtn = screen.getByRole('button', { name: /Gửi.*lên máy tính/i })
    await waitFor(() => expect(submitBtn).not.toBeDisabled())
    fireEvent.click(submitBtn)

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringMatching(/\/mobile-upload\/srv-456\?type=ocr$/),
        expect.objectContaining({ method: 'POST' })
      )
    })
  })

  it('displays server error when session does not exist or expired', async () => {
    mockSearchParams = new URLSearchParams('session=expired-session')
    const fetchMock = vi.fn().mockResolvedValue({
      ok: false,
      status: 404,
      json: async () => ({ error: 'Phiên làm việc không tồn tại hoặc đã hết hạn (10 phút).' }),
    })
    global.fetch = fetchMock as any

    const { container } = render(<MobileUploadPage />)

    const input = container.querySelector('#mobile-camera-input') as HTMLInputElement
    const file = new File(['img-bytes'], 'page1.jpg', { type: 'image/jpeg' })
    fireEvent.change(input, { target: { files: [file] } })

    const submitBtn = screen.getByRole('button', { name: /Gửi.*lên máy tính/i })
    await waitFor(() => expect(submitBtn).not.toBeDisabled())
    fireEvent.click(submitBtn)

    expect(
      await screen.findByText(/Phiên làm việc không tồn tại hoặc đã hết hạn/i)
    ).toBeInTheDocument()
  })
})
