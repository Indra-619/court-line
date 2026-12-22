// Maps a court's free-text type to one of the drawings we have.
export const courtKind = (type) => {
  const value = (type || '').toLowerCase()
  if (value.includes('badminton') || value.includes('bulu')) return 'badminton'
  if (value.includes('basket')) return 'basket'
  return 'futsal'
}
