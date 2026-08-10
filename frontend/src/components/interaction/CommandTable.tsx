'use client';

import { useMemo, useRef, useState } from 'react';
import type { InteractionCommand } from '@/lib/types';
import { Plus, Trash2, Search, ChevronRight, ChevronDown } from 'lucide-react';

type CmdFilter = 'all' | 'custom' | 'builtin';

interface CommandTableProps {
  commands: InteractionCommand[];
  selectedId: string | null;
  onSelect: (id: string | null) => void;
  onChange: (commands: InteractionCommand[]) => void;
  tr: (key: string, values?: Record<string, string | number>) => string;
}

const NAME_RE = /^[A-Za-z0-9_]+$/;

function makeCommand(order: number): InteractionCommand {
  return {
    id: crypto.randomUUID(),
    name: '',
    enabled: true,
    order,
    description: '',
    description_en: '',
    scope: { visibility: 'all', whitelist_user_ids: [], chat_types: [], in_menu: true, visible: true },
    params: [],
    param_mode: 'positional',
    rate_limit: { enabled: false, per_user_seconds: 0, per_chat_seconds: 0, exceeded_text: '' },
    actions: [],
    reply_markup: null,
    menu_only: false, // 手动新建 = 完全自定义命令，动作链生效
  };
}

interface Group {
  key: string;
  label: string;
  sublabel?: string;
  skillOff: boolean; // 技能未在本群启用
  commands: InteractionCommand[];
}

const CUSTOM_KEY = '__custom__';

