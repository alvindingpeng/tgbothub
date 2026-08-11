'use client';

import { useEffect, useState } from 'react';
import { useLocale } from 'next-intl';
import { useRouter } from '@/i18n/navigation';
import { Bell, Check, RefreshCw, X } from 'lucide-react';
import { getNotifications, markNotificationRead } from '@/lib/api';

type Notice = { id: string; kind: string; title: string; body: string; resource_type?: string; resource_id?: string; read_at?: string | null; created_at: string };
const destination = (notice: Notice) => notice.resource_type === 'automation' ? '/automation' : notice.resource_type === 'team' ? '/team' : notice.resource_type === 'node' ? '/admin' : '/team';

export default function NotificationCenter() {
  const locale = useLocale(); const zh = locale === 'zh-CN'; const router = useRouter();
  const [open, setOpen] = useState(false); const [items, setItems] = useState<Notice[]>([]); const [loading, setLoading] = useState(false); const [error, setError] = useState('');
  const load = async () => { setLoading(true); setError(''); try { const data = await getNotifications(); setItems(Array.isArray(data) ? data : []); } catch { setError(zh ? '通知加载失败' : 'Could not load notifications'); } finally { setLoading(false); } };
  useEffect(() => { load(); const timer = window.setInterval(load, 60000); return () => window.clearInterval(timer); }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const unread = items.filter(item => !item.read_at).length;
  const openNotice = async (item: Notice) => { if (!item.read_at) { await markNotificationRead(item.id); setItems(all => all.map(n => n.id === item.id ? { ...n, read_at: new Date().toISOString() } : n)); } setOpen(false); router.push(destination(item)); };
  return <div className="relative">
    <button type="button" onClick={() => setOpen(v => !v)} className="relative flex h-9 w-9 items-center justify-center rounded-lg text-text-secondary hover:bg-tertiary" aria-label={`${zh ? '通知' : 'Notifications'}${unread ? ` (${unread})` : ''}`} aria-expanded={open}>
      <Bell className="h-4 w-4" />{unread > 0 && <span className="absolute right-0.5 top-0.5 min-w-4 rounded-full bg-danger px-1 text-center text-[9px] leading-4 text-white">{unread > 9 ? '9+' : unread}</span>}
    </button>
    {open && <section className="fixed inset-x-3 top-16 z-[80] max-h-[70dvh] overflow-hidden rounded-xl border border-border bg-card shadow-xl sm:absolute sm:inset-auto sm:right-0 sm:top-11 sm:w-96" aria-label={zh ? '通知中心' : 'Notification center'}>
      <header className="flex items-center justify-between border-b border-border px-4 py-3"><strong className="text-sm">{zh ? '通知中心' : 'Notifications'}</strong><div className="flex gap-1"><button type="button" onClick={load} className="rounded-lg p-2 hover:bg-tertiary" aria-label={zh ? '刷新' : 'Refresh'}><RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} /></button><button type="button" onClick={() => setOpen(false)} className="rounded-lg p-2 hover:bg-tertiary" aria-label={zh ? '关闭' : 'Close'}><X className="h-4 w-4" /></button></div></header>
      <div className="max-h-[58dvh] overflow-y-auto p-2">{error ? <div role="alert" className="m-2 rounded-lg bg-danger/10 p-3 text-xs text-danger">{error}<button type="button" onClick={load} className="ml-2 underline">{zh ? '重试' : 'Retry'}</button></div> : loading && !items.length ? <div className="space-y-2 p-2">{[1,2,3].map(i => <div key={i} className="h-16 animate-pulse rounded-lg bg-tertiary" />)}</div> : !items.length ? <div className="px-4 py-10 text-center text-sm text-text-muted">{zh ? '暂无通知' : 'You are all caught up'}</div> : items.map(item => <button key={item.id} type="button" onClick={() => openNotice(item)} className="flex w-full gap-3 rounded-lg p-3 text-left hover:bg-tertiary"><span className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${item.read_at ? 'bg-border' : 'bg-accent'}`} /><span className="min-w-0 flex-1"><span className="block truncate text-sm font-medium">{item.title}</span><span className="mt-0.5 line-clamp-2 block text-xs text-text-secondary">{item.body}</span><span className="mt-1 block text-[10px] text-text-muted">{new Date(item.created_at).toLocaleString(locale)}</span></span>{item.read_at && <Check className="h-3.5 w-3.5 text-success" />}</button>)}</div>
    </section>}
  </div>;
}
