'use client';

import { useEffect, useState, useCallback } from 'react';
import { useTranslations } from 'next-intl';
import AppShell from '@/components/layout/AppShell';
import api from '@/lib/api';
import {
  AreaChart,
  Area,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ResponsiveContainer,
  PieChart,
  Pie,
  Cell,
  BarChart,
  Bar,
} from 'recharts';
import { Activity, MessageSquare, Users, Shield, Bot, RefreshCw, TrendingUp } from 'lucide-react';

interface DashboardStats {
  active_bots: number;
  total_chats: number;
  today_messages: number;
  today_blocked: number;
}

interface TrendPoint {
  date: string;
  normal: number;
  blocked: number;
}

interface BotStatus {
  id: string;
  username: string;
  first_name: string;
  status: string;
  chat_count: number;
  msg_count: number;
  online: boolean;
}

interface RecentActivity {
  id: number;
  action: string;
  skill: string;
  username: string;
  chat_title: string;
  text: string;
  time_ago: string;
}

const C = {
  accent: '#3b82f6',
  success: '#10b981',
  danger: '#ef4444',
  violet: '#8b5cf6',
  warning: '#f59e0b',
  muted: '#94a3b8',
};

function ChartCard({
  title,
  desc,
  span,
  children,
  empty,
}: {
  title: string;
  desc: string;
  span: string;
  children: React.ReactNode;
  empty?: boolean;
}) {
  const t = useTranslations('analytics');
  return (
    <div
      className={`bg-card border border-border rounded-card shadow-sm p-5 ${span} hover:border-border-light hover:shadow-md transition-all`}
    >
      <div className="mb-4">
        <h3 className="text-sm font-semibold">{title}</h3>
        <p className="text-[11px] text-text-muted mt-0.5">{desc}</p>
      </div>
      <div className="h-64">
        {empty ? (
          <div className="flex items-center justify-center h-full rounded-lg bg-tertiary border border-border">
            <p className="text-xs text-text-muted">{t('noData')}</p>
          </div>
        ) : (
          children
        )}
      </div>
    </div>
  );
}

