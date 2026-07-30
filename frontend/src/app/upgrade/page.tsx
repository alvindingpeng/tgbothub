'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import AppShell from '@/components/layout/AppShell';
import { getPlans, createOrder, getPaymentConfigs, me } from '@/lib/api';
import { paymentChannelLabel } from '@/lib/payment';
import type { PlanInfo, PaymentConfig, User } from '@/lib/types';
import { Crown, Shield, Zap, Check, ArrowUp, X, CreditCard, CheckCircle } from 'lucide-react';
import { cn } from '@/lib/utils';

const planIcons: Record<string, typeof Zap> = { free: Shield, pro: Zap, enterprise: Crown };
const planColors: Record<string, string> = { free: 'bg-text-secondary/10', pro: 'bg-accent/10', enterprise: 'bg-warning/10' };
const planLabels: Record<string, string> = { free: '免费版', pro: '专业版', enterprise: '企业版' };

export default function UpgradePage() {
  const router = useRouter();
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
      setSuccessPlan(selectedPlan);
      setShowModal(false);
      setMsg(`✅ 订单已创建（${selectedPeriod === 'yearly' ? '年付' : '月付'}），等待 ${paymentChannelLabel(selectedChannel)} 支付回调确认。订单号：${order.id}`);
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string } } };
      setMsg('❌ ' + (e?.response?.data?.error || '升级失败'));
      setShowModal(false);
    }
    setUpgrading(false);
  };

  if (loading) return <AppShell title="升级方案"><div className="text-sm text-text-muted">加载中...</div></AppShell>;

  return (
    <AppShell title="升级方案" subtitle="选择适合你的会员等级，解锁更多功能">
      {msg && <div className={cn('p-3 rounded-lg text-sm mb-4', msg.startsWith('✅') ? 'bg-success/10 text-success' : 'bg-danger/10 text-danger')}>{msg}</div>}

      {successPlan && (
        <div className="bg-success/10 border border-success/20 rounded-card p-5 mb-6 text-center">
          <CheckCircle className="w-10 h-10 mx-auto text-success mb-2" />
          <div className="text-lg font-bold text-success">订单已创建</div>
          <div className="text-sm text-text-secondary mt-1">支付确认后将自动升级到 <strong>{planLabels[successPlan]}</strong> 等级</div>
          <button onClick={() => setSuccessPlan('')} className="mt-3 text-xs text-accent hover:underline">知道了</button>
        </div>
      )}

      <div className="grid grid-cols-3 gap-6 max-w-4xl mx-auto">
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
                <div className="absolute top-3 right-3 text-[10px] px-2 py-0.5 rounded-full bg-accent/10 text-accent font-medium">当前方案</div>
              )}
              <div className={cn('w-12 h-12 rounded-xl flex items-center justify-center mb-4', planColors[p.plan])}>
                <Icon className="w-6 h-6" style={{ color: p.plan === 'enterprise' ? 'var(--warning)' : 'var(--accent)' }} />
              </div>
              <h3 className="text-lg font-bold mb-1">{planLabels[p.plan]}</h3>
              <div className="text-2xl font-bold mb-4">¥{price}<span className="text-sm text-text-muted font-normal">/月</span></div>

              <div className="space-y-2 mb-6 flex-1">
                <div className="flex items-center gap-2 text-sm"><Check className="w-4 h-4 text-success shrink-0" />Bot 上限：{bots === '-1' ? '无限' : bots} 个</div>
                <div className="flex items-center gap-2 text-sm"><Check className="w-4 h-4 text-success shrink-0" />群组上限：{chats === '-1' ? '无限' : chats} 个</div>
                <div className="flex items-center gap-2 text-sm"><Check className={cn('w-4 h-4 shrink-0', ai ? 'text-success' : 'text-text-muted')} />AI 助手：{ai ? '已包含' : '—'}</div>
                <div className="flex items-center gap-2 text-sm"><Check className="w-4 h-4 text-success shrink-0" />全部 27 个技能</div>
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
                {isCurrent ? '当前方案' : (
                  <span className="flex items-center justify-center gap-1"><ArrowUp className="w-4 h-4" />升级到 {planLabels[p.plan]}</span>
                )}
              </button>
            </div>
          );
        })}
      </div>

      {/* Payment Modal */}
      {showModal && (
        <div className="fixed inset-0 bg-black/30 flex items-center justify-center z-50">
          <div className="bg-card border border-border rounded-card shadow-lg p-6 w-full max-w-md">
            <div className="flex items-center justify-between mb-4">
              <h3 className="text-lg font-bold">确认升级</h3>
              <button onClick={() => setShowModal(false)} className="p-1 rounded-md hover:bg-tertiary"><X className="w-4 h-4" /></button>
            </div>

            <div className="mb-4">
              <div className="text-sm font-semibold mb-2">付费周期</div>
              <div className="grid grid-cols-2 gap-2">
                {(['monthly', 'yearly'] as const).map(pd => (
                  <button key={pd} onClick={() => setSelectedPeriod(pd)}
                    className={cn(
                      'px-4 py-2.5 rounded-lg border text-sm transition-colors text-center',
                      selectedPeriod === pd ? 'border-accent bg-accent/5 font-semibold' : 'border-border',
                    )}>
                    {pd === 'monthly' ? '月付' : '年付'}
                    <div className="text-xs text-text-muted mt-0.5">¥{priceOf(selectedPlan, pd)}{pd === 'monthly' ? '/月' : '/年'}</div>
                  </button>
                ))}
              </div>
            </div>

            <div className="bg-tertiary/30 rounded-lg p-4 mb-4">
              <div className="flex items-center justify-between">
                <span className="text-sm text-text-secondary">升级方案</span>
                <span className="text-sm font-bold">{planLabels[selectedPlan]}</span>
              </div>
              <div className="flex items-center justify-between mt-2">
                <span className="text-sm text-text-secondary">费用</span>
                <span className="text-lg font-bold">
                  ¥{priceOf(selectedPlan, selectedPeriod)}
                  <span className="text-xs text-text-muted font-normal">{selectedPeriod === 'yearly' ? '/年' : '/月'}</span>
                </span>
              </div>
              <div className="flex items-center justify-between mt-2">
                <span className="text-sm text-text-secondary">有效期</span>
                <span className="text-xs text-text-muted">支付成功后 {selectedPeriod === 'yearly' ? '+365 天' : '+30 天'}（同等级续费自动顺延）</span>
              </div>
            </div>

            <div className="mb-4">
              <div className="text-sm font-semibold mb-2">选择支付方式</div>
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
                      <span className="flex-1 text-left">{paymentChannelLabel(ch)}</span>
                      {selectedChannel === ch && <Check className="w-4 h-4 text-accent" />}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="flex gap-3">
              <button onClick={() => setShowModal(false)} className="flex-1 py-2.5 rounded-lg text-sm font-medium bg-tertiary text-text-secondary">取消</button>
              <button onClick={handleConfirmUpgrade} disabled={upgrading}
                className="flex-1 py-2.5 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50">
                {upgrading ? '处理中...' : `确认支付 ¥${priceOf(selectedPlan, selectedPeriod)}`}
              </button>
            </div>
          </div>
        </div>
      )}
    </AppShell>
  );
}
