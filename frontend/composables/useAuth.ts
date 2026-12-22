// Auth composable for managing authentication state
import type { FetchOptions, FetchError } from 'ofetch'

export interface User {
    id: string
    googleId?: string
    email: string
    name: string
    picture?: string
    role?: string
    createdAt?: string
    updatedAt?: string
}

// The refresh token travels only in an HttpOnly cookie set by the API, so
// page scripts never see it. Requests that rely on it send credentials.
interface SessionTokens {
    data: {
        token: string
    }
}

const isUnauthorized = (error: unknown): boolean => {
    const status = (error as FetchError | undefined)?.statusCode ?? (error as FetchError | undefined)?.status
    return status === 401
}

// FetchOptions from ofetch types `method` as a plain string, which is not
// assignable to $fetch's narrowed method union. Narrow it here so callers
// keep full type safety without unsafe casts.
type HttpMethod =
    | 'GET' | 'POST' | 'PUT' | 'DELETE' | 'PATCH' | 'HEAD' | 'OPTIONS'
    | 'get' | 'post' | 'put' | 'delete' | 'patch' | 'head' | 'options'
type AuthFetchOptions = Omit<FetchOptions, 'method'> & { method?: HttpMethod }

export const useAuth = () => {
    const user = useState<User | null>('user', () => null)
    const token = useState<string>('token', () => '')
    // False until the saved session has been checked. Pages wait for it before
    // deciding whether the visitor is logged in.
    const authReady = useState<boolean>('authReady', () => false)
    const isLoggedIn = computed(() => !!token.value && !!user.value)

    const config = useRuntimeConfig()

    // Initialize from localStorage on client
    const initAuth = async () => {
        if (import.meta.client) {
            const savedToken = localStorage.getItem('auth_token')
            if (savedToken) {
                token.value = savedToken
                await fetchCurrentUser()
            }
            authReady.value = true
        }
    }

    // Set tokens after OAuth callback or session refresh
    const setToken = async (newToken: string) => {
        token.value = newToken
        if (import.meta.client) {
            localStorage.setItem('auth_token', newToken)
        }
        await fetchCurrentUser()
    }

    // Clear all local auth state
    const clearAuthState = () => {
        user.value = null
        token.value = ''
        if (import.meta.client) {
            localStorage.removeItem('auth_token')
        }
    }

    // Rotate the session using the HttpOnly refresh cookie. The server
    // rotates the cookie too, so a replayed cookie is rejected.
    const rotate = async (): Promise<boolean> => {
        // Another tab may have rotated the session already: reuse its token
        // instead of presenting a cookie that has since been replaced.
        const saved = localStorage.getItem('auth_token')
        if (saved && saved !== token.value) {
            token.value = saved
            return true
        }
        try {
            const response = await $fetch<SessionTokens>(`${config.public.apiBase}/auth/refresh`, {
                method: 'POST',
                credentials: 'include'
            })
            token.value = response.data.token
            localStorage.setItem('auth_token', response.data.token)
            return true
        } catch {
            clearAuthState()
            return false
        }
    }

    // Only one rotation at a time: shared within this tab, and locked across
    // tabs where the browser supports it.
    const refreshSession = (): Promise<boolean> => {
        const app = useNuxtApp() as unknown as { _refreshing?: Promise<boolean> | null }
        app._refreshing ??= Promise.resolve(
            navigator.locks ? navigator.locks.request('auth-refresh', rotate) : rotate()
        ).finally(() => { app._refreshing = null })
        return app._refreshing
    }

    // Authenticated fetch: injects the Authorization header and retries once
    // with a refreshed session on 401
    const authFetch = async <T>(url: string, opts: AuthFetchOptions = {}): Promise<T> => {
        const request = (currentToken: string): Promise<T> =>
            $fetch<T>(url, {
                ...opts,
                headers: {
                    ...opts.headers as Record<string, string> | undefined,
                    Authorization: `Bearer ${currentToken}`
                }
            })

        try {
            return await request(token.value)
        } catch (error) {
            if (!isUnauthorized(error)) throw error

            const refreshed = await refreshSession()
            if (!refreshed) {
                clearAuthState()
                throw error
            }

            try {
                return await request(token.value)
            } catch (retryError) {
                clearAuthState()
                throw retryError
            }
        }
    }

    // Fetch current user from API
    const fetchCurrentUser = async () => {
        if (!token.value) return

        try {
            const data = await authFetch<{ data: User }>(`${config.public.apiBase}/auth/me`)
            user.value = data.data
        } catch (error) {
            console.error('Failed to fetch user:', error)
            clearAuthState()
        }
    }

    // Login with Google - redirect to backend OAuth
    const loginWithGoogle = () => {
        window.location.href = `${config.public.apiBase}/auth/google`
    }

    // Logout: revoke the session server-side, then always clear local state.
    // authFetch refreshes an expired access token first, so the refresh token
    // is revoked even after the tab has been idle.
    const logout = async () => {
        if (token.value) {
            try {
                await authFetch(`${config.public.apiBase}/auth/logout`, {
                    method: 'POST',
                    credentials: 'include'
                })
            } catch {
                // Server revocation is best-effort; local state is cleared regardless
            }
        }
        clearAuthState()
    }

    // Get auth header for API requests
    const getAuthHeader = () => {
        if (!token.value) return {}
        return {
            Authorization: `Bearer ${token.value}`
        }
    }

    return {
        user,
        token,
        isLoggedIn,
        authReady,
        initAuth,
        setToken,
        refreshSession,
        authFetch,
        loginWithGoogle,
        logout,
        getAuthHeader,
        fetchCurrentUser
    }
}
