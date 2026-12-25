'use client';

import {useCallback, useEffect, useState} from 'react';
import {useLocale} from 'next-intl';
import AppShell from '@/components/layout/AppShell';
import {toast} from '@/components/ToastViewport';
import api from '@/lib/api';

type Group = {auto_repair:boolean; chat_id:string; title:string; user_menu:string; admin_menu:string; blocked_skills:string[]; fresh:boolean; version:number; deployment_status:string; checked_at:string};
type Bot = {id:string; username:string; status:string; node:string; worker_online:boolean; node_online:boolean; webhook:string; queued:number; checked_at:string; pending_updates:number; chats:Group[]};
const button = 'rounded-lg border border-border px-3 py-2 text-sm hover:bg-tertiary disabled:opacity-50';

export default function HealthCenter() {
  const zh = useLocale() === 'zh-CN';
  const [bots,setBots] = useState<Bot[]>();
  const [busy,setBusy] = useState(false);
  const [failed,setFailed] = useState(false);
  const load = useCallback(async () => {
    try {
      const {data} = await api.get('/ops/health');
      setBots(data); setFailed(false);
    } catch { setFailed(true); }
  }, []);
  useEffect(() => {
    void load();
    const timer = setInterval(load, 15000);
    return () => clearInterval(timer);
  }, [load]);
  async function act(bot:Bot, path:string,body?:object) {
    setBusy(true);
    try {
      await api.post('/bots/' + bot.id + '/' + path,body);
      toast(zh ? '请求已提交，等待 Worker 确认' : 'Request submitted. Waiting for the worker.');
      await load();
    } catch { /* API interceptor shows request details */ } finally { setBusy(false); }
  }
  const state = (s:string) => ({ok:zh?'一致':'Matched', drift:zh?'有差异':'Drift', pending:zh?'同步中':'Pending'}[s] || (zh?'待核验':'Unknown'));
  const online = (v:boolean) => v ? (zh?'在线':'Online') : (zh?'未就绪':'Not ready');
  return <AppShell title={zh?'机器人健康中心':'Bot health'}>
    <div className="mx-auto max-w-6xl space-y-4 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p>{zh?'每 15 秒更新状态，Telegram 菜单按群轮询。':'Status refreshes every 15s. Telegram menus are checked in batches.'}</p>
        <button className={button} onClick={load}>{zh?'刷新':'Refresh'}</button>
      </div>
      {failed ? <p role="alert">{zh?'读取失败，请刷新':'Failed to load. Refresh to retry.'}</p> : !bots ? '…' : !bots.length ? (zh?'暂无机器人':'No bots') : bots.map(b =>
        <section key={b.id} className="space-y-3 rounded-card border border-border bg-card p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="break-all text-base font-semibold">@{b.username || b.id} · {b.status}</h2>
            <div className="flex flex-wrap gap-2">
              <button className={button} disabled={busy || !b.worker_online} onClick={()=>act(b,'health/check')}>{zh?'重新诊断':'Check now'}</button>
              <button className={button} disabled={busy || b.status!=='active'} onClick={()=>{if(window.confirm(zh?'确认重启此机器人？':'Restart this worker?')) void act(b,'restart');}}>{zh?'重启 Worker':'Restart worker'}</button>
            </div>
          </div>
          <div className="grid gap-2 break-words sm:grid-cols-2 xl:grid-cols-4">
            <span>{b.node} · {online(b.node_online)}</span><span>Worker · {online(b.worker_online)}</span>
            <span>Webhook · {state(b.webhook)} ({b.pending_updates ?? '—'})</span><span>{zh?'待处理任务':'Worker queue'} · {b.queued}</span>
          </div>
          <p className="text-xs text-text-secondary">{zh?'上次诊断':'Last probe'} · {b.checked_at ? new Date(b.checked_at).toLocaleString() : '—'}</p>
          {b.chats.map(g => <div key={g.chat_id} className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-3">
            <div className="min-w-0 space-y-1 break-words">
              <strong>{g.title || g.chat_id}</strong> {g.version && 'v'+g.version+' · '+g.deployment_status}
              <p>{zh?'成员菜单':'Member menu'}: {state(g.fresh?g.user_menu:'')} · {zh?'管理员菜单':'Admin menu'}: {state(g.fresh?g.admin_menu:'')}</p>
              {!!g.blocked_skills?.length && <p className="text-danger">{zh?'配置开启但被策略限制':'Blocked by policy'}: {g.blocked_skills.join(', ')}</p>}
              {g.checked_at && <time className="text-xs text-text-secondary">{new Date(g.checked_at).toLocaleString()}</time>}
            </div>
            {(g.auto_repair || (g.fresh && !!g.version)) && <label className="flex items-center gap-2 py-2">
              <input type="checkbox" checked={!!g.auto_repair} disabled={busy} onChange={()=>{if(g.auto_repair || window.confirm(zh?'连续两次发现差异时，用已发布版本自动覆盖 Telegram 菜单？每小时最多一次。':'Replace Telegram menus after two mismatches? At most once per hour.')) void act(b,'chats/'+g.chat_id+'/health/auto',{enabled:!g.auto_repair});}} />
              {zh?'自动修复菜单':'Auto-repair menus'}
            </label>}
            {g.fresh && [g.user_menu,g.admin_menu].includes('drift') && <button disabled={busy || !b.worker_online} className={button} onClick={()=>{if(window.confirm(zh?'用当前已发布配置覆盖该群 Telegram 菜单？':'Replace this group’s Telegram menus with the published configuration?')) void act(b,'chats/'+g.chat_id+'/health/repair');}}>{zh?'修复菜单':'Repair menus'}</button>}
          </div>)}
        </section>)}
    </div>
  </AppShell>;
}
