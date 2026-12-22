// https://nuxt.com/docs/api/configuration/nuxt-config
import { defineNuxtConfig } from 'nuxt/config'

export default defineNuxtConfig({
    devtools: { enabled: process.env.NODE_ENV !== 'production' },

    css: ['~/assets/css/main.css'],

    // Headers for every page. A script policy is not set here yet:
    // Nuxt injects inline scripts, so it needs per-request nonces first.
    routeRules: {
        '/**': {
            headers: {
                // No script-src yet (Nuxt inlines scripts), but the page cannot be
                // framed, rebased, or made to post a form elsewhere.
                'Content-Security-Policy': "frame-ancestors 'none'; base-uri 'self'; object-src 'none'; form-action 'self'",
                'X-Content-Type-Options': 'nosniff',
                'X-Frame-Options': 'DENY',
                'Referrer-Policy': 'strict-origin-when-cross-origin',
                'Permissions-Policy': 'camera=(), microphone=(), geolocation=()'
            }
        }
    },

    runtimeConfig: {
        // API address used during server-side rendering (NUXT_API_BASE_SERVER).
        // Empty means the same address the browser uses.
        apiBaseServer: '',
        public: {
            apiBase: process.env.NUXT_PUBLIC_API_BASE || 'http://localhost:8080'
        }
    },

    app: {
        head: {
            title: 'CourtLine - Book Sports Venues Online',
            meta: [
                { charset: 'utf-8' },
                { name: 'viewport', content: 'width=device-width, initial-scale=1' },
                { name: 'description', content: 'Find and book your favorite sports courts online. Fast, easy, and hassle-free booking experience.' }
            ],
            link: [
                { rel: 'icon', type: 'image/x-icon', href: '/favicon.ico' }
            ]
        }
    },

    compatibilityDate: '2024-01-01'
})
