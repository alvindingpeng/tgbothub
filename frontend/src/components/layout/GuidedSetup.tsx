'use client';

import { useEffect, useState } from 'react';
import { useLocale } from 'next-intl';
import { Link } from '@/i18n/navigation';
import api, { listBots } from '@/lib/api';
import { Check, ChevronDown, Rocket, X } from 'lucide-react';

type Step = { href: string; zh: string; en: string; done: boolean };
type BotSummary = { chat_count?: number };
export default function GuidedSetup() {
  const locale = useLocale(); const zh = locale === 'zh-CN';
  const [steps, setSteps] = useState<Step[]>([]); const [open, setOpen] = useState(true); const [dismissed, setDismissed] = useState(true);
  useEffect(() => {
    setDismissed(localStorage.getItem('tbh:onboarding-dismissed') === '1');
    Promise.allSettled([listBots(), api.get('/rules').then(r => r.data), api.get('/automation-event-samples').then(r => r.data)]).then(([bots, rules, samples]) => {
      const value = <T,>(item: PromiseSettledResult<T>) => item.status === 'fulfilled' && Array.isArray(item.value) ? item.value : [];
      const b = value(bots) as BotSummary[], r = value(rules) as Array<{ enabled?: boolean }>, s = value(samples);
      setSteps([{ href:'/bots',zh:'连接机器人',en:'Connect a bot',done:b.length>0 },{ href:'/groups',zh:'绑定群组',en:'Bind a group',done:b.some(bot=>Number(bot.chat_count)>0) },{ href:'/automation',zh:'创建自动化',en:'Create an automation',done:r.length>0 },{ href:'/automation',zh:'保存测试样本',en:'Save a test sample',done:s.length>0 },{ href:'/automation',zh:'启用并发布',en:'Enable and publish',done:r.some(x=>x.enabled) }]);
    });
  }, []);
  if (dismissed || !steps.length || steps.every(s => s.done)) return null;
  const done = steps.filter(s => s.done).length;
  return <section className="mb-4 rounded-xl border border-accent/25 bg-accent/5" aria-label={zh ? '首次使用引导' : 'Getting started'}>
    <div className="flex items-center gap-3 px-4 py-3"><Rocket className="h-4 w-4 text-accent" /><button type="button" onClick={() => setOpen(v => !v)} className="flex min-w-0 flex-1 items-center gap-2 text-left"><strong className="text-sm">{zh ? '完成首次上线' : 'Launch your first automation'}</strong><span className="text-xs text-text-muted">{done}/5</span><ChevronDown className={`ml-auto h-4 w-4 transition-transform ${open ? 'rotate-180' : ''}`} /></button><button type="button" onClick={() => { localStorage.setItem('tbh:onboarding-dismissed','1'); setDismissed(true); }} className="rounded-lg p-1.5 text-text-muted hover:bg-tertiary" aria-label={zh ? '隐藏引导' : 'Hide guide'}><X className="h-4 w-4" /></button></div>
    {open && <div className="grid gap-1 border-t border-accent/15 p-2 sm:grid-cols-5">{steps.map((step,index) => <Link key={`${step.href}-${index}`} href={step.href} className={`flex items-center gap-2 rounded-lg px-3 py-2 text-xs ${step.done ? 'text-text-muted' : 'bg-card text-text-primary hover:bg-tertiary'}`}><span className={`flex h-5 w-5 shrink-0 items-center justify-center rounded-full border ${step.done ? 'border-success bg-success text-white' : 'border-border'}`}>{step.done ? <Check className="h-3 w-3" /> : index + 1}</span><span>{zh ? step.zh : step.en}</span></Link>)}</div>}
  </section>;
}
