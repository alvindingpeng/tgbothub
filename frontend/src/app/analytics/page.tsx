'use client';

import { useEffect, useState, useCallback } from 'react';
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
            <p className="text-xs text-text-muted">暂无数据</p>
          </div>
        ) : (
          children
        )}
      </div>
    </div>
  );
}

export default function AnalyticsPage() {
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
      setError('⚠️ 加载分析数据失败：' + (e instanceof Error ? e.message : '请检查网络或后端服务'));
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
    { name: '在线', value: onlineCount, color: C.success },
    { name: '离线', value: offlineCount, color: C.muted },
  ];
  const blockDist = [
    { name: '正常消息', value: totalNormal, color: C.accent },
    { name: '已拦截', value: totalBlocked, color: C.danger },
  ];
  const chatBars = bots
    .map((b) => ({
      name: b.first_name || b.username || b.id.slice(0, 6),
      chats: b.chat_count,
    }))
    .sort((a, b) => b.chats - a.chats)
    .slice(0, 8);

  const kpis = [
    { icon: Bot, label: '活跃 Bot', value: stats?.active_bots ?? 0, color: C.accent },
    { icon: Users, label: '总群组', value: stats?.total_chats ?? 0, color: C.success },
    { icon: MessageSquare, label: '今日消息', value: stats?.today_messages ?? 0, color: C.violet },
    { icon: Shield, label: '今日拦截', value: stats?.today_blocked ?? 0, color: C.danger },
  ];

  return (
    <AppShell title="数据分析" subtitle="群组活跃度 · 成员增长 · 拦截统计">
      <div className="flex items-center justify-between mb-4">
        <div className="flex items-center gap-2 text-[11px] text-text-muted">
          <TrendingUp className="w-4 h-4" />
          <span>数据来源：已接入后端 /api/dashboard 实时统计</span>
        </div>
        <button
          onClick={load}
          disabled={loading}
          className="flex items-center gap-1.5 text-xs px-3 py-1.5 rounded-lg border border-border bg-card hover:border-border-light transition-colors disabled:opacity-50"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          {loading ? '加载中' : '刷新'}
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
          title="消息活跃度趋势"
          desc="近 14 天正常消息与拦截消息量"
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
                name="正常消息"
                stroke={C.accent}
                fill="url(#gNormal)"
                strokeWidth={2}
              />
              <Area
                type="monotone"
                dataKey="blocked"
                name="已拦截"
                stroke={C.danger}
                fill="url(#gBlocked)"
                strokeWidth={2}
              />
            </AreaChart>
          </ResponsiveContainer>
        </ChartCard>

        <ChartCard
          title="Bot 在线状态"
          desc="在线 / 离线 Bot 分布"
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
          title="消息拦截占比"
          desc="近 14 天正常 vs 拦截"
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
          title="各 Bot 群组分布"
          desc="按 Bot 统计管理的群组数（Top 8）"
          span="lg:col-span-2"
          empty={chatBars.length === 0}
        >
          <ResponsiveContainer width="100%" height="100%">
            <BarChart data={chatBars} margin={{ top: 8, right: 12, left: -16, bottom: 0 }}>
              <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" />
              <XAxis dataKey="name" tick={{ fontSize: 11, fill: C.muted }} interval={0} angle={-12} textAnchor="end" height={48} />
              <YAxis tick={{ fontSize: 11, fill: C.muted }} allowDecimals={false} />
              <Tooltip />
              <Bar dataKey="chats" name="群组数" fill={C.violet} radius={[4, 4, 0, 0]} />
            </BarChart>
          </ResponsiveContainer>
        </ChartCard>
      </div>

      {/* 最近活动 */}
      <div className="bg-card border border-border rounded-card shadow-sm p-5 mt-4">
        <div className="flex items-center gap-2 mb-4">
          <Activity className="w-4 h-4" style={{ color: C.accent }} />
          <h3 className="text-sm font-semibold">最近活动</h3>
        </div>
        {activity.length === 0 ? (
          <p className="text-xs text-text-muted py-6 text-center">暂无活动记录</p>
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
                    <span className="font-medium">{a.username || '未知用户'}</span>
                    {a.chat_title ? ` · ${a.chat_title}` : ''}
                    {a.skill ? ` · 技能: ${a.skill}` : ''}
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