export default function AnalyticsPage() {
  const t = useTranslations('analytics');
  const tc = useTranslations('common');
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [trend, setTrend] = useState<TrendPoint[]>([]);
  const [bots, setBots] = useState<BotStatus[]>([]);
  const [activity, setActivity] = useState<RecentActivity[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [s, t, b, a] = await Promise.all([
        api.get('/dashboard/stats'),
        api.get('/dashboard/trend'),
        api.get('/dashboard/bots'),
        api.get('/dashboard/activity'),
      ]);
      setStats(s.data ?? { active_bots: 0, total_chats: 0, today_messages: 0, today_blocked: 0 });
      setTrend(Array.isArray(t.data) ? t.data : []);
      setBots(Array.isArray(b.data) ? b.data : []);
      setActivity(Array.isArray(a.data) ? a.data : []);
    } catch (e) {
      setError('\u26a0\ufe0f ' + t('loadError') + (e instanceof Error ? e.message : t('checkNetwork')));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  // 派生数据
  const onlineCount = bots.filter((x) => x.online).length;
  const offlineCount = bots.length - onlineCount;
  const totalNormal = trend.reduce((s, d) => s + d.normal, 0);
  const totalBlocked = trend.reduce((s, d) => s + d.blocked, 0);
  const botDist = [
    { name: tc('online'), value: onlineCount, color: C.success },
    { name: tc('offline'), value: offlineCount, color: C.muted },
  ];
  const blockDist = [
    { name: t('seriesNormal'), value: totalNormal, color: C.accent },
    { name: t('seriesBlocked'), value: totalBlocked, color: C.danger },
  ];
  const chatBars = bots
    .map((b) => ({
      name: b.first_name || b.username || b.id.slice(0, 6),
      chats: b.chat_count,
    }))
    .sort((a, b) => b.chats - a.chats)
    .slice(0, 8);

  const kpis = [
    { icon: Bot, label: t('kpiActiveBots'), value: stats?.active_bots ?? 0, color: C.accent },
    { icon: Users, label: t('kpiTotalChats'), value: stats?.total_chats ?? 0, color: C.success },
    { icon: MessageSquare, label: t('kpiTodayMessages'), value: stats?.today_messages ?? 0, color: C.violet },
    { icon: Shield, label: t('kpiTodayBlocked'), value: stats?.today_blocked ?? 0, color: C.danger },
  ];

  return (
    <AppShell title={t('title')} subtitle={t('subtitle')}>
      <div className="flex items-center justify-between mb-4">
        <div className="flex items-center gap-2 text-[11px] text-text-muted">
          <TrendingUp className="w-4 h-4" />
          <span>{t('source')}</span>
        </div>
        <button
          onClick={load}
          disabled={loading}
          className="flex items-center gap-1.5 text-xs px-3 py-1.5 rounded-lg border border-border bg-card hover:border-border-light transition-colors disabled:opacity-50"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          {loading ? tc('loading') : tc('refresh')}
        </button>
      </div>

      {error && !loading && (
        <div className="mb-4 text-sm text-danger bg-danger/10 border border-danger/20 rounded-lg px-4 py-3">
          {error}
        </div>
      )}

      {/* KPI 卡片 */}
      <div className="grid grid-cols-2 md:grid-cols-4 gap-4 mb-4">
        {kpis.map((k) => (
          <div key={k.label} className="bg-card border border-border rounded-card shadow-sm p-4">
            <div className="flex items-center justify-between">
              <div
                className="w-9 h-9 rounded-lg flex items-center justify-center"
                style={{ background: `${k.color}1a`, color: k.color }}
              >
                <k.icon className="w-4 h-4" />
              </div>
              <span className="text-2xl font-bold">{k.value}</span>
            </div>
            <p className="text-[11px] text-text-muted mt-2">{k.label}</p>
          </div>
        ))}
      </div>

      {/* 图表网格 */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <ChartCard
          title={t('chartTrendTitle')}
          desc={t('chartTrendDesc')}
          span="lg:col-span-2"
          empty={trend.length === 0}
        >
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart data={trend} margin={{ top: 8, right: 12, left: -16, bottom: 0 }}>
              <defs>
                <linearGradient id="gNormal" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor={C.accent} stopOpacity={0.35} />
                  <stop offset="100%" stopColor={C.accent} stopOpacity={0} />
                </linearGradient>
                <linearGradient id="gBlocked" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor={C.danger} stopOpacity={0.35} />
                  <stop offset="100%" stopColor={C.danger} stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" />
              <XAxis dataKey="date" tick={{ fontSize: 11, fill: C.muted }} />
              <YAxis tick={{ fontSize: 11, fill: C.muted }} allowDecimals={false} />
              <Tooltip />
              <Legend wrapperStyle={{ fontSize: 12 }} />
              <Area
                type="monotone"
                dataKey="normal"
                name={t('seriesNormal')}
                stroke={C.accent}
                fill="url(#gNormal)"
                strokeWidth={2}
              />
              <Area
                type="monotone"
                dataKey="blocked"
                name={t('seriesBlocked')}
                stroke={C.danger}
                fill="url(#gBlocked)"
                strokeWidth={2}
              />
            </AreaChart>
          </ResponsiveContainer>
        </ChartCard>

        <ChartCard
          title={t('chartBotStatusTitle')}
          desc={t('chartBotStatusDesc')}
          span="lg:col-span-1"
          empty={bots.length === 0}
        >
          <ResponsiveContainer width="100%" height="100%">
            <PieChart>
              <Pie
                data={botDist}
                dataKey="value"
                nameKey="name"
                cx="50%"
                cy="50%"
                innerRadius={48}
                outerRadius={80}
                paddingAngle={2}
                label={(e: { name?: string; percent?: number }) =>
                  `${e.name} ${((e.percent ?? 0) * 100).toFixed(0)}%`
                }
              >
                {botDist.map((d, i) => (
                  <Cell key={i} fill={d.color} />
                ))}
              </Pie>
              <Tooltip />
              <Legend wrapperStyle={{ fontSize: 12 }} />
            </PieChart>
          </ResponsiveContainer>
        </ChartCard>

        <ChartCard
          title={t('chartBlockRatioTitle')}
          desc={t('chartBlockRatioDesc')}
          span="lg:col-span-1"
          empty={totalNormal + totalBlocked === 0}
        >
          <ResponsiveContainer width="100%" height="100%">
            <PieChart>
              <Pie
                data={blockDist}
                dataKey="value"
                nameKey="name"
                cx="50%"
                cy="50%"
                innerRadius={48}
                outerRadius={80}
                paddingAngle={2}
                label={(e: { name?: string; percent?: number }) =>
                  `${e.name} ${((e.percent ?? 0) * 100).toFixed(0)}%`
                }
              >
                {blockDist.map((d, i) => (
                  <Cell key={i} fill={d.color} />
                ))}
              </Pie>
              <Tooltip />
              <Legend wrapperStyle={{ fontSize: 12 }} />
            </PieChart>
          </ResponsiveContainer>
        </ChartCard>

        <ChartCard
          title={t('chartChatDistTitle')}
          desc={t('chartChatDistDesc')}
          span="lg:col-span-2"
          empty={chatBars.length === 0}
        >
          <ResponsiveContainer width="100%" height="100%">
            <BarChart data={chatBars} margin={{ top: 8, right: 12, left: -16, bottom: 0 }}>
              <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" />
              <XAxis dataKey="name" tick={{ fontSize: 11, fill: C.muted }} interval={0} angle={-12} textAnchor="end" height={48} />
              <YAxis tick={{ fontSize: 11, fill: C.muted }} allowDecimals={false} />
              <Tooltip />
              <Bar dataKey="chats" name={t('legendChats')} fill={C.violet} radius={[4, 4, 0, 0]} />
            </BarChart>
          </ResponsiveContainer>
        </ChartCard>
      </div>

      {/* 最近活动 */}
      <div className="bg-card border border-border rounded-card shadow-sm p-5 mt-4">
        <div className="flex items-center gap-2 mb-4">
          <Activity className="w-4 h-4" style={{ color: C.accent }} />
          <h3 className="text-sm font-semibold">{t('recentActivity')}</h3>
        </div>
        {activity.length === 0 ? (
          <p className="text-xs text-text-muted py-6 text-center">{t('noActivity')}</p>
        ) : (
          <div className="space-y-2 max-h-72 overflow-auto">
            {activity.map((a) => (
              <div key={a.id} className="flex items-start gap-3 text-xs border-b border-border pb-2 last:border-0">
                <span
                  className="px-2 py-0.5 rounded-full whitespace-nowrap"
                  style={{
                    background: a.action === 'passed' || a.action === 'replied' ? `${C.accent}1a` : `${C.danger}1a`,
                    color: a.action === 'passed' || a.action === 'replied' ? C.accent : C.danger,
                  }}
                >
                  {a.action}
                </span>
                <div className="min-w-0 flex-1">
                  <p className="truncate text-text">
                    <span className="font-medium">{a.username || t('unknownUser')}</span>
                    {a.chat_title ? ` · ${a.chat_title}` : ''}
                    {a.skill ? ` \u00b7 ${t('skillLabel')}: ${a.skill}` : ''}
                  </p>
                  {a.text && <p className="truncate text-text-muted">{a.text}</p>}
                </div>
                <span className="text-text-muted whitespace-nowrap">{a.time_ago}</span>
              </div>
            ))}
          </div>
        )}
      </div>
    </AppShell>
  );
}
