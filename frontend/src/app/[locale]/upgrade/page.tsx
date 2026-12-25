'use client';

import { useEffect, useState } from 'react';
import { useTranslations } from 'next-intl';
import { useRouter } from '@/i18n/navigation';
import AppShell from '@/components/layout/AppShell';
import { getPlans, createOrder, getPaymentConfigs, me } from '@/lib/api';
import type { PlanInfo, PaymentConfig, User } from '@/lib/types';
import { Crown, Shield, Zap, Check, ArrowUp, X, CreditCard, CheckCircle } from 'lucide-react';
import { cn } from '@/lib/utils';

const planIcons: Record<string, typeof Zap> = { free: Shield, pro: Zap, enterprise: Crown };
const planColors: Record<string, string> = { free: 'bg-text-secondary/10', pro: 'bg-accent/10', enterprise: 'bg-warning/10' };

export default function UpgradePage() {
  const router = useRouter();
  const t = useTranslations('upgrade');
  const tc = useTranslations('common');
  const tp = useTranslations('payment');
  const planLabel = (plan: string) => (plan ? t(`plan.${plan}`) : '');
  const channelLabel = (ch: string) => (ch ? tp(`channel.${ch}`) : '');
  const [plans, setPlans] = useState<PlanInfo[]>([]);
  const [payments, setPayments] = useState<PaymentConfig[]>([]);
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [upgrading, setUpgrading] = useState(false);
  const [msg, setMsg] = useState('');
  const [showModal, setShowModal] = useState(false);
  const [selectedPlan, setSelectedPlan] = useState('');
  const [selectedChannel, setSelectedChannel] = useState('alipay');
  const [selectedPeriod, setSelectedPeriod] = useState<'monthly' | 'yearly'>('monthly');
  const [successPlan, setSuccessPlan] = useState('');

  const priceOf = (plan: string, period: 'monthly' | 'yearly') =>
    plans.find(p => p.plan === plan)?.features?.[period === 'yearly' ? 'price_yearly' : 'price_monthly'] || '?';

  useEffect(() => {
    Promise.all([getPlans(), getPaymentConfigs(), me()])
      .then(([p, pm, u]) => { setPlans(p || []); setPayments(pm || []); setUser(u); })
      .catch(() => router.push('/login'))
      .finally(() => setLoading(false));
  }, [router]);

  const handleOpenModal = (plan: string) => {
    const enabled = payments.find(p => p.enabled);
    setSelectedPlan(plan);
    setSelectedChannel(enabled?.channel || 'alipay');
    setShowModal(true);
    setMsg('');
  };

  const handleConfirmUpgrade = async () => {
    setUpgrading(true);
    setMsg('');
    try {
      const order = await createOrder(selectedPlan, selectedChannel, selectedPeriod);
	  if (order.checkout_url) {
		window.location.assign(order.checkout_url);
		return;
	  }
      setSuccessPlan(selectedPlan);
      setShowModal(false);
      setMsg(
        '\u2705 ' +
          t('orderCreatedDetail', {
            period: selectedPeriod === 'yearly' ? t('yearly') : t('monthly'),
            channel: channelLabel(selectedChannel),
            orderId: order.id,
          }),
      );
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string } } };
      setMsg('\u274C ' + (e?.response?.data?.error || t('upgradeFailed')));
      setShowModal(false);
    }
    setUpgrading(false);
  };

  if (loading) return <AppShell title={t('title')}><div className="text-sm text-text-muted">{tc('loading')}</div></AppShell>;

  return (
    <AppShell title={t('title')} subtitle={t('subtitle')}>
      {msg && <div className={cn('p-3 rounded-lg text-sm mb-4', msg.startsWith('✅') ? 'bg-success/10 text-success' : 'bg-danger/10 text-danger')}>{msg}</div>}

      {successPlan && (
        <div className="bg-success/10 border border-success/20 rounded-card p-5 mb-6 text-center">
          <CheckCircle className="w-10 h-10 mx-auto text-success mb-2" />
          <div className="text-lg font-bold text-success">{t('orderCreated')}</div>
          <div className="text-sm text-text-secondary mt-1">{t.rich('orderCreatedHint', { plan: planLabel(successPlan), strong: (chunks) => <strong>{chunks}</strong> })}</div>
          <button onClick={() => setSuccessPlan('')} className="mt-3 text-xs text-accent hover:underline">{t('gotIt')}</button>
        </div>
      )}

      <div className="mx-auto grid max-w-4xl grid-cols-1 gap-6 md:grid-cols-3">
        {plans.sort((a, b) => {
          const order: Record<string, number> = { free: 0, pro: 1, enterprise: 2 };
          return (order[a.plan] || 0) - (order[b.plan] || 0);
        }).map((p) => {
          const Icon = planIcons[p.plan] || Shield;
          const isCurrent = user?.plan === p.plan;
          const price = p.features?.price_monthly || '0';
          const bots = p.features?.max_bots || '?';
          const chats = p.features?.max_chats || '?';
          const ai = !!p.features?.ai_assistant && p.features?.ai_assistant !== 'none';

          return (
            <div key={p.plan} className={cn(
              'bg-card border rounded-card shadow-sm p-6 flex flex-col transition-all relative overflow-hidden',
              isCurrent ? 'border-accent ring-1 ring-accent' : 'border-border hover:shadow-md',
              p.plan === 'enterprise' ? 'scale-105' : '',
            )}>
              {isCurrent && (
                <div className="absolute top-3 right-3 text-[10px] px-2 py-0.5 rounded-full bg-accent/10 text-accent font-medium">{t('currentPlan')}</div>
              )}
              <div className={cn('w-12 h-12 rounded-xl flex items-center justify-center mb-4', planColors[p.plan])}>
                <Icon className="w-6 h-6" style={{ color: p.plan === 'enterprise' ? 'var(--warning)' : 'var(--accent)' }} />
              </div>
              <h3 className="text-lg font-bold mb-1">{planLabel(p.plan)}</h3>
              <div className="text-2xl font-bold mb-4">¥{price}<span className="text-sm text-text-muted font-normal">{t('perMonth')}</span></div>

              <div className="space-y-2 mb-6 flex-1">
                <div className="flex items-center gap-2 text-sm"><Check className="w-4 h-4 text-success shrink-0" />{t('botLimit', { value: bots === '-1' ? tc('unlimited') : bots })}</div>
                <div className="flex items-center gap-2 text-sm"><Check className="w-4 h-4 text-success shrink-0" />{t('groupLimit', { value: chats === '-1' ? tc('unlimited') : chats })}</div>
                <div className="flex items-center gap-2 text-sm"><Check className={cn('w-4 h-4 shrink-0', ai ? 'text-success' : 'text-text-muted')} />{t('aiAssistant', { value: ai ? t('included') : '\u2014' })}</div>
                <div className="flex items-center gap-2 text-sm"><Check className="w-4 h-4 text-success shrink-0" />{t('allSkills', { count: 28 })}</div>
              </div>

              <button
                onClick={() => isCurrent ? null : handleOpenModal(p.plan)}
                disabled={isCurrent || upgrading}
                className={cn(
                  'w-full py-2.5 rounded-lg text-sm font-semibold transition-colors',
                  isCurrent ? 'bg-success/10 text-success cursor-default' :
                  'text-white hover:opacity-90',
                  p.plan === 'enterprise' ? 'bg-warning' : 'bg-accent',
                  upgrading && 'opacity-50',
                )}
              >
                {isCurrent ? t('currentPlan') : (
                  <span className="flex items-center justify-center gap-1"><ArrowUp className="w-4 h-4" />{t('upgradeTo', { plan: planLabel(p.plan) })}</span>
                )}
              </button>
            </div>
          );
        })}
      </div>

      {/* Payment Modal */}
      {showModal && (
      <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4">
          <div className="bg-card border border-border rounded-card shadow-lg p-6 w-full max-w-md">
            <div className="flex items-center justify-between mb-4">
              <h3 className="text-lg font-bold">{t('confirmUpgrade')}</h3>
              <button onClick={() => setShowModal(false)} className="p-1 rounded-md hover:bg-tertiary"><X className="w-4 h-4" /></button>
            </div>

            <div className="mb-4">
              <div className="text-sm font-semibold mb-2">{t('billingPeriod')}</div>
              <div className="grid grid-cols-2 gap-2">
                {(['monthly', 'yearly'] as const).map(pd => (
                  <button key={pd} onClick={() => setSelectedPeriod(pd)}
                    className={cn(
                      'px-4 py-2.5 rounded-lg border text-sm transition-colors text-center',
                      selectedPeriod === pd ? 'border-accent bg-accent/5 font-semibold' : 'border-border',
                    )}>
                    {pd === 'monthly' ? t('monthly') : t('yearly')}
                    <div className="text-xs text-text-muted mt-0.5">¥{priceOf(selectedPlan, pd)}{pd === 'monthly' ? t('perMonth') : t('perYear')}</div>
                  </button>
                ))}
              </div>
            </div>

            <div className="bg-tertiary/30 rounded-lg p-4 mb-4">
              <div className="flex items-center justify-between">
                <span className="text-sm text-text-secondary">{t('targetPlan')}</span>
                <span className="text-sm font-bold">{planLabel(selectedPlan)}</span>
              </div>
              <div className="flex items-center justify-between mt-2">
                <span className="text-sm text-text-secondary">{t('price')}</span>
                <span className="text-lg font-bold">
                  ¥{priceOf(selectedPlan, selectedPeriod)}
                  <span className="text-xs text-text-muted font-normal">{selectedPeriod === 'yearly' ? t('perYear') : t('perMonth')}</span>
                </span>
              </div>
              <div className="flex items-center justify-between mt-2">
                <span className="text-sm text-text-secondary">{t('validity')}</span>
                <span className="text-xs text-text-muted">{t('validityHint', { days: selectedPeriod === 'yearly' ? 365 : 30 })}</span>
              </div>
            </div>

            <div className="mb-4">
              <div className="text-sm font-semibold mb-2">{t('choosePayment')}</div>
              <div className="space-y-2">
                {payments.filter((p) => p.enabled).map((p) => {
                  const ch = p.channel;
                  return (
                    <button key={ch} onClick={() => setSelectedChannel(ch)}
                      className={cn(
                        'w-full flex items-center gap-3 px-4 py-3 rounded-lg border text-sm transition-colors',
                        selectedChannel === ch ? 'border-accent bg-accent/5' : 'border-border',
                      )}
                    >
                      <CreditCard className={cn('w-4 h-4', selectedChannel === ch ? 'text-accent' : 'text-text-muted')} />
                      <span className="flex-1 text-left">{channelLabel(ch)}</span>
                      {selectedChannel === ch && <Check className="w-4 h-4 text-accent" />}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="flex gap-3">
              <button onClick={() => setShowModal(false)} className="flex-1 py-2.5 rounded-lg text-sm font-medium bg-tertiary text-text-secondary">{tc('cancel')}</button>
              <button onClick={handleConfirmUpgrade} disabled={upgrading}
                className="flex-1 py-2.5 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50">
                {upgrading ? tc('processing') : t('payNow', { amount: priceOf(selectedPlan, selectedPeriod) })}
              </button>
            </div>
          </div>
        </div>
      )}
    </AppShell>
  );
}
