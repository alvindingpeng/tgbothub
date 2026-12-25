'use client';

import { useState } from 'react';
import api from '@/lib/api';
import type { Chat, SkillDef } from '@/lib/types';
import { useLocalized } from '@/lib/useLocalized';

type Config = Record<string, unknown>;
type Version = { id: string; name: string; created_at: string; config: Config; schema_version: number };
type Preview = { revisions: Record<string, string>; changes: Record<string, string[]> };

export default function SkillVersions({ botId, chatId, skill, config, chats, load }: {
  botId: string; chatId: string; skill: SkillDef; config: Config; chats: Chat[]; load: (value: Config) => void;
}) {
  const L = useLocalized();
  const base = '/bots/' + botId + '/chats/' + chatId + '/skills/' + skill.id;
  const [entries, setEntries] = useState<Version[]>([]);
  const [name, setName] = useState('');
  const [targets, setTargets] = useState<number[]>([]);
  const [preview, setPreview] = useState<(Preview & {source: Config}) | null>(null);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const [text, setText] = useState('');
  const [trial, setTrial] = useState<{source: Config; text: string; outputs: string[] | null} | null>(null);
  const safe = { ...config };
  for (const key of skill.secret_fields || []) delete safe[key];
  const refresh = async () => setEntries((await api.get<Version[]>(base + '/versions')).data);
  const run = async (action: () => Promise<void>) => {
    setBusy(true);
    setNotice('');
    try { await action(); } catch { setPreview(null); } finally { setBusy(false); }
  };
  const create = () => run(async () => {
    await api.post(base + '/templates', {name: name.trim(), config: safe});
    setName('');
    await refresh();
  });
  const confirm = preview?.source === config ? preview : null;
  const batch = () => run(async () => {
    const {data} = await api.post(base + '/batch', {config: safe, chat_ids: targets, revisions: confirm?.revisions});
    if (!confirm) { setPreview({...data, source: config}); return; }
    setTargets([]);
    setPreview(null);
    setNotice(L('已更新群组数：', 'Updated chats: ') + data.updated);
  });
  const simulate = () => run(async () => {
    setTrial(null);
    const {data} = await api.post(base + '/simulate', {config: safe, text});
    setTrial({source: config, text, outputs: data.outputs});
  });
  const options = chats.filter(c => String(c.id) !== chatId);
  return (
    <>
    <fieldset disabled={busy} className="min-w-0 mt-4 border-t border-border pt-3 text-sm space-y-2">
      <legend className="font-semibold">{L('技能试运行', 'Skill dry run')}</legend>
      <p className="text-text-secondary">{L('仅预览当前配置的匹配结果，不保存、不发消息、不调用外部服务。', 'Preview matches without saving, sending messages or calling external services.')}</p>
      {skill.id === 'rules' ? <p>{L('模拟新成员入群', 'Simulate a member joining')}</p> :
        <input className="w-full rounded-lg border border-border bg-card p-2" aria-label={L('测试消息', 'Test message')} maxLength={4096} placeholder={L('输入测试消息或命令', 'Enter a message or command')} value={text} onChange={e => {setTrial(null); setText(e.target.value);}} />}
      <button type="button" onClick={simulate} className="rounded-lg border border-border px-3 py-2 text-accent">{L('试运行', 'Run preview')}</button>
      <div role="status" className="whitespace-pre-wrap break-all">
        {trial?.source === config && trial.text === text && (trial.outputs === null
          ? L('配置校验通过，此技能暂不模拟执行。', 'Valid configuration. This skill supports validation only.')
          : trial.outputs.length ? L('匹配结果：', 'Matches: ') + trial.outputs.join('\n') : L('未匹配', 'No match'))}
      </div>
    </fieldset>
    <details className="mt-4 border-t border-border pt-3 text-sm" onToggle={e => { if (e.currentTarget.open) void run(refresh); }}>
      <summary className="cursor-pointer font-semibold">{L('版本、模板与批量应用', 'Versions, templates and bulk apply')}</summary>
      <p className="mt-3 text-text-secondary">{L('载入仅修改表单，保存后生效。密钥不保存到历史或模板。', 'Loading only changes this form. Save to apply. History and templates exclude credentials.')}</p>
      <fieldset disabled={busy} className="min-w-0 space-y-3 mt-3">
        <div className="flex flex-wrap gap-2">
          <input className="min-w-0 rounded-lg border border-border bg-card p-2" aria-label={L('模板名称', 'Template name')} maxLength={80} placeholder={L('模板名称', 'Template name')} value={name} onChange={e => setName(e.target.value)} />
          <button type="button" className="text-accent disabled:opacity-50" disabled={!name.trim()} onClick={create}>{L('保存为团队模板', 'Save team template')}</button>
        </div>
        <div className="max-h-60 overflow-auto space-y-2">
          {entries.map(v => (
            <div key={v.id} className="flex flex-wrap items-center gap-2">
              <span className="break-all">{v.name || '#' + v.id} · {new Date(v.created_at).toLocaleString()}</span>
              <button type="button" className="text-accent" disabled={v.schema_version > 1} onClick={() => {load(v.config); setPreview(null); setNotice(L('已载入，请核对并保存。','Loaded. Review and save.'));}}>{L('载入', 'Load')}</button>
              {v.name && <button type="button" onClick={() => {if (window.confirm(L('删除此团队模板？', 'Delete this team template?'))) void run(async () => {await api.delete(base + '/templates/' + v.id); await refresh();});}}>{L('删除', 'Delete')}</button>}
            </div>
          ))}
        </div>
        {options.length > 0 && <>
          <p>{L('应用至同一机器人下的其他群。保留目标凭据和启停状态，新实例默认暂停。', 'Apply to other chats of this bot. Keep credentials and enabled state. New instances start paused.')}</p>
          <div className="max-h-52 space-y-1 overflow-auto">
            {options.map(c => <label key={c.id} className="flex items-start gap-2 break-all">
              <input type="checkbox" className="mt-1" checked={targets.includes(Number(c.id))} onChange={e => {setPreview(null); setTargets(e.target.checked ? [...targets, Number(c.id)] : targets.filter(x => x !== Number(c.id)));}} />
              {c.title} ({c.id})
            </label>)}
          </div>
          {confirm && Object.entries(confirm.changes).map(([id, keys]) => <p key={id} className="break-all">{id}: {keys.map(key => skill.config_schema?.find(f => f.key === key)?.label || key).join(' · ') || '—'}</p>)}
          <button type="button" disabled={!targets.length || targets.length > 20} onClick={batch} className="rounded-lg bg-accent px-3 py-2 text-white disabled:opacity-50">{confirm ? L('确认批量应用', 'Confirm bulk apply') : L('预览批量变更', 'Preview bulk changes')} ({targets.length}/20)</button>
        </>}
      </fieldset>
      <p role="status">{notice}</p>
    </details>
    </>
  );
}
