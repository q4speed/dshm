<script setup lang="ts">
import { ElButton } from 'element-plus'
defineProps<{
  label: string
  kind?: 'primary' | 'danger' | 'default'
  busy?: boolean
  disabled?: boolean
  submit?: boolean
}>()
</script>
<template>
  <ElButton
    class="action"
    :type="kind ?? 'default'"
    :native-type="submit ? 'submit' : 'button'"
    :disabled="disabled || busy"
    :loading="busy"
  >
    {{ label }}
  </ElButton>
</template>
