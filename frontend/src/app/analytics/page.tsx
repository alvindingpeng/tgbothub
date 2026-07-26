'use client';

import AppShell from '@/components/layout/AppShell';
import { BarChart3, TrendingUp, Users, Shield } from 'lucide-react';

const placeholderCards = [
  {
    icon: BarChart3,
    title: '活跃度趋势图',
    description: '群组每日消息量、活跃用户数、互动率趋势分析',
    iconBg: 'rgba(59,130,246,0.1)',
    iconColor: 'var(--accent)',
    span: 'col-span-2',
  },
  {
    icon: Users,
    title: '成员增长曲线',
    description: '各群组成员净增长、留存率、流失分析',
    iconBg: 'rgba(16,185,129,0.1)',
    iconColor: 'var(--success)',
    span: 'col-span-1',
  },
  {
    icon: Shield,
    title: '拦截分类饼图',
    description: '垃圾消息、链接拦截、灌水等各类拦截占比',
    iconBg: 'rgba(239,68,68,0.1)',
    iconColor: 'var(--danger)',
    span: 'col-span-1',
  },
  {
    icon: TrendingUp,
    title: '时段热力图',
    description: '24 小时消息热力分布，识别群组活跃高峰时段',
    iconBg: 'rgba(139,92,246,0.1)',
    iconColor: 'var(--violet)',
    span: 'col-span-2',
  },
];

export default function AnalyticsPage() {
  return (
    <AppShell title="数据分析" subtitle="群组活跃度 · 成员增长 · 拦截统计">
      <div className="grid grid-cols-3 gap-4">
        {placeholderCards.map((card) => (
          <div
            key={card.title}
            className={`bg-card border border-border rounded-card shadow-sm p-5 ${card.span} hover:border-border-light hover:shadow-md transition-all`}
          >
            <div className="flex items-center justify-between mb-4">
              <div className="flex items-center gap-3">
                <div
                  className="w-10 h-10 rounded-lg flex items-center justify-center"
                  style={{ background: card.iconBg }}
                >
                  <card.icon className="w-5 h-5" style={{ color: card.iconColor }} />
                </div>
                <div>
                  <h3 className="text-sm font-semibold">{card.title}</h3>
                  <p className="text-[11px] text-text-muted mt-0.5">{card.description}</p>
                </div>
              </div>
              <span className="text-[10px] font-medium px-2 py-1 rounded-full bg-warning/10 text-warning whitespace-nowrap">
                即将上线
              </span>
            </div>

            {/* Placeholder chart area */}
            <div className="flex items-center justify-center h-48 rounded-lg bg-tertiary border border-border">
              <div className="text-center">
                <card.icon className="w-8 h-8 mx-auto mb-2 opacity-20" />
                <p className="text-xs text-text-muted">图表数据准备中</p>
                <p className="text-[10px] text-text-muted mt-1">功能开发中，敬请期待</p>
              </div>
            </div>
          </div>
        ))}
      </div>
    </AppShell>
  );
}
