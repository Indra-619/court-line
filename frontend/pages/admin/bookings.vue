<template>
  <div class="admin-page">
    <div class="container">
      <h1 class="page-title">Admin dashboard</h1>
      <p class="page-subtitle">See which courts are busiest and who booked them</p>

      <div v-if="!authReady" class="loading-container">
        <div class="spinner"></div>
      </div>

      <div v-else-if="!isLoggedIn" class="empty-state">
        <p>Please sign in to access the admin dashboard.</p>
        <button @click="loginWithGoogle" class="btn btn-primary">Sign in with Google</button>
      </div>

      <div v-else-if="user?.role !== 'admin'" class="empty-state">
        <p>This area is for administrators only.</p>
        <NuxtLink to="/" class="btn btn-secondary">Back to Home</NuxtLink>
      </div>

      <div v-else-if="loading" class="loading-container">
        <div class="spinner"></div>
        <p>Loading bookings...</p>
      </div>

      <div v-else-if="error" class="error-state">{{ error }}</div>

      <template v-else>
      <section class="export">
        <h2 class="section-title">Download report</h2>
        <p class="section-note">
          Excel file with a court summary and every booking. Leave the dates empty for all time.
          For Google Sheets, upload the file to Google Drive and open it with Sheets.
        </p>
        <div class="export-row">
          <label>From <input v-model="range.from" type="date" class="form-input" /></label>
          <label>To <input v-model="range.to" type="date" class="form-input" /></label>
          <button type="button" class="btn btn-primary" :disabled="exporting" @click="downloadReport">
            {{ exporting ? 'Preparing...' : 'Download Excel' }}
          </button>
        </div>
        <p v-if="exportError" class="export-error" role="alert">{{ exportError }}</p>
      </section>

      <section class="popular">
        <h2 class="section-title">Most booked courts</h2>
        <p class="section-note">All time, not counting cancelled bookings. Select a court to see who booked it.</p>

        <ol class="rank-list">
          <li v-for="(row, index) in courtStats" :key="row.id">
            <button
              type="button"
              class="rank-row"
              :class="{ 'rank-active': selectedCourt === row.id }"
              :aria-pressed="selectedCourt === row.id"
              @click="selectCourt(row.id)"
            >
              <span class="rank-number">{{ index + 1 }}</span>
              <span class="rank-name">{{ row.name }}</span>
              <span class="rank-bar"><span :style="{ width: `${row.share}%` }"></span></span>
              <span class="rank-count">{{ row.count }} {{ row.count === 1 ? 'booking' : 'bookings' }}</span>
              <span class="rank-meta">{{ formatHours(row.hours) }} h · Rp {{ formatPrice(row.value) }}</span>
            </button>
          </li>
        </ol>
      </section>

      <section>
        <div class="list-header">
          <h2 class="section-title">
            {{ selectedCourt ? `Bookings for ${courtName(selectedCourt)}` : 'All bookings' }}
          </h2>
          <button v-if="selectedCourt" type="button" class="btn btn-secondary btn-sm" @click="selectCourt('')">
            Show all courts
          </button>
        </div>

        <div v-if="selectedCourt && customers.length" class="customers">
          <span class="customers-label">Who booked:</span>
          <span v-for="customer in customers" :key="customer.key" class="customer-chip">
            {{ customer.name }} · {{ customer.phone }} <strong>{{ customer.count }}×</strong>
          </span>
        </div>

        <p v-if="filtered.length === 0" class="section-note">No bookings for this court yet.</p>

        <div v-else class="admin-table-wrap">
        <table class="admin-table">
          <thead>
            <tr>
              <th>Customer</th>
              <th>Court</th>
              <th>Date</th>
              <th>Time</th>
              <th>Total</th>
              <th>Status</th>
              <th>Actions</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="booking in visible" :key="booking.id">
              <td>
                <div class="customer-name">{{ booking.customerName }}</div>
                <div class="customer-phone">{{ booking.customerPhone }}</div>
              </td>
              <td>{{ courtName(booking.courtId) }}</td>
              <td>{{ formatDate(booking.date) }}</td>
              <td>{{ booking.startTime }} - {{ booking.endTime }}</td>
              <td>Rp {{ formatPrice(booking.totalPrice) }}</td>
              <td>
                <span :class="['status-badge', `status-${booking.status}`]">{{ booking.status }}</span>
              </td>
              <td class="actions-cell">
                <button
                  v-if="booking.status === 'pending'"
                  class="btn btn-action btn-confirm"
                  :disabled="busyId === booking.id"
                  @click="setStatus(booking, 'confirmed')"
                >Confirm</button>
                <button
                  v-if="booking.status === 'pending' || booking.status === 'confirmed'"
                  class="btn btn-action btn-complete"
                  :disabled="busyId === booking.id"
                  @click="setStatus(booking, 'completed')"
                >Complete</button>
                <button
                  v-if="booking.status === 'pending' || booking.status === 'confirmed'"
                  class="btn-action btn-reject"
                  :disabled="busyId === booking.id"
                  @click="setStatus(booking, 'cancelled')"
                >
                  Reject
                </button>
                <span v-if="booking.status === 'cancelled' || booking.status === 'completed'" class="muted">—</span>
              </td>
            </tr>
          </tbody>
        </table>

        <div class="pager">
          <button class="btn btn-secondary btn-sm" :disabled="offset === 0" @click="prevPage">Previous</button>
          <span class="pager-info">{{ offset + 1 }}–{{ offset + visible.length }} of {{ filtered.length }}</span>
          <button class="btn btn-secondary btn-sm" :disabled="offset + limit >= filtered.length" @click="nextPage">Next</button>
        </div>
        </div>
      </section>
      </template>

      <div v-if="actionMessage" :class="['action-message', `action-${actionMessage.type}`]">
        {{ actionMessage.text }}
      </div>
    </div>
  </div>
