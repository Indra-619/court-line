// Only allow same-origin relative paths after login: exactly one leading
// slash, rejecting protocol-relative ('//host'), backslash ('/\host') and
// absolute URLs. Anything else falls back to the home page.
export const sanitizeRedirect = (value: unknown): string => {
  if (typeof value !== 'string') return '/'
  if (!value.startsWith('/') || value.startsWith('//') || value.startsWith('/\\')) return '/'
  return value
}
