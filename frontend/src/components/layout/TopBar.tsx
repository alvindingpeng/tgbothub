'use client';

import { LogOut, Plus } from 'lucide-react';
import { useTranslations } from 'next-intl';
import { useRouter } from '@/i18n/navigation';
import { logout } from '@/lib/api';
import LangDropdown from './LangDropdown';

interface TopBarProps {
  title: string;
  subtitle?: string;
  onAddBot?: () => void;
}

export default function TopBar({ title, subtitle, onAddBot }: TopBarProps) {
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
      className="h-16 flex items-center justify-between px-6 border-b border-border flex-shrink-0 bg-card"
    >
      <div>
        <h1 className="text-lg font-bold">{title}</h1>
        {subtitle && <p className="text-xs text-text-muted">{subtitle}</p>}
      </div>
      <div className="flex items-center gap-3">
        <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-tertiary">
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
        <LangDropdown />
        <div
          className="w-9 h-9 rounded-full flex items-center justify-center text-sm font-bold"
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
