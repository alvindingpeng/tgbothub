import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { headers } from 'next/headers';
import { hasLocale, NextIntlClientProvider } from 'next-intl';
import { getTranslations, setRequestLocale } from 'next-intl/server';
import { routing, htmlLangMap, type AppLocale } from '@/i18n/routing';
import '../globals.css';
import ToastViewport from '@/components/ToastViewport';

type LayoutProps = {
  children: React.ReactNode;
  params: Promise<{ locale: string }>;
};

/** 站点规范域名（用于 canonical / hreflang / sitemap / OG 绝对地址） */
const SITE_URL = 'https://www.telegrambothub.com';

/**
 * 由 nginx 注入的真实外部 pathname（含 /CN 前缀）推导
 * en / zh-CN / x-default 三套 alternate 链接与 canonical。
 *
 * 说明：Next 16 在 generateMetadata 不注入 request.url，且 next-intl 的 as-needed
 * 前缀会在中间件里把外部 /CN/xxx 重写为内部 /xxx，故无法从 Next 内部拿到真实前缀路径。
 * 由 nginx 以 `X-Original-URI $uri` 把原始请求路径（如 /CN/skills）注入请求头，
 * 此处读取后统一推导。
 */
function buildAlternates(pathname: string) {
  const isCn = pathname.startsWith('/CN');
  const base = isCn ? pathname.slice(3) : pathname;
  const norm = base === '' || base === '/' ? '/' : base.replace(/\/+$/, '');
  const enUrl = SITE_URL + (norm === '/' ? '' : norm);
  const cnUrl = SITE_URL + (norm === '/' ? '/CN' : '/CN' + norm);
  return {
    canonical: isCn ? cnUrl : enUrl,
    languages: {
      en: enUrl,
      'zh-CN': cnUrl,
      'x-default': enUrl,
    },
  };
}

/** 构建 OG / Twitter Card 标签 */
function buildSocial(
  pathname: string,
  title: string,
  description: string,
  locale: string,
) {
  const isCn = pathname.startsWith('/CN');
  const base = isCn ? pathname.slice(3) : pathname;
  const norm = base === '' || base === '/' ? '' : base.replace(/\/+$/, '');
  const pageUrl = SITE_URL + (norm ? norm : '');
  // og:locale: en → en_US, zh-CN → zh_CN
  const ogLocale = locale === 'zh-CN' ? 'zh_CN' : 'en_US';

  return {
    openGraph: {
      type: 'website',
      url: pageUrl,
      siteName: 'TelegramBotHub',
      title,
      description,
      locale: ogLocale,
      images: [
        {
          url: SITE_URL + '/og-image-en.png',
          width: 1200,
          height: 630,
          alt: 'TelegramBotHub — Telegram Bot Management & Automation',
        },
      ],
    },
    twitter: {
      card: 'summary_large_image',
      title,
      description,
      images: [SITE_URL + '/og-image-en.png'],
      creator: '@telegrambothub',
    },
  };
}

/** 预生成 en 与 zh-CN 两套静态路由 */
export function generateStaticParams() {
  return routing.locales.map((locale) => ({ locale }));
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ locale: string }>;
}): Promise<Metadata> {
  const { locale } = await params;
  // 读取 nginx 注入的原始路径（含 /CN 前缀）；无该头时回退到首页路径。
  const hdrs = await headers();
  const rawPath = hdrs.get('x-original-uri') || '/';
  const pathname = rawPath.split('?')[0];
  const resolved = hasLocale(routing.locales, locale)
    ? locale
    : routing.defaultLocale;
  const t = await getTranslations({ locale: resolved, namespace: 'meta' });
  const pageTitle = t('title');
  const pageDesc = t('description');

  return {
    title: pageTitle,
    description: pageDesc,
    alternates: buildAlternates(pathname),
    ...buildSocial(pathname, pageTitle, pageDesc, resolved),
  };
}

export default async function LocaleLayout({ children, params }: LayoutProps) {
  const { locale } = await params;
  if (!hasLocale(routing.locales, locale)) {
    notFound();
  }
  // 启用静态渲染
  setRequestLocale(locale);

  return (
    <html lang={htmlLangMap[locale as AppLocale]}>
      <body
        style={{
          fontFamily:
            '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, "Noto Sans", "PingFang SC", "Microsoft YaHei", sans-serif',
        }}
      >
		<NextIntlClientProvider>{children}<ToastViewport/></NextIntlClientProvider>
      </body>
    </html>
  );
}
