export function passwordRule(input: string) {
  const value = input.normalize('NFC')
  const size = [...value].length
  if (size < 8 || size > 128 || /\p{Cs}/u.test(value)) return 'invalid_password_length'
  if (!/[A-Za-z]/.test(value)) return 'password_requires_letter'
  if (!/[0-9]/.test(value)) return 'password_requires_digit'
}

export function confirmationRule(input: string, confirm: string) {
  if (input.normalize('NFC') !== confirm.normalize('NFC')) return 'password_mismatch'
}

export function formalPassword(input: string, confirm: string) {
  const error = passwordRule(input) ?? confirmationRule(input, confirm)
  return error ? { error } : { value: input.normalize('NFC') }
}
