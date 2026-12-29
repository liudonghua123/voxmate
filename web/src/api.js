const BASE = '/api/v1'

export function getToken() {
  return localStorage.getItem('vxm_token') || ''
}

export async function api(path, { method = 'GET', body } = {}) {
  const res = await fetch(BASE + path, {
    method,
    headers: {
      'Content-Type': 'application/json',
      ...(getToken() ? { Authorization: `Bearer ${getToken()}` } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  })
  if (res.status === 401) {
    localStorage.removeItem('vxm_token')
    window.location.href = '/login'
    throw new Error('unauthorized')
  }
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`)
  return data
}

export async function login(email, password) {
  const data = await api('/auth/login', { method: 'POST', body: { email, password } })
  localStorage.setItem('vxm_token', data.token)
  return data.user
}

export function logout() {
  localStorage.removeItem('vxm_token')
  window.location.href = '/login'
}
