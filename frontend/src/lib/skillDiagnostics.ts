const zhMessages: Record<string, string> = {
  'select a bot and group for skill orchestration': '请为技能编排选择机器人和目标群组。',
  'enable rules on join and mandatory acceptance': '请在群规系统中同时开启入群显示和强制确认。',
  'select a supported skill command': '请选择支持编排的技能命令。',
  'skill commands cannot override arguments or scope': '技能调用不能附加参数或修改目标群。',
  'cannot verify skill availability': '无法检查技能状态，请稍后重试。',
  'Skill events have no source message. Use send to chat instead.': '技能事件没有原消息，请改为向群组发送消息。',
  'Rules are already shown on join. Disable automatic display or remove this action.': '入群时已自动显示群规。请移除此动作或关闭自动显示，避免重复发送。',
  'Subflow cycle detected': '子流程存在循环引用。',
  'Unsupported skill event': '不支持此技能事件。',
  'Add an action for the skill event': '请为技能事件添加至少一个动作。',
  'text is empty': '请填写消息内容。',
  planned: '计划执行', failed: '失败', skipped: '已跳过', warning: '警告', error: '错误',
};

export function skillDiagnostic(value: unknown, zh: boolean) {
  const text = String(value ?? '');
  if (!zh) return text;
  return zhMessages[text] ?? text
    .replace(/^enable (.+) in the selected group$/, '请在目标群组启用 $1 技能。')
    .replace(/^(.+) unavailable under current platform policy or plan$/, '$1 受平台策略或当前套餐限制。')
    .replace(/^(.*) must be an enabled, unrestricted built-in command$/, '请确认 $1 为已启用、无访问限制的内置命令。')
    .replace(/^(.*) delivery failed$/, '$1 投递失败。');
}
