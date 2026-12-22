<template>
  <!-- Original top-down court drawings, used when a court has no photo. -->
  <svg
    class="court-art"
    :class="`art-${kind}`"
    viewBox="0 0 320 180"
    preserveAspectRatio="xMidYMid slice"
    role="img"
    :aria-label="`${type || 'Sports'} court illustration`"
  >
    <rect class="surround" width="320" height="180" />
    <rect class="floor" x="24" y="18" width="272" height="144" />

    <g class="lines">
      <rect x="24" y="18" width="272" height="144" />

      <template v-if="kind === 'badminton'">
        <path d="M24 30H296 M24 150H296 M44 18V162 M276 18V162 M122 18V162 M198 18V162 M24 90H122 M198 90H296" />
        <path class="net" d="M160 8V172" />
      </template>

      <template v-else-if="kind === 'basket'">
        <path d="M160 18V162" />
        <circle cx="160" cy="90" r="24" />
        <path d="M24 66H82V114H24 M296 66H238V114H296" />
        <path d="M82 70a20 20 0 0 1 0 40 M238 70a20 20 0 0 0 0 40" />
        <path d="M24 30H52a66 62 0 0 1 0 120H24 M296 30H268a66 62 0 0 0 0 120H296" />
      </template>

      <template v-else>
        <path d="M160 18V162" />
        <circle cx="160" cy="90" r="28" />
        <path d="M24 46C54 46 68 66 68 82V98C68 114 54 134 24 134 M296 46C266 46 252 66 252 82V98C252 114 266 134 296 134" />
        <path d="M24 74H14V106H24 M296 74H306V106H296" />
      </template>
    </g>

    <g class="ball" transform="translate(184 112)">
      <template v-if="kind === 'badminton'">
        <path d="M-4 0L-14 -16L6 -18L5 -1Z" fill="#ffffff" />
        <circle r="6" fill="#ffd84d" />
      </template>
      <template v-else-if="kind === 'basket'">
        <circle r="11" fill="#8f3d0e" />
        <path d="M-11 0H11 M0 -11V11" stroke="#f6c08a" stroke-width="1.5" />
      </template>
      <template v-else>
        <circle r="10" fill="#ffffff" />
        <path d="M0 -4L4 -1L2.5 4H-2.5L-4 -1Z" fill="#17231c" />
      </template>
    </g>
  </svg>
</template>

<script setup>
import { courtKind } from '../utils/sport'

const props = defineProps({
  type: { type: String, default: '' }
})

const kind = computed(() => courtKind(props.type))
</script>

<style scoped>
.court-art { display: block; width: 100%; height: 100%; }
.lines { fill: none; stroke: rgba(255, 255, 255, 0.9); stroke-width: 2; }
.net { stroke-width: 5; stroke-dasharray: 3 3; }

.art-futsal .surround { fill: #155235; }
.art-futsal .floor { fill: #2a8a57; }
.art-badminton .surround { fill: #1c3f73; }
.art-badminton .floor { fill: #2f6bb3; }
.art-basket .surround { fill: #8f3d0e; }
.art-basket .floor { fill: #d9762b; }
</style>
