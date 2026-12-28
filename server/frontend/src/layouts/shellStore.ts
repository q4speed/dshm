import { defineStore } from 'pinia'
import { ref } from 'vue'

export const useShell = defineStore('shell', () => {
  const collapsed = ref(false)
  const menuOpen = ref(false)
  function toggleSidebar() {
    collapsed.value = !collapsed.value
  }
  function open() {
    menuOpen.value = true
  }
  function close() {
    menuOpen.value = false
  }
  return { collapsed, menuOpen, toggleSidebar, open, close }
})
