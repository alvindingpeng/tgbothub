'use client';

import {useEffect, useState} from 'react';
import {useLocale} from 'next-intl';
import AppShell from '@/components/layout/AppShell';
import {toast} from '@/components/ToastViewport';
import api from '@/lib/api';

type Task = {source:string; id:string; kind:string; state:string; status:string; attempts:number|null; updated_at:string; due:string; bot_id:string; chat_id:string};
type Result = {items:Task[]; total:number; failed:number; active:number};
const control = 'rounded-lg border border-border bg-card px-3 py-2 disabled:opacity-50';

type Run = {name:string|null; version:number|null; current:boolean; reason:string|null; due_at:string|null; steps:{node:string;action:string;status:string;ms:number}[]};

function RunDetails({task,zh,busy,retry}:{task:Task;zh:boolean;busy:boolean;retry:(task:Task)=>void}) {
  const [run,setRun]=useState<Run|null>();
  async function load() {
    try {setRun((await api.get<Run>('/ops/tasks/automation/'+task.id)).data);}
    catch {setRun(null);}
  }
  return <details onToggle={e=>{if(e.currentTarget.open) void load();}} className="text-xs">
    <summary className="cursor-pointer py-1">{zh?'执行步骤':'Run steps'}</summary>
    {run===null ? <button className={control} onClick={load}>{zh?'重新加载':'Reload'}</button> : !run ? '…' : <>
      <p>{run.name || task.kind} {run.version && 'v'+run.version} {run.due_at && new Date(run.due_at).toLocaleString()}</p>
      {run.reason && <p className="text-danger">{run.reason==='delivery_unknown' ? (zh?'投递结果未知，先核实接收方。':'Outcome unknown. Check the recipient first.') : run.reason}</p>}
      <ol>{run.steps.map(s=><li key={s.node} className="py-1">{s.node} · {s.action} · {s.status} · {s.ms}ms</li>)}</ol>
      {run.due_at && ['dead','unknown'].includes(task.status) && (run.current ? <button className={control} disabled={busy} onClick={()=>retry(task)}>{task.status==='unknown'?(zh?'确认未收到并补发':'Confirm and resend'):(zh?'重试失败步骤':'Retry failed steps')}</button> : <p>{zh?'已停用或版本已变更，不可补发':'Inactive or changed version. Cannot replay.'}</p>)}
    </>}
  </details>;
}

