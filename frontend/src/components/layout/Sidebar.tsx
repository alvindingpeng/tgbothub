'use client';

import { useEffect, useState } from 'react';
import { useTranslations } from 'next-intl';
import { Link } from '@/i18n/navigation';
import { usePathname, useRouter } from '@/i18n/navigation';
import {
  Activity,
  ListChecks,
  BarChart3,
  Bot as BotIcon,
  ChevronDown,
  Home,
  Package,
  Settings,
  Shield,
  User as UserIcon,
  Users,
  Zap,
} from 'lucide-react';
import { cn } from '@/lib/utils';
import { listBots, me } from '@/lib/api';
import type { BotWithStats, User } from '@/lib/types';

const navSections = [
  {
    key: 'overview',
    items: [
      { icon: Home, key: 'bots', href: '/bots' },
      { icon: Users, key: 'groups', href: '/groups' },
    ],
  },
  {
    key: 'configuration',
    items: [
      { icon: Package, key: 'skills', href: '/skills' },
      { icon: Settings, key: 'automation', href: '/automation' },
    ],
  },
  {
    key: 'operations',
    items: [
      { icon: Activity, key: 'health', href: '/health-center' },
      { icon: ListChecks, key: 'tasks', href: '/tasks' },
      { icon: BarChart3, key: 'analytics', href: '/analytics' },
      { icon: UserIcon, key: 'profile', href: '/profile' },
	  { icon: Users, key: 'team', href: '/team' },
      { icon: Shield, key: 'settings', href: '/settings' },
    ],
  },
] as const;

const adminNavSection = {
  key: 'administration',
  items: [{ icon: Shield, key: 'admin', href: '/admin' }],
} as const;

const appVersion = process.env.NEXT_PUBLIC_APP_VERSION || 'dev';

export default function Sidebar({ className, onNavigate }: { className?: string; onNavigate?: () => void }) {
  const t = useTranslations('nav');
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
        if (saved && data.find((bot) => bot.id === saved)) {
          setSelectedBotId(saved);
        } else if (data.length > 0) {
          setSelectedBotId(data[0].id);
        }
      })
      .catch(() => {});

    me()
      .then((user: User) => setIsAdmin(user.role === 'admin'))
      .catch(() => {});
  }, []);

  const selectedBot = bots.find((bot) => bot.id === selectedBotId);

  const handleSelectBot = (botId: string) => {
    setSelectedBotId(botId);
    if (typeof window !== 'undefined') {
      localStorage.setItem('selectedBotId', botId);
    }
    setDropdownOpen(false);
    router.push(`/bots/${botId}`);
  };

  return (
    <aside className={cn('w-60 flex-shrink-0 flex flex-col border-r border-border bg-card', className)}>
      <div className="h-16 flex items-center gap-2.5 px-5 border-b border-border">
        <div
          className="w-8 h-8 rounded-lg flex items-center justify-center text-white"
          style={{ background: 'linear-gradient(135deg, #3B82F6, #229ED9)' }}
        >
          <BotIcon className="w-5 h-5" />
        </div>
        <div>
          <div className="font-bold text-sm tracking-tight">TelegramBotHub</div>
          <div className="text-[10px] text-text-muted">Control Console · v{appVersion}</div>
        </div>
      </div>

      <div className="px-3 py-3 border-b border-border relative">
        <button
          type="button"
          onClick={() => setDropdownOpen((open) => !open)}
          className="w-full flex items-center justify-between px-3 py-2 rounded-lg text-sm bg-tertiary hover:bg-tertiary/80 transition-colors"
        >
          <span className="flex items-center gap-2 min-w-0">
            <div className="w-6 h-6 rounded flex items-center justify-center text-xs font-bold bg-accent text-white shrink-0">
              {selectedBot ? selectedBot.first_name[0] : <BotIcon className="w-3.5 h-3.5" />}
            </div>
            <span className="truncate">{selectedBot ? selectedBot.first_name : t('selectBot')}</span>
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
              <div className="px-3 py-4 text-center text-xs text-text-muted">{t('noBots')}</div>
            ) : (
              bots.map((bot) => (
                <button
                  key={bot.id}
                  type="button"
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
              {t('manageAllBots')}
            </Link>
          </div>
        )}
      </div>

      <nav className="flex-1 overflow-y-auto py-2">
        {navSections.map((section) => (
          <div key={section.key}>
            <div className="px-3 py-1.5 mt-2 text-[10px] font-semibold uppercase tracking-wider text-text-muted">
              {t(`section.${section.key}`)}
            </div>
            {section.items.map((item) => {
              const isActive = pathname.startsWith(item.href);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  onClick={onNavigate}
                  className={cn(
                    'flex items-center gap-3 px-5 py-2.5 text-sm nav-item',
                    isActive
                      ? 'bg-accent/10 text-accent border-r-2 border-accent font-semibold'
                      : 'text-text-secondary hover:bg-tertiary',
                  )}
                >
                  <item.icon className="w-[18px] h-[18px]" />
				  {item.key === 'team' ? '团队协作' : t(`item.${item.key}`)}
                </Link>
              );
            })}
          </div>
        ))}

        {isAdmin && (
          <div>
            <div className="px-3 py-1.5 mt-2 text-[10px] font-semibold uppercase tracking-wider text-text-muted">
              {t(`section.${adminNavSection.key}`)}
            </div>
            {adminNavSection.items.map((item) => {
              const isActive = pathname.startsWith(item.href);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  onClick={onNavigate}
                  className={cn(
                    'flex items-center gap-3 px-5 py-2.5 text-sm nav-item',
                    isActive
                      ? 'bg-accent/10 text-accent border-r-2 border-accent font-semibold'
                      : 'text-text-secondary hover:bg-tertiary',
                  )}
                >
                  <item.icon className="w-[18px] h-[18px]" />
                  {t(`item.${item.key}`)}
                </Link>
              );
            })}
          </div>
        )}
      </nav>

      <div
        className="m-3 p-4 rounded-xl"
        style={{
          background: 'linear-gradient(135deg, rgba(59,130,246,0.06), rgba(139,92,246,0.06))',
          border: '1px solid var(--border)',
        }}
      >
        <div className="text-xs font-semibold mb-1">{t('upgradeTitle')}</div>
        <div className="text-[11px] text-text-secondary mb-3">
          {t('upgradeDesc')}
        </div>
        <Link
          href="/upgrade"
          className="block w-full py-1.5 rounded-lg text-center text-xs font-semibold text-white bg-accent hover:bg-accent-hover transition-colors"
        >
          {t('upgradeCta')}
        </Link>
      </div>
    </aside>
  );
}
