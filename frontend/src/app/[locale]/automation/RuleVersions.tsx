'use client';

import {useState} from 'react';
import api from '@/lib/api';
import type {Rule} from './page';

export type Revision = {version:number; status:string; definition:Omit<Rule,'id'|'enabled'>; change_note?:string;
  review_id?:string; review_status?:string; rejection_reason?:string};

type Props = {id:string; zh:boolean; versions:Revision[]; selected:number|null;
  load:(v:Revision)=>void; refresh:()=>void};

export default function RuleVersions({id,zh,versions,selected,load,refresh}:Props) {
  const [busy,setBusy]=useState(false);
  const [reject,setReject]=useState<number>();
  const [reason,setReason]=useState('');
  const labels:Record<string,string>=zh?{draft:'草稿',pending:'待审批',approved:'已通过',rejected:'已驳回',published:'运行版本',superseded:'历史版本'}:{};
  const current=versions.find(v=>v.status==='published')?.definition;
  async function act({version,review_id}:Revision,action:string){
    const base='/automations/'+id;
    const publish=['publish','rollback'].includes(action);
    if(publish && !window.confirm((zh?'确认启用此版本？':'Activate this version?')+' v'+version))return;
    setBusy(true);
    try {
      if(publish)await api.post(base+'/versions/'+version+'/'+action);
      else if(action==='submit')await api.post(base+'/approvals',{version});
      else await api.put('/automation-approvals/'+review_id,{status:action,reason:action==='rejected'?reason.trim():''});
      setReject(undefined); setReason(''); refresh();
    } catch { /* shared API error includes request ID */ } finally { setBusy(false); }
  }
  const button='rounded-md bg-tertiary px-2 py-1.5 text-xs disabled:opacity-50';
  return <fieldset disabled={busy} className="min-w-0 space-y-2 text-xs">
    <legend className="font-semibold">{zh?'版本与审批':'Versions & review'}</legend>
    {versions.map(v=>{
      const status=v.status==='draft'&&v.review_status?v.review_status:v.status;
      const changed=current?(['name','description','bot_id','chat_id','trigger','conditions','actions','priority'] as const).filter(k=>JSON.stringify(current[k])!==JSON.stringify(v.definition[k])):[];
      return <div key={v.version} className="space-y-1.5 border-t border-border py-2 break-words">
        <strong>v{v.version} · {labels[status]||status}</strong> {selected===v.version && (zh?'已载入':'Loaded')}
        {v.rejection_reason && <p className="text-danger">{v.rejection_reason}</p>}
        {changed.length>0 && <p>{zh?'变更字段：':'Changes: '}{changed.join(', ')}</p>}
        <div className="flex flex-wrap gap-1.5">
          <button className={button} onClick={()=>load(v)}>{zh?'载入版本':'Load version'}</button>
          {['draft','rejected'].includes(status)&&<button className={button} onClick={()=>act(v,'submit')}>{zh?'提交审批':'Submit'}</button>}
          {status==='pending' && <>
            <button className={button} onClick={()=>act(v,'approved')}>{zh?'审批通过':'Approve'}</button>
            <button className={button} onClick={()=>{setReject(v.version);setReason('');}}>{zh?'驳回':'Reject'}</button>
          </>}
          {status==='approved' && <button className={button} onClick={()=>act(v,'publish')}>{zh?'发布版本':'Publish'}</button>}
          {status==='superseded' && <button className={button} onClick={()=>act(v,'rollback')}>{zh?'回滚至此版':'Restore'}</button>}
        </div>
        {reject===v.version&&status==='pending'&&<div className="space-y-1">
          <textarea className="w-full rounded border border-border bg-card p-2" aria-label={zh?'驳回理由':'Reason'} value={reason} onChange={e=>setReason(e.target.value)}/>
          <button className={button} disabled={!reason.trim()} onClick={()=>act(v,'rejected')}>{zh?'确认驳回':'Confirm rejection'}</button>
        </div>}
      </div>;
    })}
  </fieldset>;
}
