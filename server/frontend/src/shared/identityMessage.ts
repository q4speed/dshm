const messages: Record<string, string> = {
  invalid_login_name: '登录账号应为 3–64 位英文字母、数字、点、下划线或连字符',
  reserved_login_name: '这是系统保留的登录账号，请更换',
  invalid_display_name: '请输入 1–32 位姓名，不能包含控制字符',
  login_name_taken: '该登录账号已被使用',
  invalid_email: '请输入正确的邮箱地址',
  email_taken: '该邮箱已被占用，请更换邮箱',
  mail_unavailable: '邮件服务未配置或投递失败，请检查邮件设置',
  invalid_password_length: '密码长度应为 8–128 位',
  password_requires_letter: '密码至少包含一个英文字母',
  password_requires_digit: '密码至少包含一个数字',
  password_mismatch: '两次输入的密码不一致',
  password_reused: '新密码不能与当前密码或临时密码相同',
  wrong_password: '当前密码不正确',
  unauthorized: '登录账号或密码不正确，或无权登录控制台',
  forbidden: '无权执行此操作',
  invalid_email_code: '验证码错误或已失效，请核对或重新获取',
  email_code_limited: '请在上次发送 60 秒后重试',
  email_code_locked: '验证码连续输错 5 次，请在 10 分钟后重新获取',
  invalid_link: '链接无效或已过期，请重新申请',
  last_admin: '请至少保留一名已设置正式密码的启用管理员',
  disabled_account: '账号已禁用，请先启用',
  not_found: '账号不存在，请刷新列表',
  revision_conflict: '账号已变更，请刷新列表后重新操作',
  validation_failed: '请检查填写的内容',
  network_error: '无法连接到服务端，请检查网络',
}
export function message(e: unknown) {
  const code =
    typeof e === 'string' ? e : typeof e === 'object' && e && 'code' in e ? String(e.code) : ''
  return messages[code] ?? '操作失败，请稍后重试'
}
