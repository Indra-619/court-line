import { describe, expect, it } from 'vitest'
import { sanitizeRedirect } from '../utils/redirect'

describe('sanitizeRedirect', () => {
  it('keeps same-origin relative paths', () => {
    expect(sanitizeRedirect('/bookings')).toBe('/bookings')
    expect(sanitizeRedirect('/courts/123?tab=info')).toBe('/courts/123?tab=info')
  })

  it('rejects protocol-relative URLs', () => {
    expect(sanitizeRedirect('//evil.example')).toBe('/')
  })

  it('rejects backslash tricks that browsers normalise to a host', () => {
    expect(sanitizeRedirect('/\\evil.example')).toBe('/')
  })

  it('rejects absolute and scheme URLs', () => {
    expect(sanitizeRedirect('https://evil.example')).toBe('/')
    expect(sanitizeRedirect('javascript:alert(1)')).toBe('/')
  })

  it('rejects paths without a leading slash and non-string input', () => {
    expect(sanitizeRedirect('bookings')).toBe('/')
    expect(sanitizeRedirect(undefined)).toBe('/')
    expect(sanitizeRedirect(['/bookings'])).toBe('/')
  })
})
