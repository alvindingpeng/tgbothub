'use client';
export const dynamic = 'force-dynamic';

import { useState } from 'react';
import { useTranslations } from 'next-intl';
import { useRouter } from '@/i18n/navigation';
import { login, register } from '@/lib/api';
import LangDropdown from '@/components/layout/LangDropdown';

export default function LoginPage() {
  const router = useRouter();
  const t = useTranslations('login');
  const [tab, setTab] = useState<'login' | 'register'>('login');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      if (tab === 'login') {
        await login({ email, password });
      } else {
        await register({ email, password, name });
      }
      router.push('/bots');
    } catch (err: unknown) {
      const data = (err as { response?: { data?: { error?: string; message?: string } } })?.response?.data;
      const msg = data?.error || data?.message || t('submitFailed');
      setError(msg);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen flex">
      {/* Language switcher - top right */}
      <div className="absolute top-4 right-4 z-50">
        <LangDropdown compact />
      </div>

      {/* Left - Brand */}
      <div
        className="hidden lg:flex w-1/2 items-center justify-center"
        style={{ background: 'linear-gradient(135deg, #3B82F6, #8B5CF6)' }}
      >
        <div className="text-center px-12">
          <div className="w-16 h-16 rounded-2xl mx-auto flex items-center justify-center bg-white/20 mb-6">
            <svg className="w-10 h-10 text-white" fill="currentColor" viewBox="0 0 24 24">
              <path d="M9.78 18.65l.28-4.23 7.68-6.92c.34-.31-.07-.46-.52-.19L7.74 13.3 3.64 12c-.88-.25-.89-.86.2-1.3l15.97-6.16c.73-.33 1.43.18 1.15 1.3l-2.72 12.81c-.19.91-.74 1.13-1.5.71L12.6 16.3l-1.99 1.93c-.23.23-.42.42-.83.42z" />
            </svg>
          </div>
          <h1 className="text-4xl font-bold text-white mb-4">TelegramBotHub</h1>
          <p className="text-lg text-white/80 mb-2">{t('brandTagline')}</p>
          <p className="text-sm text-white/60">{t('brandSubline')}</p>
        </div>
      </div>

      {/* Right - Form */}
      <div className="flex-1 flex items-center justify-center bg-card p-8">
        <div className="w-full max-w-sm">
          <div className="mb-8">
            <h2 className="text-2xl font-bold text-text-primary">
              {tab === 'login' ? t('signIn') : t('signUp')}
            </h2>
            <p className="text-sm text-text-secondary mt-1">
              {tab === 'login' ? t('signInSubtitle') : t('signUpSubtitle')}
            </p>
          </div>

          {/* Tabs */}
          <div className="flex gap-1 mb-6 p-1 rounded-lg bg-tertiary">
            <button
              className={`flex-1 py-2 rounded-md text-sm font-medium transition-all ${
                tab === 'login' ? 'bg-white text-text-primary shadow-sm' : 'text-text-secondary'
              }`}
              onClick={() => setTab('login')}
            >
              {t('signIn')}
            </button>
            <button
              className={`flex-1 py-2 rounded-md text-sm font-medium transition-all ${
                tab === 'register' ? 'bg-white text-text-primary shadow-sm' : 'text-text-secondary'
              }`}
              onClick={() => setTab('register')}
            >
              {t('signUp')}
            </button>
          </div>

          {error && (
            <div className="mb-4 p-3 rounded-lg bg-danger/10 text-danger text-sm">{error}</div>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            {tab === 'register' && (
              <div>
                <label className="block text-sm font-medium text-text-primary mb-1.5">{t('nameLabel')}</label>
                <input
                  type="text"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent focus:ring-1 focus:ring-accent/20"
                  placeholder={t('namePlaceholder')}
                  required
                />
              </div>
            )}
            <div>
              <label className="block text-sm font-medium text-text-primary mb-1.5">{t('emailLabel')}</label>
              <input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent focus:ring-1 focus:ring-accent/20"
                placeholder={t('emailPlaceholder')}
                required
              />
            </div>
            <div>
              <label className="block text-sm font-medium text-text-primary mb-1.5">{t('passwordLabel')}</label>
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent focus:ring-1 focus:ring-accent/20"
                placeholder={t('passwordPlaceholder')}
                required
              />
            </div>
            <button
              type="submit"
              disabled={loading}
              className="w-full py-2.5 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50 transition-colors"
            >
              {loading ? t('processing') : tab === 'login' ? t('signIn') : t('signUp')}
            </button>
          </form>

          <p className="mt-6 text-center text-xs text-text-muted">
            {tab === 'login' ? t('noAccount') : t('haveAccount')}
            <button
              className="text-accent hover:underline ml-1"
              onClick={() => setTab(tab === 'login' ? 'register' : 'login')}
            >
              {tab === 'login' ? t('signUp') : t('signIn')}
            </button>
          </p>
        </div>
      </div>
    </div>
  );
}
