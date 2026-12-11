import { render, screen, fireEvent, act } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import PayOSPaymentModal, { PayOSPaymentData } from './PayOSPaymentModal'
import { apiFetch } from '@/lib/api'

const mockPush = vi.fn()
vi.mock('next/navigation', () => ({
  useRouter: () => ({
    push: mockPush,
  }),
}))

vi.mock('@/lib/api', () => ({
  apiFetch: vi.fn().mockResolvedValue([]),
}))

describe('PayOSPaymentModal', () => {
  const sampleData: PayOSPaymentData = {
    transactionId: 'tx-123456',
    orderCode: 1710900000000,
    amount: 450000,
    plan: '3_months',
    planName: 'Gói 3 Tháng',
    accountNumber: '99998888',
    accountName: 'TOAN6789 EDUCATION',
    content: 'TOAN6789 1710900000000',
    checkoutUrl: 'https://pay.payos.vn/web/test',
    qrCode: 'https://img.vietqr.io/image/MB-99998888-compact2.png',
  }

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('does not render when isOpen is false', () => {
    const { container } = render(
      <PayOSPaymentModal isOpen={false} onClose={vi.fn()} paymentData={sampleData} />
    )
    expect(container.firstChild).toBeNull()
  })

  it('renders payment details when open', () => {
    render(
      <PayOSPaymentModal isOpen={true} onClose={vi.fn()} paymentData={sampleData} />
    )
    expect(screen.getByText('Thanh Toán PayOS (VietQR)')).toBeInTheDocument()
    expect(screen.getByText('99998888')).toBeInTheDocument()
    expect(screen.getByText('TOAN6789 EDUCATION')).toBeInTheDocument()
    expect(screen.getByText(/450\.000\s*đ/)).toBeInTheDocument()
    expect(screen.getByText('TOAN6789 1710900000000')).toBeInTheDocument()
    expect(screen.getByText('Mở trang thanh toán PayOS')).toBeInTheDocument()
    expect(screen.getByText('Dịch vụ hỗ trợ giáo dục')).toBeInTheDocument()
    expect(screen.getByText('Miễn GTGT • Thuế TNCN 2%')).toBeInTheDocument()
    expect(screen.getByText(/Chấm bài tự động/i)).toBeInTheDocument()

    // Must NOT contain digital goods / software terms
    expect(screen.queryByText(/bán phần mềm/i)).not.toBeInTheDocument()
    expect(screen.queryByText(/tài liệu số/i)).not.toBeInTheDocument()
  })

  it('calls onClose when close button clicked', () => {
    const handleClose = vi.fn()
    render(
      <PayOSPaymentModal isOpen={true} onClose={handleClose} paymentData={sampleData} />
    )
    const closeBtn = screen.getByText('Đóng')
    fireEvent.click(closeBtn)
    expect(handleClose).toHaveBeenCalled()
  })

  it('refreshes auth JWT session when payment status becomes completed', async () => {
    vi.useFakeTimers()
    ;(apiFetch as any).mockImplementation((endpoint: string) => {
      if (endpoint.startsWith('/payments/status/')) {
        return Promise.resolve({ status: 'completed' })
      }
      return Promise.resolve({ message: 'Token refreshed successfully' })
    })

    render(
      <PayOSPaymentModal isOpen={true} onClose={vi.fn()} paymentData={sampleData} />
    )

    await act(async () => {
      await vi.advanceTimersByTimeAsync(2600)
    })

    expect(apiFetch).toHaveBeenCalledWith('/auth/refresh', {
      method: 'POST',
      url_is_refresh: true,
    })
    vi.useRealTimers()
  })
})