</template>

<script setup>
const config = useRuntimeConfig()
const { isLoggedIn, authReady, user, loginWithGoogle, authFetch } = useAuth()

const bookings = ref([])
const courts = ref({})
const loading = ref(true)
const error = ref('')
const busyId = ref('')
const actionMessage = ref(null)
const limit = 50
const offset = ref(0)

const selectedCourt = ref('')

const range = ref({ from: '', to: '' })
const exporting = ref(false)
const exportError = ref('')

const downloadReport = async () => {
  exportError.value = ''
  const { from, to } = range.value
  if (from && to && from > to) {
    exportError.value = 'The start date must not be after the end date.'
    return
  }
  exporting.value = true
  try {
    const query = new URLSearchParams()
    if (from) query.set('from', from)
    if (to) query.set('to', to)
    const file = await authFetch(`${config.public.apiBase}/api/admin/reports/bookings.xlsx?${query}`, {
      responseType: 'blob'
    })
    const link = document.createElement('a')
    link.href = URL.createObjectURL(file)
    link.download = `courtline-report${from ? `-from-${from}` : ''}${to ? `-to-${to}` : ''}.xlsx`
    link.click()
    setTimeout(() => URL.revokeObjectURL(link.href), 1000)
  } catch {
    exportError.value = 'Could not create the report. Please try again.'
  } finally {
    exporting.value = false
  }
}

const formatHours = (hours) => new Intl.NumberFormat('id-ID', { maximumFractionDigits: 1 }).format(hours)
const toMinutes = (clock) => {
  const [h, m] = clock.split(':').map(Number)
  return h * 60 + m
}

// Every court, busiest first, including those nobody has booked yet.
const courtStats = computed(() => {
  const rows = new Map(
    Object.values(courts.value).map((c) => [c.id, { id: c.id, name: c.name, count: 0, hours: 0, value: 0 }])
  )
  for (const b of bookings.value) {
    if (!rows.has(b.courtId)) {
      rows.set(b.courtId, { id: b.courtId, name: courtName(b.courtId), count: 0, hours: 0, value: 0 })
    }
    if (b.status === 'cancelled') continue
    const row = rows.get(b.courtId)
    row.count += 1
    row.hours += (toMinutes(b.endTime) - toMinutes(b.startTime)) / 60
    row.value += b.totalPrice
  }
  const list = [...rows.values()].sort((a, b) => b.count - a.count || a.name.localeCompare(b.name))
  const top = Math.max(1, ...list.map((r) => r.count))
  return list.map((r) => ({ ...r, share: (r.count / top) * 100 }))
})

const filtered = computed(() =>
  selectedCourt.value ? bookings.value.filter((b) => b.courtId === selectedCourt.value) : bookings.value
)
const visible = computed(() => filtered.value.slice(offset.value, offset.value + limit))

