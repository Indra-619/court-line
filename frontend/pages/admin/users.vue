<template>
  <div class="users-page">
    <div class="container">
      <h1 class="page-title">User management</h1>
      <p class="page-subtitle">Add people and choose who is an admin</p>

      <div v-if="!authReady" class="state"><div class="spinner"></div></div>

      <div v-else-if="!isLoggedIn" class="state">
        <p>Please sign in to access this page.</p>
        <button class="btn btn-primary" @click="loginWithGoogle">Sign in with Google</button>
      </div>

      <div v-else-if="user?.role !== 'admin'" class="state">
        <p>This area is for administrators only.</p>
        <NuxtLink to="/" class="btn btn-secondary">Back to Home</NuxtLink>
      </div>

      <template v-else>
        <form class="add-form" @submit.prevent="addUser">
          <label>
            <span>Google email</span>
            <input v-model="form.email" type="email" class="form-input" required />
          </label>
          <label>
            <span>Name (optional)</span>
            <input v-model="form.name" type="text" class="form-input" maxlength="100" />
          </label>
          <label>
            <span>Role</span>
            <select v-model="form.role" class="form-input">
              <option value="admin">Admin</option>
              <option value="user">User</option>
            </select>
          </label>
          <button type="submit" class="btn btn-primary" :disabled="saving">Add user</button>
        </form>
        <p class="note">They sign in with this Google account; no password is needed here.</p>

        <p v-if="message" :class="['message', `message-${message.type}`]" role="status">{{ message.text }}</p>

        <div v-if="loading" class="state"><div class="spinner"></div></div>
        <div v-else class="table-wrap">
          <table>
            <thead>
              <tr><th>User</th><th>Role</th><th>Status</th><th>Actions</th></tr>
            </thead>
            <tbody>
              <tr v-for="row in users" :key="row.id">
                <td>
                  <strong>{{ row.name || row.email }}</strong>
                  <div class="email">{{ row.email }}</div>
                </td>
                <td><span :class="['role', `role-${row.role}`]">{{ row.role }}</span></td>
                <td>{{ row.pending ? 'Not signed in yet' : 'Active' }}</td>
                <td>
                  <span v-if="row.id === user.id" class="email">This is you</span>
                  <button v-else class="btn btn-secondary btn-sm" :disabled="busyId === row.id" @click="toggleRole(row)">
                    {{ row.role === 'admin' ? 'Remove admin' : 'Make admin' }}
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup>
const config = useRuntimeConfig()
const { isLoggedIn, authReady, user, loginWithGoogle, authFetch } = useAuth()

const users = ref([])
const loading = ref(true)
const saving = ref(false)
const busyId = ref('')
const message = ref(null)
const form = ref({ email: '', name: '', role: 'admin' })

const endpoint = `${config.public.apiBase}/api/admin/users`
const fail = (err, fallback) => {
  message.value = { type: 'error', text: err?.data?.error || fallback }
}

const loadUsers = async () => {
  if (!isLoggedIn.value || user.value?.role !== 'admin') return
  loading.value = true
  try {
    const all = []
    for (let offset = 0; ; offset += 100) {
      const page = await authFetch(`${endpoint}?limit=100&offset=${offset}`)
      const data = page.data || []
      all.push(...data)
      if (data.length < 100) break
    }
    users.value = all
  } catch (err) {
    fail(err, 'Failed to load users')
  } finally {
    loading.value = false
  }
}

const addUser = async () => {
  saving.value = true
  message.value = null
  try {
    const response = await authFetch(endpoint, { method: 'POST', body: { ...form.value } })
    users.value.unshift(response.data)
    message.value = { type: 'success', text: `${response.data.email} added as ${response.data.role}.` }
    form.value = { email: '', name: '', role: 'admin' }
  } catch (err) {
    fail(err, 'Failed to add user')
  } finally {
    saving.value = false
  }
}

const toggleRole = async (row) => {
  const role = row.role === 'admin' ? 'user' : 'admin'
  const question = role === 'admin' ? `Give ${row.email} admin access?` : `Remove admin access from ${row.email}?`
  if (!confirm(question)) return
  busyId.value = row.id
  message.value = null
  try {
    await authFetch(`${endpoint}/${row.id}/role`, { method: 'PATCH', body: { role } })
    row.role = role
    message.value = { type: 'success', text: `${row.email} is now ${role === 'admin' ? 'an admin' : 'a regular user'}.` }
  } catch (err) {
    fail(err, 'Failed to update role')
  } finally {
    busyId.value = ''
  }
}

watch(authReady, (ready) => {
  if (ready) loadUsers()
}, { immediate: true })
</script>

<style scoped>
.users-page { padding: 2rem 0 4rem; min-height: 80vh; }
.page-title { font-size: 1.75rem; margin-bottom: 0.25rem; }
.page-subtitle, .note, .email { color: var(--color-text-muted); }
.page-subtitle { margin-bottom: 1.5rem; }
.note, .email { font-size: 0.85rem; }
.note { margin: 0.5rem 0 1.5rem; }
.state { display: flex; flex-direction: column; align-items: center; gap: 1rem; padding: 3rem; }
.add-form {
  display: grid;
  grid-template-columns: 2fr 2fr 1fr auto;
  gap: 0.75rem;
  align-items: end;
  padding: 1rem;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
}
.add-form label span { display: block; font-size: 0.85rem; margin-bottom: 0.25rem; }
.message { margin-bottom: 1rem; }
.message-success { color: var(--color-success); }
.message-error { color: var(--color-error); }
.table-wrap { overflow-x: auto; }
table { width: 100%; border-collapse: collapse; background: var(--color-surface); }
th, td { padding: 0.8rem 1rem; text-align: left; font-size: 0.9rem; border-bottom: 1px solid var(--color-surface-light); }
th { font-size: 0.75rem; text-transform: uppercase; color: var(--color-text-muted); }
.role { padding: 0.2rem 0.6rem; border-radius: var(--radius-sm); font-size: 0.75rem; font-weight: 600; text-transform: uppercase; background: var(--color-surface-light); }
.role-admin { background: rgba(29, 107, 69, 0.15); color: var(--color-primary); }
.btn-sm { padding: 0.4rem 0.9rem; font-size: 0.8rem; }
@media (max-width: 800px) { .add-form { grid-template-columns: 1fr; } }
</style>
