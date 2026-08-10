'use client';

import { useTranslations } from 'next-intl';
import { Link } from '@/i18n/navigation';

export default function NotFound() {
  const t = useTranslations('notFound');

  return (
    <div className="min-h-screen flex flex-col items-center justify-center gap-4 bg-primary px-6 text-center">
      <div className="text-5xl font-black text-accent">404</div>
      <h1 className="text-xl font-bold">{t('title')}</h1>
      <p className="text-sm text-text-muted">{t('description')}</p>
      <Link
        href="/"
        className="mt-2 px-5 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover transition-colors"
      >
        {t('backHome')}
      </Link>
    </div>
  );
}
