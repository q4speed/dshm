import { request, record, success } from '../http'
import type { components } from './schema'
type Schema = components['schemas']
export type LoginView = Schema['LoginView']
export type MailView = Schema['MailView']
export type MailInput = Schema['MailInput']
const login = '/api/v1/admin/system/login-settings'
const mail = '/api/v1/admin/system/mail-settings'
function loginView(x: unknown): x is LoginView {
  return (
    record(x) &&
    Number.isSafeInteger(x.revision) &&
    ((x.permanent === true && x.days === undefined) ||
      (x.permanent === false &&
        typeof x.days === 'number' &&
        Number.isSafeInteger(x.days) &&
        x.days > 0))
  )
}
function mailView(x: unknown): x is MailView {
  return (
    record(x) &&
    Number.isSafeInteger(x.revision) &&
    typeof x.passwordSet === 'boolean' &&
    (x.mailpit === undefined || typeof x.mailpit === 'boolean') &&
    !('password' in x) &&
    typeof x.host === 'string' &&
    Number.isSafeInteger(x.port) &&
    (x.encryption === 'TLS' || x.encryption === 'STARTTLS') &&
    typeof x.sender === 'string' &&
    typeof x.username === 'string'
  )
}
export const settings = {
  login: () => request('GET', login, loginView),
  saveLogin: (data: Schema['LoginInput'], revision: number) =>
    request('PUT', login, loginView, { data, revision }),
  mail: () => request('GET', mail, mailView),
  saveMail: (data: MailInput, revision: number) =>
    request('PUT', mail, mailView, { data, revision }),
  testMail: (data: MailInput, revision: number) =>
    request('POST', '/api/v1/admin/system/mail-settings/test', success, { data, revision }),
}
export function failure(error: unknown) {
  switch (error instanceof Error && error.message) {
    case 'stale_revision':
      return '其他管理员已修改配置，请保留需要的输入，刷新后重试'
    case 'mail_unavailable':
      return '测试发送失败，请检查服务器地址、传输加密和认证信息'
    case 'validation_failed':
      return '请检查填写的内容及认证密码'
    default:
      return '操作失败，请检查网络或稍后重试'
  }
}
