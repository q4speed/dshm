// Keep the public rules aligned with tests/fixtures/identity/validation.json.
// Uniqueness, authorization, current credentials and expiry are server decisions.
const trim = (value: string) => value.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '')

export function newLoginName(input: string) {
  const name = trim(input)
  if (!/^[a-zA-Z0-9._-]{3,64}$/.test(name)) return { error: 'invalid_login_name' }
  const value = name.toLowerCase()
  if (['admin', 'system', 'root'].includes(value)) return { error: 'reserved_login_name' }
  return { value }
}

export function displayName(input: string) {
  const value = trim(input)
  if (!value || [...value].length > 32 || /[\p{Cc}\p{Cs}]/u.test(value))
    return { error: 'invalid_display_name' }
  return { value }
}

export { formalPassword } from '@/shared/password'
export { validEmail } from '@/shared/email'
