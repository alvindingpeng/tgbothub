'use client';

import { useLocale } from 'next-intl';

/**
 * 按当前语言挑选双语字段的辅助 Hook。
 * - locale === 'en'：优先返回英文（*_en 字段），缺失或空白时回退中文。
 * - 其他（zh-CN）：返回中文原值。
 *
 * 设计要点：next-intl 在切换 locale 时会重新渲染页面组件，
 * 因此本 Hook 天然满足「切换语言无需刷新页面」的要求。
 */
export function useLocalized() {
  const locale = useLocale();
  const isEn = locale === 'en';
  return function pick(zh?: string | null, en?: string | null): string {
    const z = zh ?? '';
    const e = en ?? '';
    if (isEn) return e.length ? e : z;
    return z;
  };
}
