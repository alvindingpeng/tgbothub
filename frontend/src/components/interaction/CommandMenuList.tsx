'use client';

import { useMemo } from 'react';
import { Terminal, Pencil } from 'lucide-react';
import type { InteractionCommand } from '@/lib/types';

interface Props {
  commands: InteractionCommand[];
  onEdit: (id: string) => void;
  tr: (key: string, values?: Record<string, string | number>) => string;
}

/**
 * Telegram 斜杠命令菜单清单。
 * 列出所有勾选了 scope.in_menu 的命令 —— 它们会出现在用户输入 "/" 时的候选列表里。
 * 与下方的「按钮面板菜单」(MenuTree) 是两套完全不同的东西。
 */
export default function CommandMenuList({ commands, onEdit, tr }: Props) {
  const inMenu = useMemo(
    () =>
      commands
        .filter((c) => c.scope?.in_menu)
        .sort((a, b) => (a.name || '').localeCompare(b.name || '')),
    [commands],
  );

  return (
    <div className="mb-3 rounded-lg border border-emerald-200 bg-emerald-50/50 p-2 dark:border-emerald-900 dark:bg-emerald-950/30">
      <div className="mb-1 flex items-center gap-1.5">
        <Terminal className="h-3.5 w-3.5 text-emerald-600 dark:text-emerald-400" />
        <span className="flex-1 text-[11px] font-semibold text-emerald-800 dark:text-emerald-300">
          {tr('cmdMenuTitle')}
        </span>
        <span className="rounded bg-emerald-200/70 px-1 text-[10px] text-emerald-800 dark:bg-emerald-900 dark:text-emerald-300">
          {inMenu.length}
        </span>
      </div>
      <p className="mb-2 text-[10px] leading-relaxed text-emerald-700/80 dark:text-emerald-400/80">
        {tr('cmdMenuHint')}
      </p>

      {inMenu.length === 0 ? (
        <p className="rounded border border-dashed border-emerald-300 px-2 py-2 text-[10px] leading-relaxed text-emerald-600 dark:border-emerald-800 dark:text-emerald-400">
          {tr('cmdMenuEmpty')}
        </p>
      ) : (
        <ul className="max-h-52 space-y-0.5 overflow-auto">
          {inMenu.map((c) => (
            <li key={c.id}>
              <button
                type="button"
                onClick={() => onEdit(c.id)}
                title={tr('cmdMenuEditHint')}
                className={`group flex w-full items-center gap-1 rounded px-1.5 py-1 text-left text-xs hover:bg-emerald-100 dark:hover:bg-emerald-900/50 ${
                  c.enabled ? '' : 'opacity-50'
                }`}
              >
                <span className="shrink-0 font-mono text-[12px] text-emerald-800 dark:text-emerald-300">
                  /{c.name || tr('unnamed')}
                </span>
                <span className="flex-1 truncate text-[10px] text-emerald-700/70 dark:text-emerald-400/70">
                  {c.description || c.description_en}
                </span>
                {!c.enabled && (
                  <span className="shrink-0 rounded bg-zinc-200 px-1 text-[9px] text-zinc-500 dark:bg-zinc-700 dark:text-zinc-300">
                    {tr('disabledBadge')}
                  </span>
                )}
                <Pencil className="h-3 w-3 shrink-0 text-emerald-500 opacity-0 group-hover:opacity-100" />
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
