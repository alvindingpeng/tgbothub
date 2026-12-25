'use client';

import { useEffect, useState } from 'react';
import api from '@/lib/api';

type Definition = Record<string, unknown>;
type Sample = { id: string; name: string; event_type: string; payload: Record<string, unknown> };
type DebugSession = { id: string; cursor: number; status: string; steps: Array<Record<string, unknown>> };

export default function StudioLab({ definition, baseline, locale, onResult }: { definition: Definition; baseline?: object; locale: string; onResult: (value: Record<string, unknown>) => void }) {
  const zh = locale === 'zh-CN';
  const [samples, setSamples] = useState<Sample[]>([]);
  const [sampleName, setSampleName] = useState('Typical message');
  const type = (definition.trigger as {type: string}).type;
  const [eventText, setEventText] = useState('');
  const fingerprint = JSON.stringify(definition);
  const [prompt, setPrompt] = useState('');
  const [session, setSession] = useState<DebugSession | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [report, setReport] = useState<{total:number;changed:number;failed:number;passed:boolean} | null>(null);

  const loadSamples = () => api.get('/automation-event-samples').then(r => setSamples(Array.isArray(r.data) ? r.data : [])).catch(() => setSamples([]));
  useEffect(() => { loadSamples(); }, []);
  useEffect(() => {
    setEventText(JSON.stringify({ event_type: type, user_id: 1, chat_id: definition.chat_id, text: type === 'message' ? 'preview' : undefined }));
  }, [type, definition.chat_id]);
  useEffect(() => { setSession(null); setReport(null); }, [fingerprint, eventText, samples]);

  const run = async (fn: () => Promise<void>) => {
    setBusy(true); setError('');
    try { await fn(); } catch (e) { setError(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };
  const parseEvent = () => JSON.parse(eventText) as Record<string, unknown>;
  const saveSample = () => run(async () => { await api.post('/automation-event-samples', { name: sampleName, event_type: type, payload: parseEvent() }); await loadSamples(); });
  const startDebug = () => run(async () => { const r = await api.post('/automation-debug-sessions', { definition, event: parseEvent(), breakpoints: [] }); setSession(r.data); });
  const advance = (mode: 'step' | 'continue') => session && run(async () => { const r = await api.post(`/automation-debug-sessions/${session.id}/${mode}`); setSession(r.data); onResult(r.data); });
  const assist = (mode: 'draft' | 'diagnose' | 'tests') => run(async () => { const r = await api.post('/automations/assist', { mode, prompt, definition }); onResult(r.data); });
  const regression = () => run(async () => {
    setReport(null);
    const matching = samples.filter(s => s.event_type === type);
    if (!matching.length) throw new Error(zh ? '请先保存此触发事件的样本' : 'Save a sample for this trigger first');
    const r = await api.post('/automations/regression', { baseline, candidate: definition, sample_ids: matching.map(s => s.id) });
    setReport(r.data);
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
      <button type="button" disabled={busy || !baseline} onClick={regression} className="rounded-lg border border-border px-3 py-1 text-xs disabled:opacity-60">{zh ? '运行样本回归' : 'Run regression'}</button>
      <span className="text-xs text-text-secondary">{baseline ? (zh ? '对比已保存规则和当前草稿' : 'Compare the saved rule and the current draft') : (zh ? '先保存规则，建立对比基线' : 'Save this rule first to establish a baseline')}</span>
    </div>
    {report && <p role="status" className={report.passed ? 'mt-2 text-xs text-success' : 'mt-2 text-xs text-danger'}>
      {zh ? '执行计划对比 · 样本' : 'Plan comparison · samples'} {report.total} · {zh ? '变化' : 'changed'} {report.changed} · {zh ? '失败' : 'failed'} {report.failed}
    </p>}
    {error && <div role="alert" className="mt-2 rounded bg-danger/10 p-2 text-xs text-danger">{error}</div>}
  </section>;
}
