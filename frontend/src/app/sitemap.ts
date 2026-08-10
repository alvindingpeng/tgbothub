import type { MetadataRoute } from 'next';
import { locales, localePrefixes } from '@/i18n/routing';

const SITE_URL = 'https://www.telegrambothub.com';

/** 公开可索引的营销页（不含 [locale] 前缀的纯路径；鉴权页 /admin /settings 等不纳入）。 */
const PUBLIC_PATHS = [
  '', // 首页
  '/skills', // 技能商店
  '/automation', // 自动化
  '/commands', // 命令管理（/commands 落地页，独立 index）
  '/bots', // 机器人
  '/groups', // 群组
];

/** 按 locale 拼接 URL：英文无前缀，中文加 /CN */
function localizedPath(path: string, locale: string): string {
  const prefix = localePrefixes[locale as keyof typeof localePrefixes];
  if (!prefix) return path || '/';
  return path ? `${prefix}${path}` : prefix;
}

export default function sitemap(): MetadataRoute.Sitemap {
  const now = new Date();
  const entries: MetadataRoute.Sitemap = [];

  for (const path of PUBLIC_PATHS) {
    const enUrl = SITE_URL + localizedPath(path, 'en');
    const cnUrl = SITE_URL + localizedPath(path, 'zh-CN');
    entries.push({
      url: enUrl,
      lastModified: now,
      changeFrequency: 'weekly',
      priority: path === '' ? 1 : 0.7,
      alternates: {
        languages: {
          en: enUrl,
          'zh-CN': cnUrl,
        },
      },
    });
  }

  // 兜底：确保两种 locale 的索引都能被找到（即使某路径未被上述显式列出）
  for (const locale of locales) {
    if (locale === 'en') continue; // en 已由 PUBLIC_PATHS 覆盖
    const url = SITE_URL + localizedPath('', locale);
    if (!entries.some((e) => e.url === url)) {
      entries.push({
        url,
        lastModified: now,
        changeFrequency: 'weekly',
        priority: 0.8,
        alternates: {
          languages: {
            en: SITE_URL + '/',
            'zh-CN': url,
          },
        },
      });
    }
  }

  return entries;
}
