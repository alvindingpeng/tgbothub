'use client';

import { useEffect, useRef, useState, useTransition } from 'react';
import { Check, ChevronDown, Globe } from 'lucide-react';
import { useLocale, useTranslations } from 'next-intl';
import { useParams } from 'next/navigation';
import { cn } from '@/lib/utils';
import { usePathname, useRouter } from '@/i18n/navigation';
import { localeOptions, LOCALE_COOKIE, type AppLocale } from '@/i18n/routing';

/**
 * 顶部导航语言切换下拉菜单。
 *
 * 切换后三处同步生效：
 *   1. URL 前缀 —— 选中文加 "/CN"，选英文去掉前缀（由 i18n/navigation 的 router 自动处理）
 *   2. <html lang> —— 由 [locale]/layout 依据 locale 渲染
 *   3. 菜单高亮 —— 当前语言打勾并显示 EN / CN 标识
 *
 * 同时写入 NEXT_LOCALE cookie，使用户下次直接访问无前缀地址时仍回到所选语言。
 */
export default function LangDropdown({ compact = false }: { compact?: boolean }) {
  const t = useTranslations('lang');
  const locale = useLocale() as AppLocale;
  const router = useRouter();
  const pathname = usePathname();
  const params = useParams();
  const [open, setOpen] = useState(false);
  const [isPending, startTransition] = useTransition();
  const boxRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onClickOutside = (event: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener('mousedown', onClickOutside);
    return () => document.removeEventListener('mousedown', onClickOutside);
  }, [open]);

  const current = localeOptions.find((option) => option.locale === locale) ?? localeOptions[0];

  const switchTo = (next: AppLocale) => {
    setOpen(false);
    if (next === locale) return;
    // 记住用户选择：一年有效
    document.cookie = `${LOCALE_COOKIE}=${next};path=/;max-age=${60 * 60 * 24 * 365};samesite=lax`;
    startTransition(() => {
      // 保留当前路径与动态参数，仅切换 locale（前缀自动增删）
      router.replace(
        // @ts-expect-error -- pathname 为运行时字符串，动态段参数由 params 透传
        { pathname, params },
        { locale: next },
      );
    });
  };

  return (
    <div className="relative" ref={boxRef}>
      <button
        type="button"
        onClick={() => setOpen((value) => !value)}
        disabled={isPending}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label={t('switchLanguage')}
        title={t('switchLanguage')}
        className={cn(
          'flex items-center gap-1.5 rounded-lg border border-border bg-tertiary text-text-secondary hover:text-accent hover:border-accent/40 transition-colors',
          compact ? 'px-2 py-1.5 text-xs' : 'px-3 py-1.5 text-xs font-medium',
          isPending && 'opacity-60 cursor-wait',
        )}
      >
        <Globe className="w-3.5 h-3.5" />
        <span>{current.tag}</span>
        <ChevronDown className={cn('w-3 h-3 opacity-60 transition-transform', open && 'rotate-180')} />
      </button>

      {open && (
        <div
          role="listbox"
          className="absolute right-0 top-full mt-1.5 min-w-[168px] rounded-lg border border-border bg-card shadow-lg z-[60] overflow-hidden"
        >
          <div className="px-3 py-2 text-[10px] font-semibold uppercase tracking-wider text-text-muted border-b border-border">
            {t('switchLanguage')}
          </div>
          {localeOptions.map((option) => {
            const active = option.locale === locale;
            return (
              <button
                key={option.locale}
                type="button"
                role="option"
                aria-selected={active}
                onClick={() => switchTo(option.locale)}
                className={cn(
                  'w-full flex items-center justify-between gap-3 px-3 py-2 text-sm transition-colors',
                  active ? 'bg-accent/10 text-accent font-semibold' : 'hover:bg-tertiary',
                )}
              >
                <span className="flex items-center gap-2">
                  <span
                    className={cn(
                      'inline-flex items-center justify-center min-w-[26px] px-1 py-0.5 rounded text-[10px] font-bold',
                      active ? 'bg-accent text-white' : 'bg-tertiary text-text-muted',
                    )}
                  >
                    {option.tag}
                  </span>
                  {option.label}
                </span>
                {active && <Check className="w-3.5 h-3.5" />}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}
