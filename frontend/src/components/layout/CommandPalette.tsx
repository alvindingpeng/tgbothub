'use client';

import { useEffect, useMemo, useRef, useState } from 'react';
import { useLocale } from 'next-intl';
import { useRouter } from '@/i18n/navigation';
import { BarChart3, Bot, Command, Package, Search, Settings, Shield, Users, Workflow, X } from 'lucide-react';

const destinations = [
  { href: '/bots', icon: Bot, zh: '机器人', en: 'Bots', keywords: 'bot telegram 机器人' },
  { href: '/groups', icon: Users, zh: '群组', en: 'Groups', keywords: 'chat group 群组' },
  { href: '/skills', icon: Package, zh: '技能商店', en: 'Skills', keywords: 'plugin skill 技能 插件' },
  { href: '/commands', icon: Command, zh: '命令工作台', en: 'Commands', keywords: 'menu command 命令 菜单' },
  { href: '/automation', icon: Workflow, zh: '自动化 Studio', en: 'Automation Studio', keywords: 'rule workflow studio 自动化 规则' },
  { href: '/analytics', icon: BarChart3, zh: '数据分析', en: 'Analytics', keywords: 'metrics logs 数据 日志' },
  { href: '/team', icon: Users, zh: '团队协作', en: 'Team', keywords: 'member invite approval 团队 成员 审批' },
  { href: '/settings', icon: Settings, zh: '设置', en: 'Settings', keywords: 'configuration settings 设置 配置' },
  { href: '/admin', icon: Shield, zh: '管理后台', en: 'Administration', keywords: 'admin node billing 管理 节点 计费' },
] as const;

export default function CommandPalette({ open, onClose }: { open: boolean; onClose: () => void }) {
  const locale = useLocale();
  const zh = locale === 'zh-CN';
  const router = useRouter();
  const inputRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState('');
  const [active, setActive] = useState(0);
  const results = useMemo(() => {
    const q = query.trim().toLowerCase();
    return q ? destinations.filter(d => `${d.zh} ${d.en} ${d.keywords}`.toLowerCase().includes(q)) : destinations;
  }, [query]);

  useEffect(() => {
    if (!open) return;
    setQuery(''); setActive(0);
    requestAnimationFrame(() => inputRef.current?.focus());
  }, [open]);
  useEffect(() => {
    const close = (event: KeyboardEvent) => { if (event.key === 'Escape') onClose(); };
    window.addEventListener('keydown', close); return () => window.removeEventListener('keydown', close);
  }, [onClose]);
  if (!open) return null;

  const go = (href: string) => { onClose(); router.push(href); };
  return <div className="fixed inset-0 z-[90] flex items-start justify-center bg-black/35 px-4 pt-[12dvh]" role="presentation" onMouseDown={e => { if (e.target === e.currentTarget) onClose(); }}>
    <section role="dialog" aria-modal="true" aria-label={zh ? '全局命令面板' : 'Command palette'} className="w-full max-w-xl overflow-hidden rounded-xl border border-border bg-card shadow-2xl">
      <div className="flex items-center gap-3 border-b border-border px-4">
        <Search className="h-4 w-4 text-text-muted" aria-hidden="true" />
        <input ref={inputRef} value={query} onChange={e => { setQuery(e.target.value); setActive(0); }} onKeyDown={e => {
          if (e.key === 'ArrowDown') { e.preventDefault(); setActive(v => Math.min(v + 1, results.length - 1)); }
          if (e.key === 'ArrowUp') { e.preventDefault(); setActive(v => Math.max(v - 1, 0)); }
          if (e.key === 'Enter' && results[active]) go(results[active].href);
        }} placeholder={zh ? '搜索页面和功能' : 'Search pages and features'} className="h-12 flex-1 bg-transparent text-sm outline-none placeholder:text-text-muted" aria-label={zh ? '搜索页面和功能' : 'Search pages and features'} />
        <button type="button" onClick={onClose} className="rounded-lg p-2 text-text-muted hover:bg-tertiary" aria-label={zh ? '关闭' : 'Close'}><X className="h-4 w-4" /></button>
      </div>
      <div className="max-h-[55dvh] overflow-y-auto p-2">
        {results.length === 0 ? <div className="px-3 py-8 text-center text-sm text-text-muted">{zh ? '没有匹配的功能' : 'No matching features'}</div> : results.map((item, index) => <button key={item.href} type="button" onMouseEnter={() => setActive(index)} onClick={() => go(item.href)} className={`flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-left text-sm ${index === active ? 'bg-accent/10 text-accent' : 'text-text-secondary hover:bg-tertiary'}`}>
          <item.icon className="h-4 w-4" aria-hidden="true" /><span className="flex-1">{zh ? item.zh : item.en}</span><span className="text-[10px] text-text-muted">{item.href}</span>
        </button>)}
      </div>
      <div className="border-t border-border px-4 py-2 text-[10px] text-text-muted">↑ ↓ {zh ? '选择' : 'select'} &nbsp; Enter {zh ? '打开' : 'open'} &nbsp; Esc {zh ? '关闭' : 'close'}</div>
    </section>
  </div>;
}
