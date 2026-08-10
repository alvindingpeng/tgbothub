'use client';

import { useEffect, useState } from 'react';
import { useTranslations } from 'next-intl';
import { useRouter } from '@/i18n/navigation';
import Sidebar from './Sidebar';
import TopBar from './TopBar';
import { me } from '@/lib/api';

interface AppShellProps {
  children: React.ReactNode;
  title?: string;
  subtitle?: string;
  onAddBot?: () => void;
}

export default function AppShell({ children, title, subtitle, onAddBot }: AppShellProps) {
  const router = useRouter();
  const t = useTranslations('common');
  const [checked, setChecked] = useState(false);

  useEffect(() => {
    me()
      .then(() => setChecked(true))
      .catch(() => {
        router.replace('/login');
      });
  }, [router]);

  if (!checked) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-primary">
        <div className="text-sm text-text-muted">{t('loading')}</div>
      </div>
    );
  }

  return (
    <div className="flex h-screen overflow-hidden">
      <Sidebar />
      <main className="flex-1 flex flex-col overflow-hidden">
        <TopBar title={title ?? t('dashboard')} subtitle={subtitle} onAddBot={onAddBot} />
        <div className="flex-1 overflow-y-auto p-6">{children}</div>
      </main>
    </div>
  );
}
