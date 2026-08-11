'use client';

import { LogOut, Menu, Plus, Search } from 'lucide-react';
import { useTranslations } from 'next-intl';
import { useRouter } from '@/i18n/navigation';
import { logout } from '@/lib/api';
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
      <div className="flex min-w-0 items-center gap-2">
        <button type="button" onClick={onMenu} className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg hover:bg-tertiary md:hidden" aria-label="Menu"><Menu className="h-5 w-5" /></button>
        <div className="min-w-0">
        <h1 className="truncate text-base font-bold sm:text-lg">{title}</h1>
        {subtitle && <p className="text-xs text-text-muted">{subtitle}</p>}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-1.5 sm:gap-3">
        <button type="button" onClick={onSearch} className="flex h-9 items-center gap-2 rounded-lg px-2.5 text-text-secondary hover:bg-tertiary" aria-label="Search"><Search className="h-4 w-4" /><span className="hidden text-xs lg:inline">Ctrl K</span></button>
        <div className="hidden items-center gap-2 px-3 py-1.5 rounded-lg bg-tertiary lg:flex">
          <div className="w-2 h-2 rounded-full pulse-dot bg-success" />
          <span className="text-xs font-medium">{t('allOnline')}</span>
        </div>
        {onAddBot && (
          <button
            onClick={onAddBot}
            className="px-4 py-2 rounded-lg text-sm font-semibold text-white flex items-center gap-2 bg-accent hover:bg-accent-hover transition-colors"
          >
            <Plus className="w-4 h-4" />
            {t('addBot')}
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
