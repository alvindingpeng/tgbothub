'use client';

import { useEffect, useState } from 'react';
import AppShell from '@/components/layout/AppShell';
import { getStats, getMessageTrend, getBotStatus, getRecentActivity, getUsage, me } from '@/lib/api';
import type { ProfileUsage } from '@/lib/types';
import { formatNumber } from '@/lib/utils';
import {
  Zap,
  Users,
  MessageSquare,
  ShieldOff,
  AlertTriangle,
  Check,
  Plus,
  Ban,
} from 'lucide-react';
import {
  BarChart,
  Bar,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
  Legend,
} from 'recharts';

interface Stats {
  active_bots: number;
  total_chats: number;
  today_messages: number;
  today_blocked: number;
}

interface TrendItem {
  date: string;
  normal: number;
  blocked: number;
}

interface BotStatusItem {
  id: string;
  first_name: string;
  online: boolean;
  chat_count: number;
  msg_count: number;
  color: string;
}

interface ActivityItem {
  id: number;
  action: string;
  skill: string;
  username: string;
  chat_title: string;
  text: string;
  time_ago: string;
}

export default function DashboardPage() {
  const [stats, setStats] = useState<Stats | null>(null);
  const [trend, setTrend] = useState<TrendItem[]>([]);
  const [bots, setBots] = useState<BotStatusItem[]>([]);
  const [activities, setActivities] = useState<ActivityItem[]>([]);
  const [userName, setUserName] = useState('');
  const [usage, setUsage] = useState<ProfileUsage | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setError(null);
    Promise.all([getStats(), getMessageTrend(), getBotStatus(), getRecentActivity(), me(), getUsage()])
      .then(([s, t, b, a, u, ug]) => {
        setStats(s);
        setTrend(t);
        setBots(b.map((bot: BotStatusItem) => ({ ...bot, color: '#229ED9' })));
        setActivities(a);
        setUserName(u.name || u.email || '');
        setUsage(ug);
      })
      .catch((err) => {
        console.error('仪表盘数据加载失败:', err);
        setError('仪表盘数据加载失败，请检查网络连接或稍后重试');
      })
      .finally(() => setLoading(false));
  }, []);

  const statCards = stats
    ? [
        {
          icon: Zap,
          label: '活跃机器人',
          value: stats.active_bots,
          delta: '+0',
          iconBg: 'rgba(59,130,246,0.08)',
          iconColor: 'accent',
          deltaBg: 'rgba(16,185,129,0.1)',
          deltaColor: 'success',
        },
        {
          icon: Users,
          label: '管理群组',
          value: stats.total_chats,
          delta: '+0',
          iconBg: 'rgba(34,158,217,0.1)',
          iconColor: 'telegram',
          deltaBg: 'rgba(16,185,129,0.1)',
          deltaColor: 'success',
        },
        {
          icon: MessageSquare,
          label: '今日处理消息',
          value: formatNumber(stats.today_messages),
          delta: '+0%',
          iconBg: 'rgba(139,92,246,0.1)',
          iconColor: 'violet',
          deltaBg: 'rgba(16,185,129,0.1)',
          deltaColor: 'success',
        },
        {
          icon: ShieldOff,
          label: '今日拦截操作',
          value: stats.today_blocked,
          delta: '+0%',
          iconBg: 'rgba(239,68,68,0.1)',
          iconColor: 'danger',
          deltaBg: 'rgba(245,158,11,0.1)',
          deltaColor: 'warning',
        },
      ]
    : [];

  const activityIcons: Record<string, React.ElementType> = {
    '拦截': Ban,
    '通过': Check,
    '启用': Plus,
    '限速': AlertTriangle,
    '删除': ShieldOff,
    passed: Check,
    replied: Check,
    deleted: ShieldOff,
    banned: Ban,
    muted: AlertTriangle,
    matched: AlertTriangle,
  };

  const activityBgs: Record<string, string> = {
    '拦截': 'rgba(239,68,68,0.1)',
    '通过': 'rgba(16,185,129,0.1)',
    '启用': 'rgba(59,130,246,0.1)',
    '限速': 'rgba(245,158,11,0.1)',
    '删除': 'rgba(139,92,246,0.1)',
    passed: 'rgba(16,185,129,0.1)',
    replied: 'rgba(16,185,129,0.1)',
    deleted: 'rgba(239,68,68,0.1)',
    banned: 'rgba(239,68,68,0.1)',
    muted: 'rgba(245,158,11,0.1)',
    matched: 'rgba(245,158,11,0.1)',
  };

  const activityColors: Record<string, string> = {
    '拦截': 'var(--danger)',
    '通过': 'var(--success)',
    '启用': 'var(--accent)',
    '限速': 'var(--warning)',
    '删除': 'var(--violet)',
    passed: 'var(--success)',
    replied: 'var(--success)',
    deleted: 'var(--danger)',
    banned: 'var(--danger)',
    muted: 'var(--warning)',
    matched: 'var(--warning)',
  };

  const planLabels: Record<string, string> = { trial: '试用版', silver: '白银版', gold: '黄金版' };
  const usagePercent = (current: number, max: string) => {
    if (max === '-1') return 100;
    const parsed = Number(max);
    if (!parsed || parsed <= 0) return 0;
    return Math.min(100, (current / parsed) * 100);
  };
  const displayMax = (max: string) => max === '-1' ? '无限制' : max;

  if (loading) {
    return <AppShell title="工作台"><div className="text-sm text-text-muted">加载中...</div></AppShell>;
  }

  return (
    <AppShell title="工作台" subtitle={`欢迎回来，${userName || '用户'} · 你的工作台运行正常`}>
      <div className="space-y-6">
        {error && (
          <div className="bg-red-50 border border-red-200 text-red-700 text-sm rounded-card px-4 py-3">
            ⚠️ {error}
          </div>
        )}
        {/* Stat cards */}
        <div className="grid grid-cols-4 gap-4">
          {statCards.map((s) => (
            <div key={s.label} className="bg-card border border-border rounded-card shadow-sm p-5 hover:border-border-light hover:shadow-md hover:-translate-y-0.5 transition-all">
              <div className="flex items-start justify-between mb-3">
                <div className="w-10 h-10 rounded-lg flex items-center justify-center" style={{ background: s.iconBg }}>
                  <s.icon className="w-5 h-5" style={{ color: `var(--${s.iconColor})` }} />
                </div>
                <span className="text-[10px] font-semibold px-2 py-0.5 rounded-full" style={{ background: s.deltaBg, color: `var(--${s.deltaColor})` }}>
                  {s.delta}
                </span>
              </div>
              <div className="text-2xl font-bold mb-0.5">{s.value}</div>
              <div className="text-xs text-text-secondary">{s.label}</div>
            </div>
          ))}
        </div>

        {/* Chart + Bot status */}
        <div className="grid grid-cols-3 gap-4">
          {/* Message trend */}
          <div className="bg-card border border-border rounded-card shadow-sm p-5 col-span-2">
            <div className="flex items-center justify-between mb-5">
              <div>
                <h3 className="text-sm font-semibold">消息处理趋势</h3>
                <p className="text-xs mt-0.5 text-text-muted">最近 14 天</p>
              </div>
            </div>
            <ResponsiveContainer width="100%" height={220}>
              <BarChart data={trend} barGap={2}>
                <CartesianGrid strokeDasharray="4 4" stroke="#E2E8F0" />
                <XAxis dataKey="date" tick={{ fontSize: 10, fill: '#94A3B8' }} />
                <YAxis tick={{ fontSize: 10, fill: '#94A3B8' }} />
                <Tooltip
                  contentStyle={{ borderRadius: 8, border: '1px solid #E2E8F0', fontSize: 12 }}
                />
                <Legend iconType="circle" iconSize={8} wrapperStyle={{ fontSize: 12 }} />
                <Bar dataKey="normal" name="正常消息" fill="#3B82F6" radius={[4, 4, 0, 0]} barSize={16} />
                <Bar dataKey="blocked" name="拦截消息" fill="#8B5CF6" radius={[4, 4, 0, 0]} barSize={16} />
              </BarChart>
            </ResponsiveContainer>
          </div>

          {/* Bot status */}
          <div className="bg-card border border-border rounded-card shadow-sm p-5">
            <div className="flex items-center justify-between mb-4">
              <h3 className="text-sm font-semibold">机器人状态</h3>
              <a className="text-xs text-accent hover:underline">查看全部 →</a>
            </div>
            <div className="space-y-3">
              {bots.map((bot) => (
                <div key={bot.id} className="flex items-center gap-3 p-2.5 rounded-lg bg-tertiary">
                  <div
                    className="w-8 h-8 rounded-lg flex items-center justify-center text-xs font-bold flex-shrink-0"
                    style={{ background: bot.color, color: 'white' }}
                  >
                    {bot.first_name[0]}
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="text-sm font-medium truncate">{bot.first_name}</div>
                    <div className="text-[10px] text-text-muted">
                      {bot.chat_count} 群 · {formatNumber(bot.msg_count)} 消息
                    </div>
                  </div>
                  <div className="flex items-center gap-1">
                    <div
                      className={`w-1.5 h-1.5 rounded-full ${
                        bot.online ? 'pulse-dot bg-success' : 'bg-text-muted'
                      }`}
                    />
                    <span
                      className="text-[10px]"
                      style={{ color: `var(--${bot.online ? 'success' : 'text-muted'})` }}
                    >
                      {bot.online ? '在线' : '离线'}
                    </span>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>

        {/* Activity + Plan */}
        <div className="grid grid-cols-3 gap-4">
          {/* Recent activity */}
          <div className="bg-card border border-border rounded-card shadow-sm p-5 col-span-2">
            <h3 className="text-sm font-semibold mb-4">最近活动</h3>
            <div className="space-y-3">
              {activities.map((act) => {
                const Icon = activityIcons[act.action] || Ban;
                return (
                  <div key={act.id} className="flex items-center gap-3 text-xs">
                    <div
                      className="w-7 h-7 rounded-full flex items-center justify-center flex-shrink-0"
                      style={{ background: activityBgs[act.action] || 'rgba(100,116,139,0.1)' }}
                    >
                      <Icon className="w-3.5 h-3.5" style={{ color: activityColors[act.action] || 'var(--text-secondary)' }} />
                    </div>
                    <span className="text-text-secondary">
                      <span className="font-medium text-text-primary">[{act.skill}]</span> {act.text} · {act.chat_title}
                    </span>
                    <span className="ml-auto text-text-muted font-mono">{act.time_ago}</span>
                  </div>
                );
              })}
            </div>
          </div>

          {/* Plan */}
          <div className="bg-card border border-border rounded-card shadow-sm p-5">
            <h3 className="text-sm font-semibold mb-1">当前套餐</h3>
            <div className="flex items-baseline gap-1 mb-1">
              <span className="text-2xl font-bold gradient-text">{planLabels[usage?.plan || 'trial']}</span>
              <span className="text-xs text-text-muted">¥{usage?.price_monthly || '0'}/月</span>
            </div>
            <p className="text-[11px] text-text-secondary mb-4">年付价格 ¥{usage?.price_yearly || '0'}</p>

            <div className="space-y-3">
              {usage && [
                { label: '机器人数', current: usage.current_bots, max: usage.max_bots },
                { label: '群组数', current: usage.current_chats, max: usage.max_chats },
                { label: '消息总量', current: usage.total_messages, max: '-1' },
                { label: '本月 API 调用', current: usage.month_api_calls || 0, max: '-1' },
              ].map((item) => (
                <div key={item.label}>
                  <div className="flex justify-between text-[11px] mb-1">
                    <span className="text-text-secondary">{item.label}</span>
                    <span className="font-mono">
                      {item.current} / {displayMax(item.max)}
                    </span>
                  </div>
                  <div className="h-1.5 rounded-full overflow-hidden bg-tertiary">
                    <div
                      className="h-full stat-bar rounded-full"
                      style={{ width: `${usagePercent(item.current, item.max)}%` }}
                    />
                  </div>
                </div>
              ))}
            </div>

            <button
              className="w-full mt-4 py-2 rounded-lg text-xs font-semibold text-white"
              style={{ background: 'linear-gradient(135deg, #3B82F6, #8B5CF6)' }}
            >
              升级会员方案
            </button>
          </div>
        </div>
      </div>
    </AppShell>
  );
}
