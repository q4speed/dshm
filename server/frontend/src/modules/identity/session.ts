import { defineStore } from 'pinia'
import { ref, watch } from 'vue'
import { api, type Account } from '@/api/identity/accounts'
export const useIdentity = defineStore('identity', () => {
  const account = ref<Account>()
  const savedList = ref<{
    keyword: string
    role: '' | 'admin' | 'user'
    state: string
    sortBy: 'createdAt' | 'lastLoginAt'
    sort: 'desc' | 'asc'
    page: number
    fixed: number
  }>()
  watch(
    () => account.value?.id,
    () => {
      savedList.value = undefined
    },
  )
  const preview = document.documentElement.dataset.preview === 'true'
  async function refresh() {
    account.value = (await api.current()).account
  }
  return { account, preview, refresh, savedList }
})
export function timestamp(raw: string | null) {
  if (!raw) return '从未登录'
  const d = new Date(raw)
  const part = (n: number) => String(n).padStart(2, '0')
  return (
    d.getFullYear() +
    '-' +
    part(d.getMonth() + 1) +
    '-' +
    part(d.getDate()) +
    ' ' +
    part(d.getHours()) +
    ':' +
    part(d.getMinutes())
  )
}
