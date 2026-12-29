export const name = 'onepanel-weekly'
export const inject = ['skills']

export function apply(ctx) {
  const add = (name, description, content) =>
    ctx.skills.register({ name, description, content, source: 'runtime', provider: 'onepanel-weekly' })

  add('weekly-report', '整理本周工作与下周计划',
    '仅根据用户提供的记录，分为已交付、进行中、阻塞与下周计划。合并重复事项，保留原始日期、数据与链接，区分已完成和计划。没有证据的进度请标为待确认。')
  add('action-check', '检查行动项是否具备负责人、期限与验收条件',
    '逐项提取待办，按事项、负责人、截止日期、验收条件列成表格。缺失项标注待确认，列出时间冲突和依赖，不自行补全责任人。')
}
