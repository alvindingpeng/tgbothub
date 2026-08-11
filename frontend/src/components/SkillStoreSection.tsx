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
      <div className="mt-2 flex items-center gap-3 rounded-[14px] border border-white/10 bg-[#07100f] px-4 py-3">
        <Search className="h-4 w-4 text-[#75d8c0]" />
        <input
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder={t('searchPlaceholder')}
          className="w-full bg-transparent text-sm text-white outline-none placeholder:text-[#63736f]"
        />
        {keyword && (
          <button onClick={() => setQ('')} className="text-xs text-[#82948f] hover:text-white">
            {t('clear')}
          </button>
        )}
      </div>

      {/* 分类卡片（可展开） */}
      <div className="mt-5 grid gap-3 md:grid-cols-2">
        {filtered.length === 0 ? (
          <div className="col-span-full rounded-[16px] border border-dashed border-white/15 bg-[#07100f] p-8 text-center text-sm text-[#82948f]">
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
                className="flex flex-col rounded-[16px] border border-white/10 bg-[#091311] p-5 transition hover:border-[#75d8c0]/30"
              >
                <button
                  onClick={() => setOpenCat(isOpen ? null : cat.category)}
                  className="flex items-center justify-between text-left"
                >
                  <div className="flex items-center gap-3">
                    <div className="flex h-10 w-10 items-center justify-center rounded-[12px] bg-[#10231f] text-[#75d8c0]">
                      <Icon className="h-5 w-5" />
                    </div>
                    <div>
                      <h3 className="text-base font-semibold text-white">{cat.category}</h3>
                      <div className="text-xs text-[#71827d]">
                        {t('expandHint', { count: cat.skills.length })}
                      </div>
                    </div>
                  </div>
                  <ChevronDown
                    className={`h-5 w-5 text-[#71827d] transition-transform ${isOpen ? 'rotate-180' : ''}`}
                  />
                </button>

                <p className="mt-3 text-sm leading-6 text-[#91a29e]">{cat.desc}</p>

                <div className="mt-4 flex flex-wrap gap-2">
                  {cat.skills.map((s) => (
                    <span
                      key={s}
                      className="inline-flex items-center gap-1 rounded-md border border-white/10 bg-white/[0.03] px-2 py-1 text-xs text-[#b3c0bc]"
                    >
                      <CheckCircle2 className="h-3 w-3 text-[#75d8c0]" />
                      {s}
                    </span>
                  ))}
                </div>

                {isOpen && (
                  <div className="mt-4 space-y-3 border-t border-white/10 pt-4">
                    <p className="text-[11px] leading-5 text-[#82948f]">{cat.scenario}</p>
                    <ul className="space-y-2">
                      {cat.detail.map((d) => (
                        <li key={d.name} className="rounded-md bg-white/[0.04] px-3 py-2">
                          <div className="text-xs font-semibold text-white">{d.name}</div>
                          <div className="mt-0.5 font-mono text-[11px] text-[#71827d]">{d.example}</div>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                <div className="mt-4 border-t border-white/10 pt-3 text-[11px] font-semibold text-[#75d8c0]">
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
          <Blocks className="h-4 w-4 text-[#75d8c0]" />
          <h3 className="text-lg font-semibold text-white">{t('combosTitle')}</h3>
        </div>
        <p className="mt-1 text-sm text-[#91a29e]">{t('combosDesc')}</p>
        <div className="mt-5 grid gap-3 lg:grid-cols-[1.2fr_0.9fr_0.9fr]">
          {combos.map((combo, i) => {
            const Icon = COMBO_ICONS[i] ?? Blocks;
            return (
              <div
                key={combo.name}
                className="flex flex-col rounded-[16px] border border-white/10 bg-[#07100f] p-5"
              >
                <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-[12px] bg-[#10231f] text-[#75d8c0]">
                  <Icon className="h-5 w-5" />
                </div>
                <h4 className="text-base font-semibold text-white">{combo.name}</h4>
                <p className="mt-1 text-sm leading-6 text-[#91a29e]">{combo.desc}</p>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  {combo.skills.map((s) => (
                    <span key={s} className="rounded bg-white/[0.05] px-2 py-0.5 text-[11px] text-[#9caeaa]">
                      {s}
                    </span>
                  ))}
                </div>
                <Link
                  href="/login"
                  className="mt-4 inline-flex h-9 items-center justify-center gap-1.5 rounded-full bg-[#75d8c0] px-4 text-xs font-semibold text-[#07100f] transition hover:bg-[#96e5d1]"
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
