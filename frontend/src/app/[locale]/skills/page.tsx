'use client';

import { useEffect, useState } from 'react';
import { useTranslations } from 'next-intl';
import AppShell from '@/components/layout/AppShell';
import { listSkillDefinitions } from '@/lib/api';
import { cn } from '@/lib/utils';
import { useLocalized } from '@/lib/useLocalized';
import type { SkillDef } from '@/lib/types';
import {
  ShieldCheck,
  Filter,
  UserCheck,
  Home,
  MessageSquare,
  AlertTriangle,
  Ban,
  BarChart3,
  Zap,
  Bell,
  Lock,
  FileText,
  Eye,
  Waves,
  Hand,
  Activity,
  Package,
  CalendarCheck,
} from 'lucide-react';

const iconMap: Record<string, React.ElementType> = {
  'shield': ShieldCheck,
  'shield-check': ShieldCheck,
  'waves': Waves,
  'hand-wave': Hand,
  'chat': MessageSquare,
  'alert-triangle': AlertTriangle,
  'chart-bar': BarChart3,
  'bell': Bell,
  'brain': Activity,
  'lock': Lock,
  'filter': Filter,
  'file-text': FileText,
  'eye': Eye,
  'calendar-check': CalendarCheck,
};

const iconColors: Record<string, { bg: string; color: string }> = {
  'anti-spam': { bg: 'rgba(239,68,68,0.1)', color: 'var(--danger)' },
  'anti-flood': { bg: 'rgba(59,130,246,0.1)', color: 'var(--accent)' },
  'captcha': { bg: 'rgba(59,130,246,0.1)', color: 'var(--accent)' },
  'welcome': { bg: 'rgba(16,185,129,0.1)', color: 'var(--success)' },
  'auto-reply': { bg: 'rgba(139,92,246,0.1)', color: 'var(--violet)' },
  'warn-system': { bg: 'rgba(245,158,11,0.1)', color: 'var(--warning)' },
  'stats': { bg: 'rgba(34,158,217,0.1)', color: 'var(--telegram)' },
  'alert': { bg: 'rgba(239,68,68,0.1)', color: 'var(--danger)' },
  'type-locks': { bg: 'rgba(249,115,22,0.1)', color: 'var(--warning)' },
  'content-filter': { bg: 'rgba(99,102,241,0.1)', color: 'var(--violet)' },
  'rules': { bg: 'rgba(20,184,166,0.1)', color: 'var(--success)' },
  'ai-assistant': { bg: 'rgba(168,85,247,0.1)', color: 'var(--violet)' },
  'checkin': { bg: 'rgba(16,185,129,0.1)', color: 'var(--success)' },
};

/** 分类 key（展示名走 messages: skills.category.*） */
const categoryKeys = ['all', 'moderation', 'member', 'content', 'engagement', 'analytics'] as const;

const tierBadge: Record<string, { classes: string; label: string }> = {
  free: { classes: 'bg-text-secondary/10 text-text-secondary', label: 'Free' },
  pro: { classes: 'bg-accent/10 text-accent', label: 'Pro' },
  enterprise: { classes: 'bg-violet/10 text-violet', label: 'Enterprise' },
};

export default function SkillsPage() {
  const t = useTranslations('skills');
  const tc = useTranslations('common');
  const L = useLocalized();
  const [skills, setSkills] = useState<SkillDef[]>([]);
  const [activeCategory, setActiveCategory] = useState('all');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    listSkillDefinitions()
      .then(setSkills)
      .catch(() => setError(t('loadFailed')))
      .finally(() => setLoading(false));
  }, [t]);

  const getCategoryLabel = (skill: SkillDef) =>
    L(skill.category_name, skill.category_name_en) || t(`category.${skill.category}`);

  const filtered =
    activeCategory === 'all'
      ? skills
      : skills.filter((s) => s.category === activeCategory);

  return (
    <AppShell title={t('title')} subtitle={t('subtitle')}>
      {/* Category tabs */}
      <div className="flex gap-2 mb-6 flex-wrap">
        {categoryKeys.map((key) => (
          <button
            key={key}
            onClick={() => setActiveCategory(key)}
            className={cn(
              'px-3 py-1 rounded-full text-xs font-medium transition-colors',
              activeCategory === key
                ? 'bg-accent text-white'
                : 'bg-tertiary text-text-secondary hover:bg-hover',
            )}
          >
            {t(`category.${key}`)}{' '}
            {key === 'all'
              ? skills.length
              : skills.filter((s) => s.category === key).length}
          </button>
        ))}
      </div>

      {loading ? (
        <div className="text-sm text-text-muted">{tc('loading')}</div>
      ) : error ? (
        <div className="bg-card border border-border rounded-card p-8 text-center">
          <div className="text-4xl mb-3">📦</div>
          <p className="text-sm text-text-secondary">{error}</p>
        </div>
      ) : skills.length === 0 ? (
        <div className="bg-card border border-border rounded-card p-8 text-center">
          <div className="text-4xl mb-3">📦</div>
          <p className="text-sm text-text-secondary">{t('empty')}</p>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
          {filtered.map((skill) => {
            const Icon = iconMap[skill.icon] || Package;
            const colors =
              iconColors[skill.id] || {
                bg: 'rgba(100,116,139,0.1)',
                color: 'var(--text-secondary)',
              };
            const badge = tierBadge[skill.tier] || tierBadge.free;
            const cmdCount = skill.commands_meta?.length || 0;

            return (
              <div
                key={skill.id}
                className="bg-card border border-border rounded-card shadow-sm p-4 hover:border-accent hover:shadow-md hover:-translate-y-0.5 transition-all cursor-pointer"
              >
                <div className="flex items-start justify-between mb-2">
                  <div
                    className="w-9 h-9 rounded-lg flex items-center justify-center"
                    style={{ background: colors.bg }}
                  >
                    <Icon
                      className="w-4.5 h-4.5"
                      style={{ color: colors.color }}
                    />
                  </div>
                  <span
                    className={`text-[9px] px-1.5 py-0.5 rounded font-medium ${badge.classes}`}
                  >
                    {badge.label}
                  </span>
                </div>
                <div className="text-sm font-semibold mb-1">{L(skill.name, skill.name_en)}</div>
                <div className="text-[11px] text-text-secondary mb-2 leading-relaxed">
                  {L(skill.description, skill.description_en)}
                </div>
                <div className="flex items-center gap-1.5 text-[10px] text-text-secondary">
                  <Zap className="w-3 h-3" />
                  <span>{t('commandCount', { count: cmdCount })}</span>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </AppShell>
  );
}
