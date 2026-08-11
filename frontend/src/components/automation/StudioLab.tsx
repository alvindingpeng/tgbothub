'use client';

import { useEffect, useState } from 'react';
import api from '@/lib/api';

type Definition = Record<string, unknown>;
type Sample = { id: string; name: string; event_type: string; payload: Record<string, unknown> };
type DebugSession = { id: string; cursor: number; status: string; steps: Array<Record<string, unknown>> };

export default function StudioLab({ definition, locale, onResult }: { definition: Definition; locale: string; onResult: (value: Record<string, unknown>) => void }) {
  const zh = locale === 'zh-CN';
  const [samples, setSamples] = useState<Sample[]>([]);
  const [sampleName, setSampleName] = useState('Typical message');
  const [eventText, setEventText] = useState('{"text":"preview","user_id":1,"chat_id":1}');
  const [prompt, setPrompt] = useState('');
  const [session, setSession] = useState<DebugSession | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const loadSamples = () => api.get('/automation-event-samples').then(r => setSamples(Array.isArray(r.data) ? r.data : [])).catch(() => setSamples([]));
  useEffect(() => { loadSamples(); }, []);

  const run = async (fn: () => Promise<void>) => {
    setBusy(true); setError('');
    try { await fn(); } catch (e) { setError(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };
  const parseEvent = () => JSON.parse(eventText) as Record<string, unknown>;
  const saveSample = () => run(async () => { await api.post('/automation-event-samples', { name: sampleName, event_type: 'message', payload: parseEvent() }); await loadSamples(); });
  const startDebug = () => run(async () => { const r = await api.post('/automation-debug-sessions', { definition, event: parseEvent(), breakpoints: [] }); setSession(r.data); });
  const advance = (mode: 'step' | 'continue') => session && run(async () => { const r = await api.post(`/automation-debug-sessions/${session.id}/${mode}`); setSession(r.data); onResult(r.data); });
  const assist = (mode: 'draft' | 'diagnose' | 'tests') => run(async () => { const r = await api.post('/automations/assist', { mode, prompt, definition }); onResult(r.data); });
  const regression = () => run(async () => {
    if (!samples.length) throw new Error(zh ? '请先保存至少一个事件样本' : 'Save at least one event sample first');
    const r = await api.post('/automations/regression', { baseline: definition, candidate: definition, sample_ids: samples.map(s => s.id) }); onResult(r.data);
  });

  return <section className="mb-3 rounded-xl border border-border bg-card p-3" data-testid="studio-lab">
    <div className="flex flex-wrap items-center gap-2">
      <strong className="text-sm">{zh ? 'Studio 验证实验室' : 'Studio Validation Lab'}</strong>
      <span className="text-[10px] text-text-secondary">{zh ? '样本脱敏 · 服务端单步 · 回归门禁 · 人工审核草稿' : 'Sanitized samples · server-side stepping · regression gates · review-only drafts'}</span>
    </div>
    <div className="mt-3 grid gap-3 lg:grid-cols-2">
      <div>
        <label className="block text-xs font-medium">{zh ? '事件样本 JSON（保存时自动脱敏）' : 'Event sample JSON (sanitized on save)'}</label>
        <textarea value={eventText} onChange={e => setEventText(e.target.value)} rows={3} className="mt-1 w-full rounded-lg border border-border bg-tertiary p-2 font-mono text-xs" />
        <div className="mt-2 flex gap-2"><input value={sampleName} onChange={e => setSampleName(e.target.value)} className="min-w-0 flex-1 rounded-lg border border-border bg-tertiary px-2 text-xs" />
          <button type="button" disabled={busy} onClick={saveSample} className="rounded-lg border border-border px-3 py-1 text-xs">{zh ? '保存样本' : 'Save sample'}</button></div>
        <div className="mt-2 text-[10px] text-text-secondary">{samples.length} {zh ? '个可复用样本' : 'reusable samples'}</div>
      </div>
      <div>
        <label className="block text-xs font-medium">{zh ? '智能草稿助手（绝不自动发布）' : 'Draft assistant (never auto-publishes)'}</label>
        <textarea value={prompt} onChange={e => setPrompt(e.target.value)} rows={3} placeholder={zh ? '描述自动化目标…' : 'Describe the automation goal…'} className="mt-1 w-full rounded-lg border border-border bg-tertiary p-2 text-xs" />
        <div className="mt-2 flex flex-wrap gap-2"><button type="button" disabled={busy} onClick={() => assist('draft')} className="rounded-lg bg-accent px-3 py-1 text-xs text-white">{zh ? '生成草稿' : 'Draft'}</button><button type="button" disabled={busy} onClick={() => assist('diagnose')} className="rounded-lg border border-border px-3 py-1 text-xs">{zh ? '诊断' : 'Diagnose'}</button><button type="button" disabled={busy} onClick={() => assist('tests')} className="rounded-lg border border-border px-3 py-1 text-xs">{zh ? '生成测试' : 'Generate tests'}</button></div>
      </div>
    </div>
    <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-border pt-3">
      {!session && <button type="button" disabled={busy} onClick={startDebug} className="rounded-lg border border-border px-3 py-1 text-xs">{zh ? '创建调试会话' : 'Start debug session'}</button>}
      {session && <><span className="text-xs">{session.status} · cursor {session.cursor}</span><button type="button" disabled={busy || session.status === 'completed'} onClick={() => advance('step')} className="rounded-lg border border-border px-3 py-1 text-xs">{zh ? '单步' : 'Step'}</button><button type="button" disabled={busy || session.status === 'completed'} onClick={() => advance('continue')} className="rounded-lg border border-border px-3 py-1 text-xs">{zh ? '继续' : 'Continue'}</button></>}
      <button type="button" disabled={busy} onClick={regression} className="rounded-lg border border-border px-3 py-1 text-xs">{zh ? '运行样本回归' : 'Run regression'}</button>
    </div>
    {error && <div role="alert" className="mt-2 rounded bg-danger/10 p-2 text-xs text-danger">{error}</div>}
  </section>;
}
