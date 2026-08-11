import createMiddleware from 'next-intl/middleware';
import { NextResponse, type NextRequest } from 'next/server';
import { routing, LOCALE_COOKIE, localePrefixes } from './i18n/routing';

const intlProxy = createMiddleware(routing);

const CN_PREFIX = localePrefixes['zh-CN'] as string; // '/CN'

export default function proxy(request: NextRequest) {
  const { pathname } = request.nextUrl;

  // next-intl rewrites public paths to these internal locale routes. Next.js 16
  // sends the rewrite through the proxy again, so render them without another
  // normalization pass to avoid a redirect loop.
  if (/^\/(?:en|zh-CN)(?:\/|$)/.test(pathname)) {
    return NextResponse.next();
  }

  // 语言判定优先级：URL 前缀 > cookie（用户显式选择） > 默认英文
  // 说明：Accept-Language 自动探测已关闭，确保无 cookie 访客首屏即英文。
  const hasCnPrefix = pathname === CN_PREFIX || pathname.startsWith(`${CN_PREFIX}/`);
  if (!hasCnPrefix) {
    const cookieLocale = request.cookies.get(LOCALE_COOKIE)?.value;
    if (cookieLocale === 'zh-CN') {
      const url = request.nextUrl.clone();
      url.pathname = pathname === '/' ? CN_PREFIX : `${CN_PREFIX}${pathname}`;
      return NextResponse.redirect(url);
    }
  }

  return intlProxy(request);
}

export const config = {
  // 跳过 API 代理、Next 内部资源、静态文件
  matcher: ['/((?!api|_next|_vercel|favicon.ico|.*\\..*).*)'],
};
