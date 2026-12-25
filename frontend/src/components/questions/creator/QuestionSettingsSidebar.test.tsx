import { render, screen } from '@testing-library/react'
import { describe, it, expect } from 'vitest'
import QuestionSettingsSidebar from './QuestionSettingsSidebar'

describe('QuestionSettingsSidebar Component', () => {
  it('renders settings fields without Tham khảo reference input', () => {
    render(<QuestionSettingsSidebar currentQuestion={{ grade: 8, cate: 'practice' } as any} />)
    expect(screen.getByText('Thiết lập câu hỏi')).toBeInTheDocument()
    expect(screen.getByText('Phân loại')).toBeInTheDocument()
    expect(screen.queryByText('Tham khảo')).not.toBeInTheDocument()
    expect(screen.queryByText('Tên Sách')).not.toBeInTheDocument()
    expect(screen.queryByText('Link Drive')).not.toBeInTheDocument()
    expect(screen.getByText('Khối lớp')).toBeInTheDocument()
    expect(screen.getByText('Chuyên đề')).toBeInTheDocument()
    expect(screen.getByText('Độ khó')).toBeInTheDocument()
    expect(screen.getByText('Thẻ (Tags)')).toBeInTheDocument()
  })

  it('renders smart process hint', () => {
    render(<QuestionSettingsSidebar />)
    expect(screen.getByText('Quy trình thông minh')).toBeInTheDocument()
  })
})
