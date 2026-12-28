import { ref, watch, type Ref } from 'vue'
import { api, type Issued } from '@/api/identity/accounts'

export const deliveryMessage = {
  manual: '未发送邮件，请将一次性密码单独交给本人。',
  pending: '正在发送至已验证邮箱，现在即可复制。',
  sent: '一次性密码已发送至已验证邮箱。',
  failed: '邮件发送失败，密码已重置。请复制后单独交给本人。',
  unknown: '无法确认邮件发送结果，密码已重置。请复制后单独交给本人。',
}

export function useResetDelivery(issued: Ref<Issued | undefined>) {
  const state = ref<keyof typeof deliveryMessage>('manual')
  watch(issued, (value, _, onCleanup) => {
    if (!value?.deliveryId || value.uses !== 1) {
      state.value = 'manual'
      return
    }
    const { id, deliveryId } = value
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    onCleanup(() => {
      controller.abort()
      clearTimeout(timer)
    })
    state.value = 'pending'
    const deadline = Date.now() + 15000
    async function check() {
      try {
        const { status } = await api.resetDelivery(id, deliveryId, controller.signal)
        if (controller.signal.aborted) return
        if (status !== 'pending') state.value = status
        else if (Date.now() >= deadline) state.value = 'unknown'
        else timer = setTimeout(() => void check(), 750)
      } catch {
        if (!controller.signal.aborted) state.value = 'unknown'
      }
    }
    void check()
  })
  return state
}
