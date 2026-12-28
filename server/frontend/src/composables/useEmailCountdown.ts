import { onUnmounted, ref } from 'vue'

export function useEmailCountdown() {
  const remaining = ref(0)
  let timer: number | undefined
  function start() {
    reset()
    const until = Date.now() + 60000
    remaining.value = 60
    timer = window.setInterval(() => {
      remaining.value = Math.max(0, Math.ceil((until - Date.now()) / 1000))
      if (!remaining.value) window.clearInterval(timer)
    }, 1000)
  }
  function reset() {
    window.clearInterval(timer)
    remaining.value = 0
  }
  onUnmounted(reset)
  return { remaining, start, reset }
}
