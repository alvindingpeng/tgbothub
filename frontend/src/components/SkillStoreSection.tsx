'use client';

import { useState } from 'react';
import { useTranslations } from 'next-intl';
import { Link } from '@/i18n/navigation';
import {
  ChevronDown,
  Search,
  CheckCircle2,
  Blocks,
  ShieldCheck,
  Gift,
  Image as ImageIcon,
  Zap,
  Sparkles,
  ArrowRight,
  Workflow,
  Users2,
} from 'lucide-react';

// ============ 类型 ============
interface SkillDetail {
  name: string;
  example: string;
}
interface Category {
  category: string;
  desc: string;
  scenario: string;
  skills: string[];
  detail: SkillDetail[];
}
interface Combo {
  name: string;
  desc: string;
  skills: string[];
}

/**
 * 分类与组合的文案来自 messages 的 `skillStore` 命名空间，
 * 此处仅保留图标顺序，与语言包中的数组下标一一对应。
 */
const CATEGORY_ICONS = [ShieldCheck, Gift, ImageIcon, Zap, Sparkles];
const COMBO_ICONS = [Users2, ImageIcon, Workflow];

export default function SkillStoreSection() {
  const t = useTranslations('skillStore');
  const [q, setQ] = useState('');
  const [openCat, setOpenCat] = useState<string | null>(null);

  const categories = t.raw('categories') as Category[];
  const combos = t.raw('combos') as Combo[];

  const keyword = q.trim().toLowerCase();
  const has = (s: string) => s.toLowerCase().includes(keyword);
  const filtered = categories.filter(
    (c) => !keyword || has(c.category) || c.skills.some(has) || c.detail.some((d) => has(d.name)),
  );

  return (
    <div>
      {/* 搜索 / 筛选 */}
      <div className="mt-6 flex items-center gap-2 rounded-lg border border-slate-200 bg-white px-3 py-2 shadow-sm">
        <Search className="h-4 w-4 text-slate-400" />
        <input
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder={t('searchPlaceholder')}
          className="w-full bg-transparent text-sm text-slate-700 outline-none placeholder:text-slate-400"
        />
        {keyword && (
          <button onClick={() => setQ('')} className="text-xs text-slate-400 hover:text-slate-600">
            {t('clear')}
          </button>
        )}
      </div>

      {/* 分类卡片（可展开） */}
      <div className="mt-6 grid gap-4 md:grid-cols-2 lg:grid-cols-3">
        {filtered.length === 0 ? (
          <div className="col-span-full rounded-lg border border-dashed border-slate-200 bg-white p-8 text-center text-sm text-slate-400">
            {t('noMatch', { keyword: q.trim() })}
          </div>
        ) : (
          filtered.map((cat) => {
            const idx = categories.indexOf(cat);
            const Icon = CATEGORY_ICONS[idx] ?? Blocks;
            const isOpen = openCat === cat.category;
            return (
              <div
                key={cat.category}
                className="flex flex-col rounded-lg border border-slate-200 bg-white p-5 shadow-sm"
              >
                <button
                  onClick={() => setOpenCat(isOpen ? null : cat.category)}
                  className="flex items-center justify-between text-left"
                >
                  <div className="flex items-center gap-3">
                    <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-blue-50 text-[#2563EB]">
                      <Icon className="h-5 w-5" />
                    </div>
                    <div>
                      <h3 className="text-base font-bold text-slate-950">{cat.category}</h3>
                      <div className="text-xs text-slate-500">
                        {t('expandHint', { count: cat.skills.length })}
                      </div>
                    </div>
                  </div>
                  <ChevronDown
                    className={`h-5 w-5 text-slate-400 transition-transform ${isOpen ? 'rotate-180' : ''}`}
                  />
                </button>

                <p className="mt-3 text-sm leading-6 text-slate-600">{cat.desc}</p>

                <div className="mt-4 flex flex-wrap gap-2">
                  {cat.skills.map((s) => (
                    <span
                      key={s}
                      className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-slate-50 px-2 py-1 text-xs text-slate-700"
                    >
                      <CheckCircle2 className="h-3 w-3 text-emerald-500" />
                      {s}
                    </span>
                  ))}
                </div>

                {isOpen && (
                  <div className="mt-4 space-y-3 border-t border-slate-100 pt-4">
                    <p className="text-[11px] leading-5 text-slate-500">{cat.scenario}</p>
                    <ul className="space-y-2">
                      {cat.detail.map((d) => (
                        <li key={d.name} className="rounded-md bg-slate-50 px-3 py-2">
                          <div className="text-xs font-semibold text-slate-800">{d.name}</div>
                          <div className="mt-0.5 font-mono text-[11px] text-slate-500">{d.example}</div>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                <div className="mt-4 border-t border-slate-100 pt-3 text-[11px] font-semibold text-[#2563EB]">
                  {t('freeToggle')}
                </div>
              </div>
            );
          })
        )}
      </div>

      {/* 推荐组合 */}
      <div className="mt-10">
        <div className="flex items-center gap-2">
          <Blocks className="h-4 w-4 text-[#2563EB]" />
          <h3 className="text-lg font-bold text-slate-950">{t('combosTitle')}</h3>
        </div>
        <p className="mt-1 text-sm text-slate-600">{t('combosDesc')}</p>
        <div className="mt-5 grid gap-4 md:grid-cols-3">
          {combos.map((combo, i) => {
            const Icon = COMBO_ICONS[i] ?? Blocks;
            return (
              <div
                key={combo.name}
                className="flex flex-col rounded-lg border border-slate-200 bg-white p-5 shadow-sm"
              >
                <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-lg bg-purple-50 text-[#8B5CF6]">
                  <Icon className="h-5 w-5" />
                </div>
                <h4 className="text-base font-bold text-slate-950">{combo.name}</h4>
                <p className="mt-1 text-sm leading-6 text-slate-600">{combo.desc}</p>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  {combo.skills.map((s) => (
                    <span key={s} className="rounded bg-slate-100 px-2 py-0.5 text-[11px] text-slate-600">
                      {s}
                    </span>
                  ))}
                </div>
                <Link
                  href="/login"
                  className="mt-4 inline-flex h-9 items-center justify-center gap-1.5 rounded-lg bg-[#2563EB] px-4 text-xs font-semibold text-white transition hover:bg-[#1D4ED8]"
                >
                  {t('comboCta')}
                  <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
