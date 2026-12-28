export const validEmail = (v: string) =>
  /^[^\s@<>]+@[^\s@<>]+$/.test(v) && new TextEncoder().encode(v).length <= 254

export const validCode = (value: string) => /^[0-9]{6}$/.test(value)
export type CodeRequest = { purpose: 'reset'; email: string }
export const deliveryStatuses = [
  'sent',
  'unverified',
  'unavailable',
  'limited',
  'locked',
  'failed',
] as const
export type CodeRequestResult = { ok: boolean; deliveryStatus?: (typeof deliveryStatuses)[number] }

export type PasswordConfirmation = CodeRequest & {
  code: string
  password: string
  confirmPassword: string
}
export type EmailActions = {
  sendCode: (data: CodeRequest) => Promise<CodeRequestResult>
  savePassword: (data: PasswordConfirmation) => Promise<unknown>
}
