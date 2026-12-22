<template>
  <div>
    <section class="banner">
      <div class="container banner-content">
        <div>
          <h1>Book a court.<br />Go play.</h1>
          <p>Futsal, badminton and basketball, open daily 06:00–23:00.</p>
        </div>
        <div class="banner-art" aria-hidden="true">
          <CourtArt type="futsal" />
        </div>
      </div>
    </section>

    <section class="courts-section">
      <div class="container">
        <div class="section-header">
          <h2>Pick your court</h2>
          <div v-if="sports.length > 1" class="filters" role="group" aria-label="Filter by sport">
            <button
              v-for="name in ['All', ...sports]"
              :key="name"
              type="button"
              class="chip"
              :class="{ 'chip-active': sport === name }"
              :aria-pressed="sport === name"
              @click="sport = name"
            >
              {{ name }}
            </button>
          </div>
        </div>

        <div v-if="loading" class="loading-container">
          <div class="spinner"></div>
          <p>Loading courts...</p>
        </div>

        <div v-else-if="loadError" class="empty-state">
          <p>We couldn't load courts right now. Please try again later.</p>
        </div>
        <div v-else-if="courts.length === 0" class="empty-state">
          <p>No courts available at the moment.</p>
        </div>

        <div v-else class="grid grid-cols-3">
          <CourtCard v-for="court in visibleCourts" :key="court.id" :court="court" />
        </div>
      </div>
    </section>
  </div>
</template>

<script setup>
const config = useRuntimeConfig()
const apiBase = (import.meta.server && config.apiBaseServer) || config.public.apiBase

// Fetch every page of courts. The backend caps each page at 100.
const fetchAllCourts = async () => {
  const all = []
  for (let offset = 0; ; offset += 100) {
    const page = await $fetch(`${apiBase}/api/courts?limit=100&offset=${offset}`)
    const data = page.data || []
    all.push(...data)
    if (data.length < 100) break
  }
  return all
}

// useAsyncData keeps the result in the Nuxt payload, so returning to this
// page reuses it instead of refetching every page of courts. The cache lives
// until a full reload.
const { data: courtsData, pending, error } = await useAsyncData('home-courts', fetchAllCourts, {
  getCachedData: (key, nuxtApp) => nuxtApp.payload.data[key] ?? nuxtApp.static.data[key],
})

const courts = computed(() => courtsData.value ?? [])
const loading = pending

const sport = ref('All')
const sports = computed(() => [...new Set(courts.value.map((c) => c.type))].sort())
const visibleCourts = computed(() =>
  sport.value === 'All' ? courts.value : courts.value.filter((c) => c.type === sport.value)
)
// Show an explicit error instead of invented courts that users could try to book.
const loadError = computed(() => !!error.value)
</script>

<style scoped>
.banner {
  background: #12281d;
  color: #ffffff;
  padding: 2.5rem 0;
}

.banner-content {
  display: grid;
  grid-template-columns: 1fr 420px;
  gap: 2rem;
  align-items: center;
}

.banner h1 {
  font-size: clamp(2.25rem, 6vw, 4rem);
  font-weight: 800;
  letter-spacing: -0.02em;
  line-height: 1.02;
  margin-bottom: 0.75rem;
}

.banner p {
  color: #c4d8cc;
  font-size: 1.05rem;
}

.banner-art {
  aspect-ratio: 16 / 9;
  border-radius: 14px;
  overflow: hidden;
  transform: rotate(-3deg);
}

.courts-section {
  padding: 2rem 0 4rem;
}

.section-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.75rem;
  margin-bottom: 1.5rem;
}

.section-header h2 {
  font-size: 1.5rem;
}

.filters {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
}

.chip {
  padding: 0.4rem 0.9rem;
  border: 1px solid var(--color-border);
  border-radius: 999px;
  background: var(--color-surface);
  color: var(--color-text);
  font: inherit;
  font-size: 0.875rem;
  cursor: pointer;
}

.chip-active {
  background: var(--color-primary);
  border-color: var(--color-primary);
  color: #ffffff;
}

@media (max-width: 800px) {
  .banner-content {
    grid-template-columns: 1fr;
  }
}

.loading-container {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1rem;
  padding: 3rem;
}

.empty-state {
  text-align: center;
  padding: 3rem;
  color: var(--color-text-muted);
}
</style>
