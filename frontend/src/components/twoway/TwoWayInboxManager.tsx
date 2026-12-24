'use client';

import {useEffect, useState} from 'react';
import {useLocale} from 'next-intl';
import {getTwoWayInbox, getTwoWayConversations, updateTwoWayInbox, setTwoWayBlocked} from '@/lib/api';
import {MessageCircle, Save} from 'lucide-react';

type Config = {owner_telegram_user_id:number; operator_telegram_user_ids:number[]; enabled:boolean; welcome_message:string; rate_limit_per_minute:number};
type Conversation = {telegram_user_id:number; username:string; display_name:string; last_message_at:string; assigned_operator_telegram_user_id:number; blocked:boolean};

export default function TwoWayInboxManager({botId}:{botId:string}) {
  const locale = useLocale().toLowerCase();
  const zh = locale.startsWith('zh') || locale === 'cn';
  const [config, setConfig] = useState<Config | null>(null);
  const [items, setItems] = useState<Conversation[]>([]);
  const [saving, setSaving] = useState(false);
  const load = () => Promise.all([getTwoWayInbox(botId), getTwoWayConversations(botId)]).then(([c, list]) => {setConfig(c); setItems(list || []);});
  useEffect(() => { load().catch(() => setConfig(null)); }, [botId]);
  if (!config) return null;
  const save = async () => {setSaving(true); try {await updateTwoWayInbox(botId, config); await load();} finally {setSaving(false);}};
  const toggleBlock = async (item:Conversation) => {await setTwoWayBlocked(botId, item.telegram_user_id, !item.blocked); await load();};
  return <div className="bg-card border border-border rounded-card shadow-sm p-5 space-y-4">
    <div className="flex items-center justify-between">
      <div className="flex items-center gap-2"><MessageCircle className="w-4 h-4 text-accent"/><h3 className="text-sm font-semibold">{zh?'双向私聊收件箱':'Two-way Inbox'}</h3></div>
      <label className="flex items-center gap-2 text-xs"><input type="checkbox" checked={config.enabled} onChange={e=>setConfig({...config,enabled:e.target.checked})}/>{zh?'启用':'Enabled'}</label>
    </div>
    <p className="text-xs text-text-muted">{zh?'用户私聊会转发给指定运营人员；运营人员必须回复被转发的消息，系统才会回传给原用户。':'Private messages are relayed to the operator. Reply to a relayed message to send it back to the original user.'}</p>
    <div className="grid md:grid-cols-2 gap-3">
      <label className="text-xs text-text-secondary">{zh?'默认接收者 Telegram 用户 ID':'Default operator Telegram user ID'}<input className="mt-1 w-full px-3 py-2 rounded-lg border border-border bg-tertiary" type="number" value={config.owner_telegram_user_id || ''} onChange={e=>setConfig({...config,owner_telegram_user_id:Number(e.target.value)})}/></label>
      <label className="text-xs text-text-secondary">{zh?'其他客服 Telegram 用户 ID（逗号分隔）':'Additional operator Telegram user IDs (comma-separated)'}<input className="mt-1 w-full px-3 py-2 rounded-lg border border-border bg-tertiary" type="text" value={(config.operator_telegram_user_ids || []).filter(id=>id!==config.owner_telegram_user_id).join(', ')} onChange={e=>setConfig({...config,operator_telegram_user_ids:e.target.value.split(',').map(v=>Number(v.trim())).filter(id=>Number.isSafeInteger(id)&&id>0)})}/></label>
      <label className="text-xs text-text-secondary">{zh?'每用户每分钟上限':'Per-user messages/minute'}<input className="mt-1 w-full px-3 py-2 rounded-lg border border-border bg-tertiary" type="number" min={1} max={60} value={config.rate_limit_per_minute} onChange={e=>setConfig({...config,rate_limit_per_minute:Number(e.target.value)})}/></label>
    </div>
    <label className="block text-xs text-text-secondary">{zh?'首次私聊欢迎语（可选）':'First-message welcome (optional)'}<textarea className="mt-1 w-full px-3 py-2 rounded-lg border border-border bg-tertiary" rows={2} maxLength={1000} value={config.welcome_message} onChange={e=>setConfig({...config,welcome_message:e.target.value})}/></label>
    <button onClick={save} disabled={saving || config.owner_telegram_user_id<=0} className="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-accent text-white disabled:opacity-50"><Save className="w-3.5 h-3.5"/>{saving?(zh?'保存中…':'Saving…'):(zh?'保存配置':'Save')}</button>
    {items.length > 0 && <div className="border-t border-border pt-4"><h4 className="text-xs font-semibold mb-2">{zh?'最近会话':'Recent conversations'}</h4><div className="space-y-2">{items.slice(0,10).map(item=><div key={item.telegram_user_id} className="flex items-center justify-between text-xs bg-tertiary rounded-lg px-3 py-2"><div><span className="font-medium">{item.display_name || item.username || item.telegram_user_id}</span>{item.username&&<span className="text-text-muted ml-2">@{item.username}</span>}<span className="block text-text-muted">{zh?'负责客服':'Assigned'}: {item.assigned_operator_telegram_user_id}</span></div><button onClick={()=>toggleBlock(item)} className={item.blocked?'text-success':'text-danger'}>{item.blocked?(zh?'解除':'Unblock'):(zh?'拉黑':'Block')}</button></div>)}</div></div>}
  </div>;
}
