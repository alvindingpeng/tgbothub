'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { usePathname, useRouter } from 'next/navigation';
import {
  Home,
  Zap,
  Users,
  Package,
  Settings,
  BarChart3,
  Shield,
  ChevronDown,
  Bot as BotIcon,
  User as UserIcon,
  Crown,
} from 'lucide-react';
import { cn } from '@/lib/utils';
import { listBots, me } from '@/lib/api';
import type { BotWithStats, User } from '@/lib/types';

const navSections = [
  {
    label: '总览',
    items: [
      { icon: Home, label: 'Dashboard', href: '/' },
      { icon: Zap, label: '机器人管理', href: '/bots' },
      { icon: Users, label: '群组管理', href: '/groups' },
    ],
  },
  {
    label: '配置',
    items: [
      { icon: Package, label: '技能商店', href: '/skills' },
      { icon: Settings, label: '自动化规则', href: '/automation' },
    ],
  },
  {
    label: '运营',
    items: [
      { icon: BarChart3, label: '数据分析', href: '/analytics' },
      { icon: UserIcon, label: '用户中心', href: '/profile' },
      { icon: Shield, label: '设置', href: '/settings' },
    ],
  },
];

const adminNavSection = {
  label: '管理',
  items: [
    { icon: Shield, label: '管理后台', href: '/admin' },
  ],
};

