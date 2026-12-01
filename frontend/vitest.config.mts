import { defineConfig } from 'vitest/config'

// Unit tests cover pure helpers. They run without Nuxt, so they stay fast.
export default defineConfig({
  test: {
    include: ['tests/**/*.test.ts'],
  },
})
