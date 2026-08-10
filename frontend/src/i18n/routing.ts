import { defineRouting } from 'next-intl/routing';

/**
 * 全站国际化路由配置（单一数据源）
 *
 * 设计约定：
 * - locale 标识使用标准 BCP47（'en' / 'zh-CN'），保证 Intl 日期/数字格式化正确、<html lang> 合法。
 * - URL 前缀通过 custom prefixes 映射：英文无前缀（/bots），中文加 "CN" 前缀（/CN/bots）。
 * - defaultLocale = 'en'：无 cookie 的访客首屏即英文。
 *
 * 扩展其他语言时，只需三步（无需改动任何页面代码）：
 *   1. 在 locales 中追加 locale 标识，例如 'ja'
 *   2. 在 localePrefixes 中追加 URL 前缀，例如 ja: '/JP'
 *   3. 新增 src/messages/ja.json（缺失 key 自动回退英文）
 */
export const locales = ['en', 'zh-CN'] as const;
export type AppLocale = (typeof locales)[number];

export const defaultLocale: AppLocale = 'en';

/** locale -> URL 前缀。默认语言（en）无前缀。 */
export const localePrefixes: Partial<Record<AppLocale, string>> = {
  'zh-CN': '/CN',
};

/** locale -> <html lang> 属性值 */
export const htmlLangMap: Record<AppLocale, string> = {
  en: 'en',
  'zh-CN': 'zh-CN',
};

/** 语言下拉菜单展示元数据（顺序即菜单顺序） */
export const localeOptions: {
  locale: AppLocale;
  /** 菜单里的自称（始终用该语言自身书写） */
  label: string;
  /** 前缀标识，用于在 UI 中提示 URL 规则 */
  tag: string;
}[] = [
  { locale: 'en', label: 'English', tag: 'EN' },
  { locale: 'zh-CN', label: '中文', tag: 'CN' },
];

export const LOCALE_COOKIE = 'NEXT_LOCALE';

export const routing = defineRouting({
  locales,
  defaultLocale,
  localePrefix: {
    mode: 'as-needed',
    prefixes: localePrefixes,
  },
  localeCookie: {
    name: LOCALE_COOKIE,
    maxAge: 60 * 60 * 24 * 365,
    sameSite: 'lax',
  },
  // 关闭基于 Accept-Language 的自动探测，确保「默认英文」。
  // cookie 记忆由 src/middleware.ts 显式处理（优先级高于默认值）。
  localeDetection: false,
});
