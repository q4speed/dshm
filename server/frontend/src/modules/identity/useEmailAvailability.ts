import { computed, onUnmounted, ref, watch } from 'vue'
import { api } from '@/api/identity/accounts'
import { message } from '@/shared/identityMessage'
import { validEmail } from './validation'

// A blur immediately before a click and the click itself share one check.
// The write endpoints always make the final ownership decision.
export function useEmailAvailability(read: () => string, scope: 'profile' | 'create') {
  const email = computed(() => read().trim())
  const problem = ref('')
  const taken = ref(false)
  let timer: number | undefined
  let request: AbortController | undefined
  let pending: Promise<boolean> | undefined
  function invalidate() {
    window.clearTimeout(timer)
    request?.abort()
    pending = undefined
    problem.value = ''
    taken.value = false
  }
  function check(): Promise<boolean> {
    window.clearTimeout(timer)
    const value = email.value
    if (!value) return Promise.resolve(true)
    if (!validEmail(value)) {
      problem.value = message('invalid_email')
      return Promise.resolve(false)
    }
    if (pending) return pending
    const controller = new AbortController()
    request = controller
    pending = api
      .emailAvailability({ email: value, scope }, controller.signal)
      .then(({ available }) => {
        if (controller.signal.aborted) return false
        taken.value = !available
        problem.value = available ? '' : message('email_taken')
        return available
      })
      .catch(() => {
        if (!controller.signal.aborted) problem.value = '暂时无法检查邮箱，请稍后重试'
        return false
      })
      .finally(() => {
        if (!controller.signal.aborted) pending = undefined
      })
    return pending
  }
  watch(
    email,
    (value) => {
      invalidate()
      if (value && validEmail(value)) timer = window.setTimeout(() => void check(), 350)
    },
    { flush: 'sync' },
  )
  onUnmounted(invalidate)
  return { check, problem, taken }
}