// People who booked the selected court, most frequent first. The phone number
// tells apart two customers who share a name.
const customers = computed(() => {
  const people = new Map()
  for (const b of filtered.value) {
    if (b.status === 'cancelled') continue
    const key = `${b.customerName}|${b.customerPhone}`
    const person = people.get(key) || { key, name: b.customerName, phone: b.customerPhone, count: 0 }
    person.count += 1
    people.set(key, person)
  }
  return [...people.values()].sort((a, b) => b.count - a.count || a.name.localeCompare(b.name))
})

const selectCourt = (id) => {
  selectedCourt.value = selectedCourt.value === id ? '' : id
  offset.value = 0
}

const formatPrice = (price) => new Intl.NumberFormat('id-ID').format(price)

const formatDate = (dateStr) => {
  const date = new Date(dateStr)
  return date.toLocaleDateString('id-ID', { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' })
}

const courtName = (courtId) => courts.value[courtId]?.name || courtId

const fetchCourts = async () => {
  try {
    const response = await $fetch(`${config.public.apiBase}/api/courts?limit=100`)
    for (const court of response.data || []) {
      courts.value[court.id] = court
    }
  } catch {
    // names fall back to raw ids
  }
}

// The statistics need every booking, so read all pages (the API caps one at 100).
const fetchBookings = async () => {
  loading.value = true
  error.value = ''
  try {
    const all = []
    for (let from = 0; ; from += 100) {
      const response = await authFetch(`${config.public.apiBase}/api/admin/bookings?limit=100&offset=${from}`)
      const data = response.data || []
      all.push(...data)
      if (data.length < 100) break
    }
    bookings.value = all
  } catch (err) {
    error.value = err?.data?.error || 'Failed to load bookings (admin access required).'
    bookings.value = []
  } finally {
    loading.value = false
  }
}

const setStatus = async (booking, status) => {
  if (status === 'cancelled' && !confirm(`Reject the booking for ${booking.customerName}?`)) return
  busyId.value = booking.id
  actionMessage.value = null
  try {
    await authFetch(`${config.public.apiBase}/api/admin/bookings/${booking.id}/status`, {
      method: 'PATCH',
      body: { status }
    })
    booking.status = status
    actionMessage.value = { type: 'success', text: `Booking marked ${status}.` }
  } catch (err) {
    actionMessage.value = { type: 'error', text: err?.data?.error || 'Failed to update status' }
  } finally {
    busyId.value = ''
  }
}

const prevPage = () => {
  offset.value = Math.max(0, offset.value - limit)
}

const nextPage = () => {
  offset.value += limit
}

const loadDashboard = async () => {
  if (isLoggedIn.value && user.value?.role === 'admin') {
    await Promise.all([fetchCourts(), fetchBookings()])
  } else {
    loading.value = false
  }
}

watch(authReady, (ready) => {
  if (ready) loadDashboard()
}, { immediate: true })
</script>

<style scoped>
.export {
  margin-bottom: 2rem;
  padding: 1rem;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
}

.export-row {
  display: flex;
  flex-wrap: wrap;
  align-items: end;
  gap: 0.75rem;
  font-size: 0.85rem;
}

.export-row .form-input {
  display: block;
  width: auto;
}

.export-error {
  margin-top: 0.5rem;
  color: var(--color-error);
  font-size: 0.875rem;
}

.section-title {
  font-size: 1.25rem;
}

.section-note {
  color: var(--color-text-muted);
  font-size: 0.875rem;
  margin: 0.25rem 0 0.75rem;
}

.popular {
  margin-bottom: 2.5rem;
}

.rank-list {
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.rank-row {
  display: grid;
  grid-template-columns: 1.5rem minmax(8rem, 14rem) 1fr 7rem 12rem;
  align-items: center;
  gap: 1rem;
  width: 100%;
  padding: 0.75rem 1rem;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  color: var(--color-text);
  font: inherit;
  font-size: 0.9rem;
  text-align: left;
  cursor: pointer;
}

.rank-row:hover,
.rank-active {
  border-color: var(--color-primary);
}

.rank-active {
  box-shadow: inset 4px 0 0 var(--color-primary);
}

.rank-number,
.rank-meta {
  color: var(--color-text-muted);
}

.rank-name,
.rank-count {
  font-weight: 600;
}

.rank-bar {
  height: 10px;
  border-radius: 999px;
  background: var(--color-surface-light);
  overflow: hidden;
}

.rank-bar span {
  display: block;
  height: 100%;
  background: var(--color-primary);
}

.list-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 1rem;
  margin-bottom: 0.75rem;
}

.customers {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  margin-bottom: 1rem;
  font-size: 0.875rem;
}

.customers-label {
  color: var(--color-text-muted);
}

.customer-chip {
  padding: 0.3rem 0.75rem;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: 999px;
}

@media (max-width: 800px) {
  .rank-row {
    grid-template-columns: 1.5rem 1fr auto;
    gap: 0.25rem 0.75rem;
  }

  .rank-bar,
  .rank-meta {
    grid-column: 2 / -1;
  }
}

.admin-page {
  padding-top: 2rem;
  padding-bottom: 4rem;
  min-height: 100vh;
}

.page-title {
  font-size: 1.75rem;
  margin-bottom: 0.25rem;
}

.page-subtitle {
  color: var(--color-text-muted);
  margin-bottom: 2rem;
}

.admin-table-wrap {
  overflow-x: auto;
}

.admin-table {
  width: 100%;
  border-collapse: collapse;
  background: var(--color-surface);
  border-radius: var(--radius-lg);
  overflow: hidden;
}

.admin-table th,
.admin-table td {
  padding: 0.9rem 1rem;
  text-align: left;
  font-size: 0.9rem;
  border-bottom: 1px solid var(--color-surface-light);
}

.admin-table th {
  color: var(--color-text-muted);
  font-size: 0.75rem;
  text-transform: uppercase;
  letter-spacing: 0.05em;
}

.customer-name {
  font-weight: 600;
}

.customer-phone {
  color: var(--color-text-muted);
  font-size: 0.8rem;
}

.status-badge {
  padding: 0.25rem 0.6rem;
  border-radius: var(--radius-md);
  font-size: 0.75rem;
  font-weight: 600;
  text-transform: uppercase;
}

.status-pending { background: rgba(245, 158, 11, 0.2); color: #8a5800; }
.status-confirmed { background: rgba(34, 197, 94, 0.2); color: #1d6b45; }
.status-cancelled { background: rgba(239, 68, 68, 0.2); color: #b3261e; }
.status-completed { background: rgba(99, 102, 241, 0.2); color: #3b4a8c; }

/* Stays a table cell so its row border lines up with the others. */
.actions-cell {
  white-space: nowrap;
}

.actions-cell .btn-action {
  margin-right: 0.5rem;
}

.btn-action {
  padding: 0.35rem 0.8rem;
  font-size: 0.8rem;
  border-radius: var(--radius-md);
  border: 1px solid transparent;
  cursor: pointer;
}

.btn-confirm {
  background: rgba(34, 197, 94, 0.15);
  color: #1d6b45;
  border-color: rgba(34, 197, 94, 0.4);
}

.btn-complete {
  background: rgba(99, 102, 241, 0.15);
  color: #3b4a8c;
  border-color: rgba(99, 102, 241, 0.4);
}

.btn-reject {
  color: var(--color-error);
  border-color: var(--color-border);
  background: var(--color-surface);
}

.btn-action:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.muted {
  color: var(--color-text-muted);
}

.pager {
  display: flex;
  align-items: center;
  gap: 1rem;
  margin-top: 1.5rem;
}

.pager-info {
  color: var(--color-text-muted);
  font-size: 0.85rem;
}

.btn-sm {
  padding: 0.4rem 0.9rem;
  font-size: 0.8rem;
}

.action-message {
  margin-top: 1.5rem;
  padding: 0.9rem 1.2rem;
  border-radius: var(--radius-md);
  font-size: 0.9rem;
}

.action-success { background: rgba(34, 197, 94, 0.15); color: #1d6b45; }
.action-error { background: rgba(239, 68, 68, 0.15); color: #b3261e; }

.loading-container,
.empty-state,
.error-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 4rem 2rem;
  text-align: center;
}

.error-state {
  color: #b3261e;
}

.spinner {
  width: 48px;
  height: 48px;
  border: 3px solid var(--color-surface-light);
  border-top-color: var(--color-primary);
  border-radius: 50%;
  animation: spin 1s linear infinite;
  margin-bottom: 1rem;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}
</style>