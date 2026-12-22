<template>
  <NuxtLink :to="`/courts/${court.id}`" class="court-card card">
    <div class="card-image">
      <img v-if="court.imageUrl" :src="court.imageUrl" :alt="court.name" />
      <CourtArt v-else :type="court.type" />
      <span class="badge badge-primary">{{ court.type }}</span>
    </div>
    <div class="card-content">
      <h3 class="card-title">{{ court.name }}</h3>
      <p class="card-location">
        {{ court.location }}
      </p>
      <div class="card-footer">
        <div class="price">
          Rp {{ formatPrice(court.pricePerHour) }}
          <span class="price-unit">per hour</span>
        </div>
        <span v-if="!court.isAvailable" class="badge badge-warning">Unavailable</span>
      </div>
    </div>
  </NuxtLink>
</template>

<script setup>
const props = defineProps({
  court: {
    type: Object,
    required: true
  }
})

const formatPrice = (price) => {
  return new Intl.NumberFormat('id-ID').format(price)
}
</script>

<style scoped>
.court-card {
  display: block;
}

.court-card {
  border-radius: 14px;
  transition: transform 0.18s ease, box-shadow 0.18s ease;
}

.court-card:hover,
.court-card:focus-visible {
  transform: translateY(-4px);
  box-shadow: 0 10px 24px rgba(21, 46, 33, 0.16);
}

/* The ball gets kicked when you point at a card. */
.card-image :deep(.ball) {
  translate: 0 0;
  transition: translate 0.35s cubic-bezier(0.3, 1.6, 0.5, 1);
}

.court-card:hover .card-image :deep(.ball) {
  translate: 34px -24px;
}

@media (prefers-reduced-motion: reduce) {
  .court-card,
  .card-image :deep(.ball) {
    transition: none;
  }
}

.card-image {
  position: relative;
  height: 180px;
  overflow: hidden;
}

.card-image img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.card-image .badge {
  position: absolute;
  top: 1rem;
  left: 1rem;
}

.card-content {
  padding: 1.25rem;
}

.card-title {
  font-size: 1.125rem;
  font-weight: 600;
  margin-bottom: 0.5rem;
  color: var(--color-text);
}

.card-location {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  color: var(--color-text-muted);
  font-size: 0.875rem;
  margin-bottom: 1rem;
}

.card-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
</style>
