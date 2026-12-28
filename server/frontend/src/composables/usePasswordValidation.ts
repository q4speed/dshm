import { computed, ref, type Ref } from 'vue'
import { confirmationRule, passwordRule } from '@/shared/password'
import { message } from '@/shared/identityMessage'

// Show feedback on blur or Enter, then update it as either field changes.
export function usePasswordValidation(password: Ref<string>, confirm: Ref<string>) {
  const checkedPassword = ref(false)
  const checkedConfirm = ref(false)
  const passwordError = computed(() => {
    const code = checkedPassword.value && passwordRule(password.value)
    return code ? message(code) : ''
  })
  const confirmError = computed(() => {
    const code = checkedConfirm.value && confirmationRule(password.value, confirm.value)
    return code ? message(code) : ''
  })
  function checkPassword() {
    checkedPassword.value = true
    if (confirm.value) checkedConfirm.value = true
  }
  function validate() {
    checkedPassword.value = checkedConfirm.value = true
    return !passwordError.value && !confirmError.value
  }
  return { passwordError, confirmError, checkPassword, validate }
}