export default function Sidebar() {
  const pathname = usePathname();
  const router = useRouter();
  const [bots, setBots] = useState<BotWithStats[]>([]);
  const [selectedBotId, setSelectedBotId] = useState<string | null>(null);
  const [dropdownOpen, setDropdownOpen] = useState(false);
  const [isAdmin, setIsAdmin] = useState(false);

  useEffect(() => {
    listBots()
      .then((data: BotWithStats[]) => {
        setBots(data || []);
        const saved = typeof window !== 'undefined' ? localStorage.getItem('selectedBotId') : null;
        if (saved && data.find((b) => b.id === saved)) {
          setSelectedBotId(saved);
        } else if (data.length > 0) {
          setSelectedBotId(data[0].id);
        }
      })
      .catch(() => {});
    me().then((u: User) => setIsAdmin(u.role === 'admin')).catch(() => {});
  }, []);

  const selectedBot = bots.find((b) => b.id === selectedBotId);

  const handleSelectBot = (botId: string) => {
    setSelectedBotId(botId);
    if (typeof window !== 'undefined') {
      localStorage.setItem('selectedBotId', botId);
    }
    setDropdownOpen(false);
    router.push(`/bots/${botId}`);
  };

  return (
    <aside className="w-60 flex-shrink-0 flex flex-col border-r border-border bg-card">
      {/* Logo */}
      <div className="h-16 flex items-center gap-2.5 px-5 border-b border-border">
        <div
          className="w-8 h-8 rounded-lg flex items-center justify-center"
          style={{ background: 'linear-gradient(135deg, #3B82F6, #229ED9)' }}
        >
          <svg className="w-5 h-5 text-white" fill="currentColor" viewBox="0 0 24 24">
            <path d="M9.78 18.65l.28-4.23 7.68-6.92c.34-.31-.07-.46-.52-.19L7.74 13.3 3.64 12c-.88-.25-.89-.86.2-1.3l15.97-6.16c.73-.33 1.43.18 1.15 1.3l-2.72 12.81c-.19.91-.74 1.13-1.5.71L12.6 16.3l-1.99 1.93c-.23.23-.42.42-.83.42z" />
          </svg>
        </div>
        <div>
          <div className="font-bold text-sm tracking-tight">TelegramBotHub</div>
          <div className="text-[10px] text-text-muted">Control Console</div>
        </div>
      </div>

      {/* Bot Switcher */}
      <div className="px-3 py-3 border-b border-border relative">
        <button
          onClick={() => setDropdownOpen(!dropdownOpen)}
          className="w-full flex items-center justify-between px-3 py-2 rounded-lg text-sm bg-tertiary hover:bg-tertiary/80 transition-colors"
        >
          <span className="flex items-center gap-2 min-w-0">
            <div className="w-6 h-6 rounded flex items-center justify-center text-xs font-bold bg-accent text-white shrink-0">
              {selectedBot ? selectedBot.first_name[0] : <BotIcon className="w-3.5 h-3.5" />}
            </div>
            <span className="truncate">
              {selectedBot ? selectedBot.first_name : '选择机器人'}
            </span>
            {selectedBot && (
              <span
                className={cn(
                  'w-2 h-2 rounded-full shrink-0',
                  selectedBot.online ? 'bg-success' : 'bg-text-muted',
                )}
              />
            )}
          </span>
          <ChevronDown className={cn('w-4 h-4 opacity-50 shrink-0 transition-transform', dropdownOpen && 'rotate-180')} />
        </button>

        {dropdownOpen && (
          <div className="absolute left-3 right-3 top-full mt-1 bg-card border border-border rounded-lg shadow-lg z-50 max-h-64 overflow-y-auto">
            {bots.length === 0 ? (
              <div className="px-3 py-4 text-center text-xs text-text-muted">
                暂无机器人
              </div>
            ) : (
              bots.map((bot) => (
                <button
                  key={bot.id}
                  onClick={() => handleSelectBot(bot.id)}
                  className={cn(
                    'w-full flex items-center gap-2 px-3 py-2 text-sm hover:bg-tertiary transition-colors first:rounded-t-lg last:rounded-b-lg',
                    bot.id === selectedBotId && 'bg-accent/5',
                  )}
                >
                  <div className="w-6 h-6 rounded flex items-center justify-center text-xs font-bold bg-accent text-white shrink-0">
                    {bot.first_name[0]}
                  </div>
                  <div className="flex-1 min-w-0 text-left">
                    <div className="text-sm truncate">{bot.first_name}</div>
                    <div className="text-[10px] text-text-muted truncate">@{bot.username}</div>
                  </div>
                  <span
                    className={cn(
                      'w-2 h-2 rounded-full shrink-0',
                      bot.online ? 'bg-success' : 'bg-text-muted',
                    )}
                  />
                </button>
              ))
            )}
            <Link
              href="/bots"
              onClick={() => setDropdownOpen(false)}
              className="flex items-center justify-center gap-1 px-3 py-2 text-xs text-accent hover:bg-tertiary border-t border-border transition-colors"
            >
              <Zap className="w-3 h-3" />
              管理所有机器人
            </Link>
          </div>
        )}
      </div>

      {/* Navigation */}
      <nav className="flex-1 overflow-y-auto py-2">
        {navSections.map((section) => (
          <div key={section.label}>
            <div className="px-3 py-1.5 mt-2 text-[10px] font-semibold uppercase tracking-wider text-text-muted">
              {section.label}
            </div>
            {section.items.map((item) => {
              const isActive =
                item.href === '/' ? pathname === '/' : pathname.startsWith(item.href);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  className={cn(
                    'flex items-center gap-3 px-5 py-2.5 text-sm nav-item',
                    isActive
                      ? 'bg-accent/10 text-accent border-r-2 border-accent font-semibold'
                      : 'text-text-secondary hover:bg-tertiary',
                  )}
                >
                  <item.icon className="w-[18px] h-[18px]" />
                  {item.label}
                </Link>
              );
            })}
          </div>
        ))}
        {/* Admin section - only for admins */}
        {isAdmin && (
          <div>
            <div className="px-3 py-1.5 mt-2 text-[10px] font-semibold uppercase tracking-wider text-text-muted">
              {adminNavSection.label}
            </div>
            {adminNavSection.items.map((item) => {
              const isActive = pathname.startsWith(item.href);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  className={cn(
                    'flex items-center gap-3 px-5 py-2.5 text-sm nav-item',
                    isActive
                      ? 'bg-accent/10 text-accent border-r-2 border-accent font-semibold'
                      : 'text-text-secondary hover:bg-tertiary',
                  )}
                >
                  <item.icon className="w-[18px] h-[18px]" />
                  {item.label}
                </Link>
              );
            })}
          </div>
        )}
      </nav>

      {/* Upgrade card */}
      <div
        className="m-3 p-4 rounded-xl"
        style={{
          background: 'linear-gradient(135deg, rgba(59,130,246,0.06), rgba(139,92,246,0.06))',
          border: '1px solid var(--border)',
        }}
      >
        <div className="text-xs font-semibold mb-1">升级到 Pro</div>
        <div className="text-[11px] text-text-secondary mb-3">
          解锁 AI 助手、高级分析与无限群组
        </div>
        <button className="w-full py-1.5 rounded-lg text-xs font-semibold text-white bg-accent hover:bg-accent-hover transition-colors">
          立即升级 →
        </button>
      </div>
    </aside>
  );
}
