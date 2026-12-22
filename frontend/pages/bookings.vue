<template>
  <div class="bookings-page">
    <div class="container">
      <div class="page-header">
        <h1>My Bookings</h1>
        <p class="text-muted">Manage your court reservations</p>
      </div>

      <div v-if="loading" class="loading-container">
        <div class="spinner"></div>
        <p>Loading your bookings...</p>
      </div>

      <div v-else-if="!isLoggedIn" class="login-prompt">
        <p>Please login to view your bookings</p>
        <button @click="loginWithGoogle" class="btn btn-primary">Login with Google</button>
      </div>

      <div v-else-if="bookings.length === 0" class="empty-state">
        <span class="empty-icon">📅</span>
        <h2>No bookings yet</h2>
        <p>Start by booking your first court!</p>
        <NuxtLink to="/" class="btn btn-primary">Browse Courts</NuxtLink>
      </div>

      <div v-else class="bookings-list">
        <div v-for="booking in bookings" :key="booking.id" class="booking-card">
          <div class="booking-status" :class="`status-${booking.status}`">
            {{ formatStatus(booking.status) }}
          </div>
          <div class="booking-info">
            <h3>{{ booking.customerName }}</h3>
            <div class="booking-details">
              <p><strong>Date:</strong> {{ formatDate(booking.date) }}</p>
              <p><strong>Time:</strong> {{ booking.startTime }} - {{ booking.endTime }}</p>
              <p><strong>Phone:</strong> {{ booking.customerPhone }}</p>
            </div>
          </div>
          <div class="booking-price">
            <span class="price">Rp {{ formatPrice(booking.totalPrice) }}</span>
            <button
              v-if="canCancel(booking)"
              class="btn btn-danger btn-sm"
              :disabled="cancellingId === booking.id"
              @click="cancelBooking(booking)"
            >
              {{ cancellingId === booking.id ? 'Cancelling...' : 'Cancel' }}
            </button>
          </div>
        </div>
      </div>

      <div v-if="actionMessage" :class="['action-message', `action-${actionMessage.type}`]">
        {{ actionMessage.text }}
      </div>
    </div>
  </div>
</template>

<script setup>
const config = useRuntimeConfig()
const { isLoggedIn, authReady, loginWithGoogle, authFetch } = useAuth()

const bookings = ref([])
const loading = ref(true)
const cancellingId = ref('')
const actionMessage = ref(null)

const canCancel = (booking) => booking.status === 'pending' || booking.status === 'confirmed'

const cancelBooking = async (booking) => {
  if (!confirm(`Cancel booking on ${formatDate(booking.date)} ${booking.startTime}-${booking.endTime}?`)) return
  cancellingId.value = booking.id
  actionMessage.value = null
  try {
    await authFetch(`${config.public.apiBase}/api/bookings/${booking.id}`, { method: 'DELETE' })
    booking.status = 'cancelled'
    actionMessage.value = { type: 'success', text: 'Booking cancelled.' }
  } catch (error) {
    const msg = error?.data?.error || 'Failed to cancel booking'
    actionMessage.value = { type: 'error', text: msg }
  } finally {
    cancellingId.value = ''
  }
}

const formatPrice = (price) => {
  return new Intl.NumberFormat('id-ID').format(price)
}

const formatDate = (dateStr) => {
  return new Date(dateStr).toLocaleDateString('id-ID', {
    weekday: 'long',
    year: 'numeric',
    month: 'long',
    day: 'numeric'
  })
}

const formatStatus = (status) => {
  const statusMap = {
    pending: 'Pending',
    confirmed: 'Confirmed',
    cancelled: 'Cancelled',
    completed: 'Completed'
  }
  return statusMap[status] || status
}

const loadBookings = async () => {
  if (!isLoggedIn.value) {
    loading.value = false
    return
  }

  try {
    // Backend caps each page at 100; keep fetching until a short page.
    const all = []
    for (let offset = 0; ; offset += 100) {
      const page = await authFetch(`${config.public.apiBase}/api/bookings?limit=100&offset=${offset}`)
      const data = page.data || []
      all.push(...data)
      if (data.length < 100) break
    }
    bookings.value = all
  } catch (error) {
    console.error('Failed to fetch bookings:', error)
  } finally {
    loading.value = false
  }
}

watch(authReady, (ready) => {
  if (ready) loadBookings()
}, { immediate: true })
</script>

<style scoped>
.bookings-page {
  padding: 2rem 0 4rem;
  min-height: 80vh;
}

.page-header {
  margin-bottom: 2rem;
}

.page-header h1 {
  margin-bottom: 0.5rem;
}

.loading-container,
.login-prompt,
.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1rem;
  padding: 4rem;
  text-align: center;
}

.empty-icon {
  font-size: 4rem;
}

.bookings-list {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.booking-card {
  display: grid;
  grid-template-columns: auto 1fr auto;
  gap: 1.5rem;
  align-items: center;
  background: var(--color-surface);
  padding: 1.5rem;
  border-radius: var(--radius-lg);
}

.booking-status {
  padding: 0.5rem 1rem;
  border-radius: var(--radius-md);
  font-weight: 600;
  font-size: 0.875rem;
  text-transform: uppercase;
}

.status-pending {
  background: rgba(245, 158, 11, 0.2);
  color: #f59e0b;
}

.status-confirmed {
  background: rgba(34, 197, 94, 0.2);
  color: #22c55e;
}

.status-cancelled {
  background: rgba(239, 68, 68, 0.2);
  color: #ef4444;
}

.status-completed {
  background: rgba(99, 102, 241, 0.2);
  color: #6366f1;
}

.booking-info h3 {
  margin-bottom: 0.5rem;
}

.booking-details {
  display: flex;
  gap: 2rem;
  color: var(--color-text-muted);
  font-size: 0.875rem;
}

.booking-details p {
  margin: 0;
}

.booking-price {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 0.75rem;
}

.btn-sm {
  padding: 0.4rem 0.9rem;
  font-size: 0.8rem;
}

.btn-danger {
  background: rgba(239, 68, 68, 0.15);
  color: #ef4444;
  border: 1px solid rgba(239, 68, 68, 0.4);
  border-radius: var(--radius-md);
  cursor: pointer;
  transition: background 0.2s;
}

.btn-danger:hover:not(:disabled) {
  background: rgba(239, 68, 68, 0.3);
}

.btn-danger:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.action-message {
  margin-top: 1.5rem;
  padding: 0.9rem 1.2rem;
  border-radius: var(--radius-md);
  font-size: 0.9rem;
}

.action-success {
  background: rgba(34, 197, 94, 0.15);
  color: #22c55e;
}

.action-error {
  background: rgba(239, 68, 68, 0.15);
  color: #ef4444;
}

@media (max-width: 768px) {
  .booking-card {
    grid-template-columns: 1fr;
  }
  
  .booking-details {
    flex-direction: column;
    gap: 0.25rem;
  }
}
</style>
