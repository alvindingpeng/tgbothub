'use client';

import { useEffect, useState } from 'react';
import { useTranslations, useLocale } from 'next-intl';
import { useRouter } from '@/i18n/navigation';
import AppShell from '@/components/layout/AppShell';
import { me, changePassword, updateProfile, getUsage } from '@/lib/api';
import type { User, ProfileUsage } from '@/lib/types';
import { TIMEZONE_OPTIONS, detectBrowserTimezone } from '@/lib/timezones';
import { Key, User as UserIcon, BarChart3, Crown, Save, ArrowUp } from 'lucide-react';
import { cn } from '@/lib/utils';

const planColors: Record<string, string> = { free: 'bg-text-secondary/10 text-text-secondary', pro: 'bg-accent/10 text-accent', enterprise: 'bg-warning/10 text-warning' };

export default function ProfilePage() {
  const t = useTranslations('profile');
  const tPlan = useTranslations('upgrade.plan');
  const tc = useTranslations('common');
  const locale = useLocale();
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [usage, setUsage] = useState<ProfileUsage | null>(null);
  const [loading, setLoading] = useState(true);

  // Password form
  const [oldPwd, setOldPwd] = useState('');
  const [newPwd, setNewPwd] = useState('');
  const [pwdMsg, setPwdMsg] = useState('');
  const [changingPwd, setChangingPwd] = useState(false);

  // Profile form
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [timezone, setTimezone] = useState('');
  const [profileMsg, setProfileMsg] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    Promise.all([me(), getUsage()])
      .then(([u, ug]) => {
        setUser(u);
        setName(u.name);
        setEmail(u.email);
        setTimezone(u.timezone || detectBrowserTimezone());
        setUsage(ug);
      })
      .catch(() => router.push('/login'))
      .finally(() => setLoading(false));
  }, [router]);

  const handleChangePassword = async () => {
    if (!oldPwd || !newPwd) { setPwdMsg(t('fillAll')); return; }
    setChangingPwd(true);
    try {
      await changePassword(oldPwd, newPwd);
      setPwdMsg('\u2705 ' + t('pwdChanged'));
      setOldPwd('');
      setNewPwd('');
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string } } };
      setPwdMsg('\u274c ' + (e?.response?.data?.error || t('changeFailed')));
    }
    setChangingPwd(false);
  };

  const handleUpdateProfile = async () => {
    setSaving(true);
    try {
      const data: { name?: string; email?: string; timezone?: string } = {};
      if (name !== user?.name) data.name = name;
      if (email !== user?.email) data.email = email;
      if (timezone !== user?.timezone) data.timezone = timezone;
      if (Object.keys(data).length === 0) { setProfileMsg(t('noChanges')); setSaving(false); return; }
      const updated = await updateProfile(data);
      setUser(updated);
      setProfileMsg('\u2705 ' + t('profileUpdated'));
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string } } };
      setProfileMsg('\u274c ' + (e?.response?.data?.error || t('changeFailed')));
    }
    setSaving(false);
  };

  if (loading) return <AppShell title={t('title')}><div className="text-sm text-text-muted">{tc('loading')}</div></AppShell>;

  return (
    <AppShell title={t('title')} subtitle={t('subtitle')}>
      <div className="max-w-2xl space-y-6">

        {/* User Info Card */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center gap-4">
            <div className="w-12 h-12 rounded-lg flex items-center justify-center text-lg font-bold bg-accent text-white">
              {user?.name?.[0] || '?'}
            </div>
            <div className="flex-1">
              <h2 className="text-lg font-bold">{user?.name}</h2>
              <p className="text-sm text-text-secondary">{user?.email}</p>
            </div>
            <div className="text-right">
              <span className={cn('text-xs px-2.5 py-1 rounded-full font-medium', planColors[user?.plan || 'free'])}>
                {tPlan(user?.plan || 'free')}
              </span>
              <div className="text-xs text-text-muted mt-1">
                {user?.role === 'admin' ? t('roleAdmin') : t('roleUser')}
              </div>
              {user?.plan !== 'free' && usage?.plan_expires_at && (
                <div className={cn('text-xs mt-1',
                  new Date(usage.plan_expires_at).getTime() - Date.now() < 7 * 86400000 ? 'text-danger font-semibold' : 'text-text-muted')}>
                  {t('expiresOn', { date: new Date(usage.plan_expires_at).toLocaleDateString(locale) })}
                </div>
              )}
              {user?.plan !== 'free' && !usage?.plan_expires_at && (
                <div className="text-xs text-text-muted mt-1">{t('lifetime')}</div>
              )}
            </div>
          </div>
        </div>

        {/* Usage Card */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center gap-2 mb-3">
            <BarChart3 className="w-4 h-4 text-text-secondary" />
            <h3 className="text-sm font-semibold">{t('usage')}</h3>
          </div>
          {usage && (
            <div className="space-y-4">
              <div className="grid grid-cols-1 gap-4 text-sm sm:grid-cols-3">
                <div>
                  <div className="text-text-muted text-xs mb-1">{t('botCount')}</div>
                  <div className="font-semibold">{usage.current_bots} / {usage.max_bots === '-1' ? '∞' : usage.max_bots}</div>
                  {usage.max_bots !== '-1' && (
                    <div className="mt-1.5 h-1.5 rounded-full bg-tertiary overflow-hidden">
                      <div className="h-full rounded-full bg-accent transition-all" style={{ width: `${Math.min(100, (usage.current_bots / Number(usage.max_bots)) * 100)}%` }} />
                    </div>
                  )}
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">{t('chatCount')}</div>
                  <div className="font-semibold">{usage.current_chats} / {usage.max_chats === '-1' ? '∞' : usage.max_chats}</div>
                  {usage.max_chats !== '-1' && (
                    <div className="mt-1.5 h-1.5 rounded-full bg-tertiary overflow-hidden">
                      <div className="h-full rounded-full bg-accent transition-all" style={{ width: `${Math.min(100, (usage.current_chats / Number(usage.max_chats)) * 100)}%` }} />
                    </div>
                  )}
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">{t('totalMessages')}</div>
                  <div className="font-semibold">{usage.total_messages}</div>
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">{t('todayApi')}</div>
                  <div className="font-semibold">{usage.today_api_calls || 0}</div>
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">{t('monthApi')}</div>
                  <div className="font-semibold">{usage.month_api_calls || 0}</div>
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">{t('scheduledTasks')}</div>
                  <div className="font-semibold">
                    {usage.current_scheduled || 0} / {(usage.max_scheduled_messages === '-1') ? '∞' : (usage.max_scheduled_messages ?? '0')}
                  </div>
                  {usage.max_scheduled_messages && usage.max_scheduled_messages !== '-1' && Number(usage.max_scheduled_messages) > 0 && (
                    <div className="mt-1.5 h-1.5 rounded-full bg-tertiary overflow-hidden">
                      <div className="h-full rounded-full bg-accent transition-all" style={{ width: `${Math.min(100, ((usage.current_scheduled || 0) / Number(usage.max_scheduled_messages)) * 100)}%` }} />
                    </div>
                  )}
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">{t('todayScheduledSends')}</div>
                  <div className="font-semibold">
                    {usage.today_scheduled_sends || 0} / {(usage.max_daily_scheduled_sends === '-1') ? '∞' : (usage.max_daily_scheduled_sends ?? '0')}
                  </div>
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">{t('aiAssistant')}</div>
                  <div className="font-semibold">{!usage.ai_assistant || usage.ai_assistant === 'none' ? t('aiNone') : usage.ai_assistant}</div>
                </div>
              </div>
              {user?.plan === 'free' && (
                <div className="flex items-center justify-between p-3 rounded-lg bg-accent/5">
                  <div className="text-xs text-accent">{'\ud83d\udca1 '}{t('freeHint')}</div>
                  <a href="/upgrade" className="flex items-center gap-1 text-xs font-semibold text-white bg-accent px-3 py-1.5 rounded-lg hover:bg-accent-hover transition-colors">
                    <ArrowUp className="w-3 h-3" /> {t('upgradeCta')}
                  </a>
                </div>
              )}
            </div>
          )}
        </div>

        {/* Edit Profile */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center gap-2 mb-3">
            <UserIcon className="w-4 h-4 text-text-secondary" />
            <h3 className="text-sm font-semibold">{t('profileSection')}</h3>
          </div>
          {profileMsg && (
            <div className={cn('mb-3 p-2 rounded text-xs', profileMsg.startsWith('✅') ? 'bg-success/10 text-success' : 'bg-danger/10 text-danger')}>
              {profileMsg}
            </div>
          )}
          <div className="space-y-3">
            <div>
              <label className="block text-xs font-medium mb-1">{t('name')}</label>
              <input value={name} onChange={e => setName(e.target.value)}
                className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent" />
            </div>
            <div>
              <label className="block text-xs font-medium mb-1">{t('email')}</label>
              <input value={email} onChange={e => setEmail(e.target.value)}
                className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent" />
            </div>
            <div>
              <label className="block text-xs font-medium mb-1">{t('timezone')}</label>
              <select value={timezone} onChange={e => setTimezone(e.target.value)}
                className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent">
                {TIMEZONE_OPTIONS.map((tz) => (
                  <option key={tz} value={tz}>{tz}</option>
                ))}
              </select>
              <p className="text-[11px] text-text-muted mt-1">
                {t('timezoneHint', { tz: detectBrowserTimezone() })}
              </p>
            </div>
            <button onClick={handleUpdateProfile} disabled={saving}
              className="flex items-center gap-1.5 px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50">
              <Save className="w-4 h-4" />{saving ? tc('saving') : t('save')}
            </button>
          </div>
        </div>

        {/* Change Password */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center gap-2 mb-3">
            <Key className="w-4 h-4 text-text-secondary" />
            <h3 className="text-sm font-semibold">{t('passwordSection')}</h3>
          </div>
          {pwdMsg && (
            <div className={cn('mb-3 p-2 rounded text-xs', pwdMsg.startsWith('✅') ? 'bg-success/10 text-success' : 'bg-danger/10 text-danger')}>
              {pwdMsg}
            </div>
          )}
          <div className="space-y-3">
            <input type="password" value={oldPwd} onChange={e => setOldPwd(e.target.value)} placeholder={t('currentPassword')}
              className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent" />
            <input type="password" value={newPwd} onChange={e => setNewPwd(e.target.value)} placeholder={t('newPassword')}
              className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent" />
            <button onClick={handleChangePassword} disabled={changingPwd}
              className="flex items-center gap-1.5 px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50">
              <Key className="w-4 h-4" />{changingPwd ? t('changing') : t('passwordSection')}
            </button>
          </div>
        </div>

      </div>
    </AppShell>
  );
}