export default function CommandTable({ commands, selectedId, onSelect, onChange, tr }: CommandTableProps) {
  const [adding, setAdding] = useState(false);
  const [name, setName] = useState('');
  const [nameErr, setNameErr] = useState<string | null>(null);
  const [pendingDelete, setPendingDelete] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<CmdFilter>('all');
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
  const rowRefs = useRef<(HTMLDivElement | null)[]>([]);

  // 搜索 + 分类过滤（不改动原顺序）
  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase().replace(/^\/+/, '');
    return commands.filter((c) => {
      if (filter === 'custom' && c.menu_only) return false;
      if (filter === 'builtin' && !c.menu_only) return false;
      if (!q) return true;
      return (
        c.name.toLowerCase().includes(q) ||
        (c.description || '').toLowerCase().includes(q) ||
        (c.description_en || '').toLowerCase().includes(q)
      );
    });
  }, [commands, query, filter]);

  // 按技能分组：自定义命令独立成组排最前，其余按技能名排序
  const groups = useMemo<Group[]>(() => {
    const map = new Map<string, Group>();
    const order: string[] = [];
    for (const c of filtered) {
      const key = c.skill_id || CUSTOM_KEY;
      let g = map.get(key);
      if (!g) {
        g = {
          key,
          label: key === CUSTOM_KEY ? tr('customGroup') : c.skill_name || c.skill_name_en || key,
          sublabel: key === CUSTOM_KEY ? undefined : c.skill_name_en || undefined,
          skillOff: c.skill_enabled === false,
          commands: [],
        };
        map.set(key, g);
        order.push(key);
      }
      g.commands.push(c);
    }
    order.sort((a, b) => {
      if (a === CUSTOM_KEY) return -1;
      if (b === CUSTOM_KEY) return 1;
      return map.get(a)!.label.localeCompare(map.get(b)!.label);
    });
    return order.map((k) => map.get(k)!);
  }, [filtered, tr]);

  // 扁平可见命令（用于键盘导航的 idx，跳过已折叠组）
  const flatVisible = useMemo(
    () => groups.flatMap((g) => (collapsed.has(g.key) ? [] : g.commands)),
    [groups, collapsed],
  );

  const builtinCount = commands.filter((c) => c.menu_only).length;
  const customCount = commands.length - builtinCount;

  const commitAdd = () => {
    const v = name.trim().replace(/^\/+/, '');
    if (!v) {
      setNameErr(tr('nameRequired'));
      return;
    }
    if (!NAME_RE.test(v)) {
      setNameErr(tr('nameInvalid'));
      return;
    }
    if (commands.some((c) => c.name === v)) {
      setNameErr(tr('nameDuplicate'));
      return;
    }
    onChange([...commands, { ...makeCommand(commands.length), name: v }]);
    setName('');
    setNameErr(null);
    setAdding(false);
  };

  const toggle = (id: string) => {
    onChange(commands.map((c) => (c.id === id ? { ...c, enabled: !c.enabled } : c)));
  };

  const remove = (id: string) => {
    onChange(commands.filter((c) => c.id !== id));
    if (selectedId === id) onSelect(null);
    setPendingDelete(null);
  };

  const focusRow = (idx: number) => {
    const el = rowRefs.current[idx];
    if (el) el.focus();
  };

  const onRowKey = (e: React.KeyboardEvent, idx: number, id: string) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      focusRow(Math.min(idx + 1, flatVisible.length - 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      focusRow(Math.max(idx - 1, 0));
    } else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      onSelect(id);
    } else if (e.key === 'Delete' || e.key === 'Backspace') {
      e.preventDefault();
      setPendingDelete(id);
    }
  };

  const toggleGroup = (key: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  return (
    <div className="flex h-full flex-col">
      <div className="mb-2 flex items-center justify-between px-1">
        <span className="text-xs font-medium text-zinc-600 dark:text-zinc-300">
          {tr('commands')}
          <span className="ml-1 text-zinc-400">{commands.length}</span>
        </span>
        <button
          type="button"
          onClick={() => {
            setAdding(true);
            setName('');
            setNameErr(null);
          }}
          className="inline-flex items-center gap-1 rounded border border-zinc-200 px-2 py-1 text-xs text-zinc-700 hover:bg-zinc-50 dark:border-zinc-700 dark:text-zinc-200 dark:hover:bg-zinc-800"
          aria-label={tr('addCommand')}
        >
          <Plus className="h-3.5 w-3.5" />
          {tr('addCommand')}
        </button>
      </div>

      {/* 搜索 + 分类 */}
      <div className="mb-2 space-y-1.5 px-1">
        <div className="relative">
          <Search className="pointer-events-none absolute left-2 top-1/2 h-3 w-3 -translate-y-1/2 text-zinc-400" />
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={tr('searchCommands')}
            aria-label={tr('searchCommands')}
            className="w-full rounded border border-zinc-200 py-1 pl-7 pr-2 text-xs outline-none focus:border-indigo-400 dark:border-zinc-700 dark:bg-zinc-900"
          />
        </div>
        <div className="flex items-center gap-1" role="group" aria-label={tr('filterLabel')}>
          {([
            ['all', tr('filterAll'), commands.length],
            ['custom', tr('filterCustom'), customCount],
            ['builtin', tr('filterBuiltin'), builtinCount],
          ] as [CmdFilter, string, number][]).map(([key, label, count]) => (
            <button
              key={key}
              type="button"
              aria-pressed={filter === key}
              onClick={() => setFilter(key)}
              className={`rounded px-1.5 py-0.5 text-[10px] ${
                filter === key
                  ? 'bg-indigo-100 text-indigo-700 dark:bg-indigo-950 dark:text-indigo-300'
                  : 'text-zinc-500 hover:bg-zinc-100 dark:hover:bg-zinc-800'
              }`}
            >
              {label} {count}
            </button>
          ))}
        </div>
      </div>

      {adding && (
        <div className="mb-2 rounded border border-zinc-200 p-2 dark:border-zinc-800">
          <input
            autoFocus
            value={name}
            onChange={(e) => {
              setName(e.target.value);
              setNameErr(null);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter') commitAdd();
              if (e.key === 'Escape') {
                setAdding(false);
                setName('');
              }
            }}
            placeholder={tr('addCommandName')}
            aria-label={tr('addCommandName')}
            className="w-full rounded border border-zinc-200 px-2 py-1 text-xs outline-none focus:border-indigo-400 dark:border-zinc-700 dark:bg-zinc-900"
          />
          <p className="mt-1 text-[11px] text-zinc-400">{tr('addCommandHint')}</p>
          {nameErr && <div className="mt-1 text-[11px] text-red-500">{nameErr}</div>}
          <div className="mt-2 flex items-center gap-2">
            <button
              type="button"
              onClick={commitAdd}
              className="rounded bg-indigo-600 px-2 py-1 text-xs text-white hover:bg-indigo-500"
            >
              {tr('add')}
            </button>
            <button
              type="button"
              onClick={() => {
                setAdding(false);
                setName('');
              }}
              className="rounded border border-zinc-200 px-2 py-1 text-xs text-zinc-600 dark:border-zinc-700 dark:text-zinc-300"
            >
              {tr('cancel')}
            </button>
          </div>
        </div>
      )}

      {commands.length === 0 && !adding && (
        <div className="px-1 py-2 text-xs text-zinc-400">{tr('noCommands')}</div>
      )}
      {commands.length > 0 && filtered.length === 0 && (
        <div className="px-1 py-2 text-xs text-zinc-400">{tr('noMatch')}</div>
      )}

      <div
        className="min-h-0 flex-1 space-y-1 overflow-auto pr-1"
        role="listbox"
        aria-label={tr('commands')}
        aria-activedescendant={selectedId ? `cmd-${selectedId}` : undefined}
      >
        {groups.map((g) => {
          const isCollapsed = collapsed.has(g.key);
          return (
            <div key={g.key}>
              <button
                type="button"
                onClick={() => toggleGroup(g.key)}
                aria-expanded={!isCollapsed}
                className="flex w-full items-center gap-1 rounded bg-zinc-100 px-2 py-1.5 text-left text-[11px] font-semibold text-zinc-600 hover:bg-zinc-200 dark:bg-zinc-800 dark:text-zinc-300 dark:hover:bg-zinc-700"
              >
                {isCollapsed ? (
                  <ChevronRight className="h-3 w-3 shrink-0" />
                ) : (
                  <ChevronDown className="h-3 w-3 shrink-0" />
                )}
                <span className="flex-1 truncate">{g.label}</span>
                {g.sublabel && (
                  <span className="truncate text-[10px] font-normal text-zinc-400">{g.sublabel}</span>
                )}
                {g.skillOff && (
                  <span
                    title={tr('skillOffHint')}
                    className="shrink-0 rounded bg-amber-100 px-1 text-[9px] text-amber-700 dark:bg-amber-950 dark:text-amber-300"
                  >
                    {tr('skillOffBadge')}
                  </span>
                )}
                <span className="shrink-0 rounded bg-zinc-200 px-1 text-[10px] text-zinc-500 dark:bg-zinc-700">
                  {g.commands.length}
                </span>
              </button>

              {!isCollapsed &&
                g.commands.map((c) => {
                  const idx = flatVisible.findIndex((x) => x.id === c.id);
                  return (
                    <div
                      key={c.id}
                      id={`cmd-${c.id}`}
                      ref={(el) => {
                        rowRefs.current[idx] = el;
                      }}
                      role="option"
                      aria-selected={selectedId === c.id}
                      tabIndex={0}
                      onClick={() => onSelect(c.id)}
                      onKeyDown={(e) => onRowKey(e, idx, c.id)}
                      className={`group flex cursor-pointer flex-col gap-0.5 rounded px-2 py-1.5 text-xs ${
                        selectedId === c.id
                          ? 'bg-indigo-50 dark:bg-indigo-950'
                          : 'hover:bg-zinc-100 dark:hover:bg-zinc-800'
                      } ${!c.enabled ? 'opacity-50' : ''}`}
                    >
                      <div className="flex items-center gap-1">
                        <span className="flex-1 truncate font-mono text-[13px] text-indigo-700 dark:text-indigo-300">
                          /{c.name || tr('unnamed')}
                        </span>
                        {c.scope?.in_menu && (
                          <span
                            title={tr('inMenuHint')}
                            className="shrink-0 rounded bg-emerald-100 px-1 text-[10px] text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300"
                          >
                            {tr('inMenuBadge')}
                          </span>
                        )}
                        {c.menu_only && (
                          <span
                            title={tr('menuOnlyHint')}
                            className="shrink-0 rounded bg-sky-100 px-1 text-[10px] text-sky-700 dark:bg-sky-950 dark:text-sky-300"
                          >
                            {tr('menuOnlyBadge')}
                          </span>
                        )}
                        {c.skill_enabled === false && (
                          <span
                            title={tr('skillOffHint')}
                            className="shrink-0 rounded bg-amber-100 px-1 text-[10px] text-amber-700 dark:bg-amber-950 dark:text-amber-300"
                          >
                            {tr('skillOffBadge')}
                          </span>
                        )}
                        <button
                          type="button"
                          aria-label={tr('toggleEnabled')}
                          aria-pressed={c.enabled}
                          onClick={(e) => {
                            e.stopPropagation();
                            toggle(c.id);
                          }}
                          className="rounded p-0.5 text-zinc-400 hover:bg-zinc-200 dark:hover:bg-zinc-700"
                        >
                          <span className={c.enabled ? 'text-emerald-500' : 'text-zinc-300'}>
                            {c.enabled ? '●' : '○'}
                          </span>
                        </button>
                        <button
                          type="button"
                          aria-label={tr('delete')}
                          onClick={(e) => {
                            e.stopPropagation();
                            setPendingDelete(c.id);
                          }}
                          className="rounded p-0.5 text-zinc-400 hover:bg-red-100 hover:text-red-500 dark:hover:bg-red-950"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                      {(c.description || c.description_en) && (
                        <div className="truncate pl-0.5 text-[10px] text-zinc-400">
                          {c.description || c.description_en}
                        </div>
                      )}
                    </div>
                  );
                })}
            </div>
          );
        })}
      </div>

      {pendingDelete && (
        <div className="mt-2 rounded border border-red-200 bg-red-50 p-2 text-xs dark:border-red-900 dark:bg-red-950">
          <div className="mb-2 text-red-600 dark:text-red-300">
            {tr('deleteConfirmBody', {
              name: commands.find((c) => c.id === pendingDelete)?.name ?? '',
            })}
          </div>
          <div className="flex gap-2">
            <button
              type="button"
              onClick={() => remove(pendingDelete)}
              className="rounded bg-red-600 px-2 py-1 text-white hover:bg-red-500"
            >
              {tr('confirm')}
            </button>
            <button
              type="button"
              onClick={() => setPendingDelete(null)}
              className="rounded border border-zinc-200 px-2 py-1 text-zinc-600 dark:border-zinc-700 dark:text-zinc-300"
            >
              {tr('cancel')}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
