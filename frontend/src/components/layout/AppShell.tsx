'use client';

import { useEffect, useState } from 'react';
import { useTranslations } from 'next-intl';
import { useRouter } from '@/i18n/navigation';
import Sidebar from './Sidebar';
import TopBar from './TopBar';
import { me } from '@/lib/api';
import CommandPalette from './CommandPalette';
import GuidedSetup from './GuidedSetup';
import { X } from 'lucide-react';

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
  const [menuOpen, setMenuOpen] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);

  useEffect(() => {
    me()
      .then(() => setChecked(true))
      .catch(() => {
        router.replace('/login');
      });
  }, [router]);

  useEffect(() => {
    const shortcut = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault(); setPaletteOpen(true);
      }
    };
    window.addEventListener('keydown', shortcut);
    return () => window.removeEventListener('keydown', shortcut);
  }, []);

  if (!checked) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-primary">
        <div className="text-sm text-text-muted">{t('loading')}</div>
      </div>
    );
  }

  return (
    <div className="flex min-h-[100dvh] overflow-hidden">
      <Sidebar className="hidden lg:flex" />
      {menuOpen && <div className="fixed inset-0 z-[70] lg:hidden"><button type="button" className="absolute inset-0 bg-black/35" onClick={() => setMenuOpen(false)} aria-label="Close menu backdrop" /><Sidebar className="relative h-full shadow-xl" onNavigate={() => setMenuOpen(false)} /><button type="button" onClick={() => setMenuOpen(false)} className="absolute left-[15.5rem] top-3 flex h-10 w-10 items-center justify-center rounded-lg bg-card text-text-secondary shadow-lg" aria-label="Close menu"><X className="h-5 w-5" /></button></div>}
      <main className="flex min-w-0 flex-1 flex-col overflow-hidden">
        <TopBar title={title ?? t('dashboard')} subtitle={subtitle} onAddBot={onAddBot} onMenu={() => setMenuOpen(true)} onSearch={() => setPaletteOpen(true)} />
        <div className="flex-1 overflow-y-auto p-3 sm:p-6"><GuidedSetup />{children}</div>
      </main>
      <CommandPalette open={paletteOpen} onClose={() => setPaletteOpen(false)} />
    </div>
  );
}