export default function Tasks() {
  const zh = useLocale() === 'zh-CN';
  const sources:Record<string,string> = {worker:'Worker', outbox:zh?'菜单同步':'Menus', webhook:'Webhook', alert:zh?'告警':'Alerts', schedule:zh?'定时投递':'Scheduled', migration:zh?'节点迁移':'Migration', automation:zh?'自动化':'Automation', billing:zh?'订阅支付':'Billing', commerce:zh?'商城支付':'Commerce'};
  const [query,setQuery] = useState({source:'',state:'',page:1});
  const [data,setData] = useState<Result|null>();
  const [busy,setBusy] = useState(false);
  function filter(change:Partial<typeof query>) {
    setData(undefined); setQuery({...query,page:1,...change});
  }
  useEffect(()=>{
    const controller = new AbortController();
    const load = async () => {
      try {
        const response = await api.get<Result>('/ops/tasks',{params:query,signal:controller.signal});
        if (!controller.signal.aborted) setData(response.data);
      } catch { if (!controller.signal.aborted) setData(null); }
    };
    void load();
    const timer = setInterval(load,15000);
    return ()=>{controller.abort();clearInterval(timer);};
  },[query]);
  async function retry(t:Task) {
    const unknown = t.status==='unknown';
    if (!window.confirm(unknown ? (zh?'确认接收方未收到消息？补发可能重复。':'Confirm non-delivery before resending. Duplicates are possible.') : (zh?'重新排队可能重复执行，确认继续？':'Retry this task? Side effects may repeat.'))) return;
    setBusy(true);
    try {
      const path=t.source==='schedule' ? '/bots/'+t.bot_id+'/chats/'+t.chat_id+'/deliveries/'+t.id+'/retry' : '/ops/tasks/'+t.source+'/'+t.id+'/retry';
      await api.post(path+(unknown?'?confirm_not_received=true':''));
      toast(zh?'已重新排队':'Queued'); filter({});
    } catch { /* shared error toast */ } finally {setBusy(false);}
  }
  return <AppShell title={zh?'任务中心':'Task center'}>
    <div className="mx-auto max-w-6xl space-y-4 text-sm">
      <div className="flex flex-wrap gap-2">
        <select className={control} disabled={busy} aria-label={zh?'来源':'Source'} value={query.source} onChange={e=>filter({source:e.target.value})}>
          <option value="">{zh?'全部来源':'All sources'}</option>{Object.entries(sources).map(([k,v])=><option key={k} value={k}>{v}</option>)}
        </select>
        <select className={control} disabled={busy} aria-label={zh?'状态':'State'} value={query.state} onChange={e=>filter({state:e.target.value})}>
          <option value="">{zh?'全部状态':'All states'}</option><option value="active">{zh?'处理中':'Active'}</option><option value="failed">{zh?'需关注':'Needs attention'}</option><option value="done">{zh?'已结束':'Finished'}</option>
        </select>
        <button className={control} onClick={()=>filter(query)}>{zh?'刷新':'Refresh'}</button>
      </div>
      {data===null ? <p role="alert">{zh?'读取失败，请刷新':'Refresh to retry'}</p> : !data ? '…' : <>
        <p role="status">{zh?'处理中':'Active'} {data.active} · {zh?'需关注':'Needs attention'} {data.failed} · {zh?'筛选结果':'Results'} {data.total}</p>
        {!data.items.length && <p>{zh?'暂无匹配任务':'No matching tasks'}</p>}
        <ul className="divide-y divide-border rounded-card bg-card px-4">
          {data.items.map(t=><li key={t.source+t.id} className="flex flex-wrap items-center justify-between gap-3 py-4">
            <div className="min-w-0 space-y-1 break-all">
              <strong>{sources[t.source]}</strong> {t.source!==t.kind && t.kind} · <span className={t.state==='failed'?'text-danger':''}>{t.status}</span>
              {t.source==='automation' && <RunDetails key={t.updated_at} task={t} zh={zh} busy={busy} retry={retry}/>}
              <p className="text-xs text-text-secondary">{new Date(t.updated_at).toLocaleString()} {t.attempts!=null && ' · '+(zh?'尝试 ':'Attempts ')+t.attempts}</p>
              <details className="text-xs"><summary className="cursor-pointer py-1">{zh?'任务详情':'Details'}</summary>ID: {t.id}{t.bot_id && <p>Bot: {t.bot_id}</p>}{t.chat_id && <p>Chat: {t.chat_id}</p>}{['retry','pending'].includes(t.status) && t.due && <p>{zh?'计划时间':'Due'}: {new Date(t.due).toLocaleString()}</p>}</details>
            </div>
            {((t.status==='dead' && ['worker','webhook','alert','outbox'].includes(t.source)) || (t.source==='schedule' && t.state==='failed')) && <button className={control} disabled={busy} onClick={()=>retry(t)}>{t.status==='unknown'?(zh?'确认未收到并补发':'Confirm and resend'):(zh?'重试':'Retry')}</button>}
          </li>)}
        </ul>
        <div className="flex items-center justify-center gap-4"><button className={control} disabled={busy||query.page===1} onClick={()=>filter({page:query.page-1})}>{zh?'上一页':'Previous'}</button>{query.page}<button className={control} disabled={busy||query.page*30>=data.total} onClick={()=>filter({page:query.page+1})}>{zh?'下一页':'Next'}</button></div>
      </>}
    </div>
  </AppShell>;
}
