'use client';

import { LogOut, Menu, Plus, Search } from 'lucide-react';
import { useTranslations } from 'next-intl';
import { useRouter } from '@/i18n/navigation';
import { useEffect, useState } from 'react';
import { Link } from '@/i18n/navigation';
import api, { logout } from '@/lib/api';
import LangDropdown from './LangDropdown';
import NotificationCenter from './NotificationCenter';

interface TopBarProps {
  title: string;
  subtitle?: string;
  onAddBot?: () => void;
  onMenu?: () => void;
  onSearch?: () => void;
}

export default function TopBar({ title, subtitle, onAddBot, onMenu, onSearch }: TopBarProps) {
  const router = useRouter();
  const t = useTranslations('topbar');

  const [counts, setCounts] = useState<{online:number;total:number} | null>(null);
  useEffect(() => {
    const load = () => api.get('/ops/online').then(({data}) => setCounts(typeof data?.online === 'number' ? data : null)).catch(() => setCounts(null));
    void load();
    const timer = setInterval(load, 30000);
    return () => clearInterval(timer);
  }, []);

  const handleLogout = async () => {
    try {
      await logout();
    } finally {
      router.replace('/login');
    }
  };

  return (
    <header
      className="h-16 flex items-center justify-between gap-3 px-3 sm:px-6 border-b border-border flex-shrink-0 bg-card"
    >
      <div className="flex min-w-0 flex-1 items-center gap-2">
        <button type="button" onClick={onMenu} className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg hover:bg-tertiary lg:hidden" aria-label="Menu"><Menu className="h-5 w-5" /></button>
        <div className="min-w-0">
        <h1 className="truncate text-base font-bold sm:text-lg">{title}</h1>
        {subtitle && <p className="truncate text-xs text-text-muted">{subtitle}</p>}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-1.5 sm:gap-3">
        <button type="button" onClick={onSearch} className="hidden h-9 items-center gap-2 rounded-lg px-2.5 text-text-secondary hover:bg-tertiary sm:flex" aria-label="Search"><Search className="h-4 w-4" /><span className="hidden text-xs lg:inline">Ctrl K</span></button>
        <Link href="/health-center" className="hidden items-center gap-2 px-3 py-1.5 rounded-lg bg-tertiary lg:flex">
          <span className={counts?.total && counts.online === counts.total ? 'text-success' : 'text-text-secondary'}>●</span>
          <span className="text-xs font-medium">{t('online')} {counts ? counts.online + '/' + counts.total : '—'}</span>
        </Link>
        {onAddBot && (
          <button
            type="button"
            onClick={onAddBot}
            aria-label={t('addBot')}
            className="flex h-9 w-9 items-center justify-center rounded-lg bg-accent text-white transition-colors hover:bg-accent-hover sm:h-auto sm:w-auto sm:gap-2 sm:px-4 sm:py-2 sm:text-sm sm:font-semibold"
          >
            <Plus className="w-4 h-4" />
            <span className="hidden sm:inline">{t('addBot')}</span>
          </button>
        )}
        <NotificationCenter />
        <LangDropdown />
        <div className="hidden h-9 w-9 items-center justify-center rounded-full text-sm font-bold sm:flex"
          style={{ background: 'linear-gradient(135deg, #3B82F6, #8B5CF6)', color: 'white' }}
        >
          A
        </div>
        <button
          type="button"
          onClick={handleLogout}
          className="w-9 h-9 rounded-lg flex items-center justify-center text-text-secondary hover:text-danger hover:bg-danger/10 transition-colors"
          title={t('logout')}
          aria-label={t('logout')}
        >
          <LogOut className="w-4 h-4" />
        </button>
      </div>
    </header>
  );
}
