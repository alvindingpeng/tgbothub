'use client';

import { useLocale } from 'next-intl';
import type { InteractionMenu } from '@/lib/types';

interface Props {
  menu: InteractionMenu;
  tr: (k: string, v?: Record<string, unknown>) => string;
}

/** Telegram 风格内联键盘高保真预览：按 layout.columns 排布，含返回/关闭系统按钮与分页提示。 */
export default function KeyboardPreview({ menu, tr }: Props) {
  const locale = useLocale();
  const label = (b: InteractionMenu['buttons'][number]) =>
    locale === 'zh-CN' ? b.text || b.text_en || tr('unnamed') : b.text_en || b.text || tr('unnamed');
  const behaviorLabel = (type: string) =>
    ({
      navigate: tr('behaviorNavigate'),
      run_actions: tr('behaviorRunActions'),
      command: tr('behaviorCommand'),
      url: tr('behaviorUrl'),
      web_app: tr('behaviorWebApp'),
      share: tr('behaviorShare'),
      switch_inline_current: tr('behaviorSwitchInlineCurrent'),
      switch_inline_chosen: tr('behaviorSwitchInlineChosen'),
      login_url: tr('behaviorLoginUrl'),
    } as Record<string, string>)[type] ?? type;

  const cols = Math.max(1, Math.min(8, menu.layout.columns));
  const btns = menu.buttons;
  const rows: typeof btns[] = [];
  for (let i = 0; i < btns.length; i += cols) rows.push(btns.slice(i, i + cols));

  const disabledCount = btns.filter((b) => !b.enabled).length;
  const paginated = menu.layout.pagination.enabled;
  const pageSize = menu.layout.pagination.page_size || 8;
  const totalPages = paginated && btns.length > 0 ? Math.ceil(btns.length / pageSize) : 1;

  return (
    <div className="mx-auto w-full max-w-[300px] rounded-2xl border border-zinc-700 bg-zinc-900 p-3 shadow-inner">
      {/* 头部消息预览 */}
      {menu.header.mode !== 'none' && menu.header.text && (
        <div className="mb-2 rounded-lg bg-zinc-800 px-3 py-2 text-xs text-zinc-100">
          {menu.header.text.split('\n')[0]}
          {menu.header.text.includes('\n') && <span className="text-zinc-500"> …</span>}
        </div>
      )}

      {/* 按钮网格 */}
      <div className="space-y-1.5">
        {rows.map((row, ri) => (
          <div key={ri} className="flex gap-1.5">
            {row.map((b) => (
              <div
                key={b.id}
                title={behaviorLabel(b.behavior.type)}
                className={`flex-1 rounded-lg px-2 py-2 text-center text-[11px] font-medium ${
                  b.enabled
                    ? 'bg-zinc-100 text-zinc-800'
                    : 'bg-zinc-700/50 text-zinc-500 line-through'
                }`}
              >
                {label(b)}
              </div>
            ))}
          </div>
        ))}

        {btns.length === 0 && (
          <div className="rounded-lg border border-dashed border-zinc-700 px-2 py-4 text-center text-[11px] text-zinc-500">
            {tr('noButtons')}
          </div>
        )}

        {/* 系统按钮 */}
        {menu.layout.show_back && (
          <div className="flex gap-1.5">
            <div className="flex-1 rounded-lg bg-zinc-700 px-2 py-2 text-center text-[11px] font-medium text-zinc-200">
              {tr('backBtn')}
            </div>
          </div>
        )}
        {menu.layout.show_close && (
          <div className="flex gap-1.5">
            <div className="flex-1 rounded-lg bg-zinc-700 px-2 py-2 text-center text-[11px] font-medium text-zinc-200">
              {tr('closeBtn')}
            </div>
          </div>
        )}
      </div>

      {/* 分页 / 状态提示 */}
      {(paginated || disabledCount > 0) && (
        <div className="mt-2 flex items-center justify-between text-[10px] text-zinc-500">
          <span>
            {paginated && btns.length > pageSize
              ? tr('previewPaginationNote', { n: pageSize })
              : ''}
          </span>
          <span>
            {btns.length} / {disabledCount > 0 ? `${disabledCount} ${tr('disabled')}` : ''}
          </span>
        </div>
      )}
      {totalPages > 1 && (
        <div className="mt-1 text-center text-[10px] text-zinc-500">
          1 / {totalPages}
        </div>
      )}
    </div>
  );
}
