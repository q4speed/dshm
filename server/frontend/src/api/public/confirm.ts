import {
  deliveryStatuses,
  type CodeRequest,
  type CodeRequestResult,
  type PasswordConfirmation,
} from '@/shared/email'
import { request, success } from '../http'
export async function requestCode(data: CodeRequest): Promise<CodeRequestResult> {
  const result = await request('POST', '/api/v1/public/identity/email-codes', success, { data })
  // A legacy or unknown status cannot confirm that the server sent anything.
  const deliveryStatus =
    'deliveryStatus' in result
      ? deliveryStatuses.find((value) => value === result.deliveryStatus)
      : undefined
  return { ok: result.ok, deliveryStatus }
}
export function confirmPassword(data: PasswordConfirmation) {
  return request('POST', '/api/v1/public/identity/password-confirmations', success, { data })
}
// Honor emails sent by earlier v1 installations until those links expire.
export function confirmLink(token: string, password?: string, confirmPassword?: string) {
  return request('POST', '/api/v1/public/identity/confirmations', success, {
    data: { token, password, confirmPassword },
  })
}
