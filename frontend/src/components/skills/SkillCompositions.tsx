'use client';

import { useEffect, useState } from 'react';
import api from '@/lib/api';
import type { SkillDef } from '@/lib/types';
import { useLocalized } from '@/lib/useLocalized';

type Composition = { id: string; name: string; name_en: string; description: string; description_en: string; skills: string[] };
type Item = { id: string; name: string; name_en: string; enabled: boolean; commands: string[]; required_permissions?: string[]; missing: string[] };
type Preview = { composition: Composition; revisions: Record<string, string>; skills: Item[]; missing: string[]; can_apply: boolean };
type Run = { id: string; composition_id: string; created_at: string; reverted_at: string | null };

export default function SkillCompositions({ botId, chatId, definitions, onChanged, onConfigure }: {
  botId: string; chatId: string; definitions: SkillDef[]; onChanged: () => Promise<void>; onConfigure: (id:string) => void;
}) {
  const L = useLocalized();
  const base = `/bots/${botId}/chats/${chatId}/skill-compositions`;
  const [compositions, setCompositions] = useState<Composition[]>([]);
  const [runs, setRuns] = useState<Run[]>([]);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const [timeout, setTimeoutValue] = useState(120);
  const newCaptcha = preview?.revisions.captcha === 'new';
  const invalidTimeout = newCaptcha && (!Number.isInteger(timeout) || timeout < 30 || timeout > 600);
  const skillName = (id: string) => {
    const skill = definitions.find(item => item.id === id);
    return skill ? L(skill.name, skill.name_en) : id;
  };
  const refreshRuns = async () => setRuns((await api.get<Run[]>(base + '/runs')).data);

  useEffect(() => {
    Promise.all([api.get<Composition[]>(base), api.get<Run[]>(base + '/runs')])
      .then(([items, history]) => { setCompositions(items.data); setRuns(history.data); })
      .catch(() => undefined);
  }, [base]);

  const run = async (action: () => Promise<void>) => {
    setBusy(true);
    setNotice('');
    try { await action(); } catch {
      setNotice(L('操作未完成，检查错误详情后可重新预检或重试。', 'The action did not complete. Check the error details, then preview or retry.'));
    } finally { setBusy(false); }
  };
  const previewPlan = (id: string) => run(async () => {
    setPreview(null);
    setTimeoutValue(120);
    setPreview((await api.post<Preview>(`${base}/${id}/preview`, {})).data);
  });
  const apply = () => preview && run(async () => {
    await api.post(`${base}/${preview.composition.id}/apply`, {revisions: preview.revisions, captcha_timeout: newCaptcha ? timeout : undefined});
    setNotice(L('组合已应用，可以从下方历史记录撤销。', 'Composition applied. You can revert it from the history below.'));
    setPreview(null);
    await Promise.all([refreshRuns(), onChanged()]);
  });
  const revert = (id: string) => run(async () => {
    await api.post(`${base}/runs/${id}/revert`, {});
    setPreview(null);
    setNotice(L('组合已安全撤销。', 'Composition safely reverted.'));
    await Promise.all([refreshRuns(), onChanged()]);
  });
  const explain = (value: string) => {
    if (value === 'can_delete_messages') return L('删除消息权限', 'Delete messages permission');
    if (value === 'can_restrict_members') return L('限制成员权限', 'Restrict members permission');
    if (value === 'telegram_unavailable') return L('无法核验 Telegram 权限', 'Telegram permissions could not be checked');
    if (value === 'skill_disabled') return L('技能已被管理员停用', 'Skill disabled by administrator');
    if (value === 'configuration_invalid') return L('当前配置需先修复', 'Current configuration needs repair');
    if (value.startsWith('credential:')) return L(`缺少凭据：${value.slice(10)}`, `Missing credential: ${value.slice(10)}`);
    if (value.startsWith('plan:')) return L(`需要 ${value.slice(5)} 套餐`, `Requires ${value.slice(5)} plan`);
    return value;
  };

  if (!compositions.length) return null;
  return (
    <section className="mb-6 rounded-card border border-border bg-card p-4" aria-labelledby="skill-compositions-title">
      <h2 id="skill-compositions-title" className="text-base font-semibold">{L('技能组合方案', 'Skill compositions')}</h2>
      <p className="mt-1 text-sm text-text-secondary">{L('先检查群权限、套餐、凭据和命令，再一次性启用；撤销会恢复原启停状态，并保留新建实例的配置历史。', 'Check permissions, plan, credentials and commands first, then enable together. Revert restores prior enabled states and keeps history for newly created instances.')}</p>
      <div className="mt-3 grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        {compositions.map(item => <article key={item.id} className="min-w-0 rounded-lg border border-border p-3">
          <h3 className="font-semibold">{L(item.name, item.name_en)}</h3>
          <p className="mt-1 text-xs text-text-secondary">{L(item.description, item.description_en)}</p>
          <p className="mt-2 text-xs">{item.skills.map(skillName).join(' · ')}</p>
          <button type="button" disabled={busy} onClick={() => void previewPlan(item.id)} className="mt-3 rounded-lg border border-border px-3 py-2 text-sm text-accent disabled:opacity-50">
            {L('预检方案', 'Preview composition')}
          </button>
        </article>)}
      </div>
      {preview && <div className="mt-4 rounded-lg border border-accent/40 bg-tertiary p-3 text-sm" aria-live="polite">
        <h3 className="font-semibold">{L(preview.composition.name, preview.composition.name_en)} · {L('预检结果', 'Preflight')}</h3>
        <p>{L('符合启用条件', 'Ready to enable')}: {preview.skills.filter(s => !s.missing.length).length} / {preview.skills.length}</p>
        {newCaptcha && <label className="mt-2 flex flex-wrap items-center gap-2">
          {L('验证超时（30–600 秒）', 'Verification timeout (30–600 seconds)')}
          <input type="number" min={30} max={600} disabled={busy} value={timeout || ''} aria-invalid={invalidTimeout}
            onChange={e => setTimeoutValue(Number(e.target.value))} className="w-24 rounded border border-border bg-card px-2 py-1" />
        </label>}
        <div className="mt-2 space-y-2">
          {preview.skills.map(item => <div key={item.id} className="min-w-0 border-t border-border pt-2">
            <p className="font-medium">{skillName(item.id)} · {item.enabled ? L('已启用', 'enabled') : L('将启用', 'will enable')}</p>
            <p className="break-all text-xs text-text-secondary">{L('命令', 'Commands')}: {item.commands.join(' · ') || '—'}</p>
            {!!item.required_permissions?.length && <p className="text-xs text-text-secondary">{L('权限', 'Permissions')}: {item.required_permissions.map(explain).join(' · ')}</p>}
            {!!item.missing.length && <p role="alert" className="text-xs text-danger">{item.missing.map(explain).join(' · ')}</p>}
            {item.missing.some(m => m.startsWith('can_')) && <p>{L('请在 Telegram 群管理员设置中授予机器人上述权限，再重新预检。', 'Grant these permissions in Telegram group administrators, then preview again.')}</p>}
            {item.missing.some(m => m === 'configuration_invalid' || m.startsWith('credential:')) &&
              <button type="button" className="text-accent" onClick={() => onConfigure(item.id)}>{L('修改技能配置', 'Edit skill settings')}</button>}
          </div>)}
        </div>
        <div className="mt-3 flex flex-wrap gap-2">
          <button type="button" disabled={busy || !preview.can_apply || invalidTimeout} onClick={() => void apply()} className="rounded-lg bg-accent px-3 py-2 text-white disabled:opacity-50">{L('确认应用组合', 'Apply composition')}</button>
          <button type="button" disabled={busy} onClick={() => setPreview(null)} className="rounded-lg border border-border px-3 py-2">{L('取消', 'Cancel')}</button>
        </div>
      </div>}
      {runs.length > 0 && <div className="mt-4 border-t border-border pt-3">
        <h3 className="text-sm font-semibold">{L('最近组合记录', 'Recent composition runs')}</h3>
        <ul className="mt-2 space-y-2 text-sm">
          {runs.map(item => {
            const recipe = compositions.find(value => value.id === item.composition_id);
            return <li key={item.id} className="flex flex-wrap items-center justify-between gap-2">
              <span>{recipe ? L(recipe.name, recipe.name_en) : item.composition_id} · {new Date(item.created_at).toLocaleString()}{item.reverted_at ? ` · ${L('已撤销', 'Reverted')}` : ''}</span>
              {!item.reverted_at && <button type="button" disabled={busy} onClick={() => void revert(item.id)} className="rounded-lg border border-border px-3 py-2 text-xs text-danger disabled:opacity-50">{L('撤销组合', 'Revert composition')}</button>}
            </li>;
          })}
        </ul>
      </div>}
      <p role="status" className="mt-2 text-sm text-text-secondary">{notice}</p>
    </section>
  );
}
