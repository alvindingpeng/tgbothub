'use client';

import { useState, useMemo } from 'react';
import { useParams } from 'next/navigation';
import { useLocale, useTranslations } from 'next-intl';
import AppShell from '@/components/layout/AppShell';
import { useInteractionConfig } from '@/lib/useInteractionConfig';
import CommandTable from '@/components/interaction/CommandTable';
import CommandInspector from '@/components/interaction/CommandInspector';
import MenuTree from '@/components/interaction/MenuTree';
import CommandMenuList from '@/components/interaction/CommandMenuList';
import MenuNodeEditor from '@/components/interaction/MenuNodeEditor';
import IssuePanel from '@/components/interaction/IssuePanel';
import VersionHistory from '@/components/interaction/VersionHistory';
import LegacyPanels from '@/components/interaction/LegacyPanels';
import MenuButtonEditor from '@/components/interaction/MenuButtonEditor';
import type { InteractionCommand, InteractionMenu, InteractionCommandButtonRef } from '@/lib/types';
import { Save, Play, ShieldCheck, History, Terminal, LayoutGrid, DownloadCloud, X, Clock, Menu } from 'lucide-react';

type Tab = 'commands' | 'menus' | 'panels' | 'menubutton';

export default function InteractionPage() {
  const params = useParams();
  const botId = String(params.botId);
  const chatId = String(params.chatId);
  const locale = useLocale();
  const tr = useTranslations('interaction');

  const [tab, setTab] = useState<Tab>('commands');
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [selectedMenuId, setSelectedMenuId] = useState<string | null>(null);
  const [importedNote, setImportedNote] = useState<number | null>(null);

  const {
    config,
    loading,
    saving,
    validating,
    validated,
    publishing,
    error,
    issues,
    versions,
    savedAt,
    autoFilled,
    dismissAutoFilled,
    importBuiltins,
    patch,
    save,
    validate,
    publish,
    rollback,
  } = useInteractionConfig(botId, chatId);

  // 必须在 early return 之前调用，否则 loading→loaded 切换时 hook 数量变化会触发 React #300
  const commands = config?.commands ?? [];
  const menus = config?.menus ?? [];
  const selected = commands.find((c) => c.id === selectedId) ?? null;
  const selectedMenu = menus.find((m) => m.id === selectedMenuId) ?? null;

  // 反向引用：哪些菜单按钮通过「调用命令」行为指向当前命令（命令 ↔ 按钮 连线可视化）
  const referencedBy = useMemo<InteractionCommandButtonRef[]>(() => {
    if (!selected) return [];
    const refs: InteractionCommandButtonRef[] = [];
    // 防御：旧数据某条菜单可能缺 buttons 字段（JSONB null），或按钮缺 behavior —— 一律按空/跳过处理
    for (const m of menus) {
      const btns = Array.isArray(m.buttons) ? m.buttons : [];
      for (const b of btns) {
        const beh = b.behavior;
        const cb = beh && beh.type === 'command' ? beh.command : undefined;
        if (cb && (cb.command_id === selected.id || (cb.command_id === '' && cb.command_name === selected.name))) {
          refs.push({
            menuId: m.id,
            menuTitle: m.title || m.title_en || m.id,
            buttonId: b.id,
            buttonText: b.text || b.text_en || '',
          });
        }
      }
    }
    return refs;
  }, [menus, selected]);

  if (loading && !config) {
    return (
      <AppShell>
        <div className="p-6 text-sm text-zinc-500">{tr('loading')}</div>
      </AppShell>
    );
  }

  const gotoRef = (menuId: string) => {
    setSelectedMenuId(menuId);
    setTab('menus');
  };

  const updateCommand = (cmd: InteractionCommand) => {
    patch((c) => ({ ...c, commands: c.commands.map((x) => (x.id === cmd.id ? cmd : x)) }));
  };
  const updateMenu = (menu: InteractionMenu) => {
    patch((c) => ({ ...c, menus: (c.menus ?? []).map((x) => (x.id === menu.id ? menu : x)) }));
  };

  const handleImport = () => {
    const added = importBuiltins();
    setImportedNote(added);
    window.setTimeout(() => setImportedNote(null), 4000);
  };

  // surface field-level validation details and localized plan messages
  const firstValidationIssue = error === 'interaction validation failed' ? issues[0] : undefined;
  let errorText = error;
  if (firstValidationIssue) {
    errorText = `${firstValidationIssue.path}: ${locale === 'zh-CN' ? firstValidationIssue.message : firstValidationIssue.message_en || firstValidationIssue.message}`;
  } else if (error?.includes('不可发布')) {
    errorText = tr('publishProOnly');
  } else if (error?.includes('不可回滚')) {
    errorText = tr('rollbackProOnly');
  }

  const tabBtn = (id: Tab, label: string, count: number | null, Icon: typeof Terminal) => (
    <button
      key={id}
      type="button"
      role="tab"
      aria-selected={tab === id}
      onClick={() => setTab(id)}
      className={`inline-flex items-center gap-1.5 border-b-2 px-3 py-2 text-xs font-medium transition-colors ${
        tab === id
          ? 'border-indigo-500 text-indigo-600 dark:text-indigo-400'
          : 'border-transparent text-zinc-500 hover:text-zinc-700 dark:hover:text-zinc-300'
      }`}
    >
      <Icon className="h-3.5 w-3.5" />
      {label}
      {count !== null && (
        <span className="rounded bg-zinc-100 px-1 text-[10px] text-zinc-500 dark:bg-zinc-800">{count}</span>
      )}
    </button>
  );

  return (
    <AppShell>
      <div className="flex h-full flex-col">
        {/* top bar */}
        <div className="flex items-center justify-between gap-2 border-b border-zinc-200 px-4 pt-3 dark:border-zinc-800">
          <div className="pb-2">
            <div className="flex items-center gap-2">
              <h1 className="text-sm font-semibold text-zinc-800 dark:text-zinc-100">{tr('title')}</h1>
              <span className="rounded bg-zinc-100 px-1.5 py-0.5 text-[10px] text-zinc-400 dark:bg-zinc-800">
                {tr('draftLabel')}
              </span>
            </div>
            <p className="text-xs text-zinc-500">{tr('subtitle')}</p>
            <p className="mt-0.5 text-[11px] text-zinc-400">{tr('publishHint')}</p>
          </div>
          <div className="flex items-center gap-2 pb-2">
            <button
              type="button"
              onClick={() => validate()}
              disabled={validating}
              className="inline-flex items-center gap-1 rounded-md border border-zinc-200 px-3 py-1.5 text-xs font-medium text-zinc-700 hover:bg-zinc-50 disabled:opacity-50 dark:border-zinc-700 dark:text-zinc-200 dark:hover:bg-zinc-800"
            >
              <ShieldCheck className="h-4 w-4" />
              {tr('validate')}
            </button>
            <button
              type="button"
              onClick={() => save()}
              disabled={saving}
              className="inline-flex items-center gap-1 rounded-md border border-zinc-200 px-3 py-1.5 text-xs font-medium text-zinc-700 hover:bg-zinc-50 disabled:opacity-50 dark:border-zinc-700 dark:text-zinc-200 dark:hover:bg-zinc-800"
            >
              <Save className="h-4 w-4" />
              {tr('save')}
            </button>
            {savedAt && !saving && <span className="text-[11px] text-emerald-500">{tr('saved')}</span>}
            <button
              type="button"
              onClick={() => publish()}
              disabled={publishing}
              className="inline-flex items-center gap-1 rounded-md bg-indigo-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
            >
              <Play className="h-4 w-4" />
              {tr('publish')}
            </button>
          </div>
        </div>

        {/* tabs */}
        <div
          role="tablist"
          aria-label={tr('title')}
          className="flex items-center gap-1 border-b border-zinc-200 px-4 dark:border-zinc-800"
        >
          {tabBtn('commands', tr('commandsTab'), commands.length, Terminal)}
          {tabBtn('menus', tr('menusTab'), menus.length, LayoutGrid)}
          {tabBtn('panels', tr('panelsTab'), null, Clock)}
          {tabBtn('menubutton', tr('menuButtonTab'), null, Menu)}
          <div className="ml-auto py-1.5">
            {tab === 'commands' && (
              <button
                type="button"
                onClick={handleImport}
                className="inline-flex items-center gap-1 rounded-md border border-zinc-200 px-2.5 py-1 text-[11px] font-medium text-zinc-600 hover:bg-zinc-50 dark:border-zinc-700 dark:text-zinc-300 dark:hover:bg-zinc-800"
                title={tr('importCommandsHint')}
              >
                <DownloadCloud className="h-3.5 w-3.5" />
                {tr('importCommands')}
              </button>
            )}
          </div>
        </div>

        {/* first-open auto-fill notice */}
        {autoFilled > 0 && (
          <div className="flex items-start gap-2 border-b border-indigo-200 bg-indigo-50 px-4 py-2 text-[11px] text-indigo-700 dark:border-indigo-900 dark:bg-indigo-950 dark:text-indigo-300">
            <DownloadCloud className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <p className="flex-1">{tr('autoFilledNote', { count: autoFilled })}</p>
            <button
              type="button"
              onClick={dismissAutoFilled}
              aria-label={tr('dismiss')}
              className="rounded p-0.5 hover:bg-indigo-100 dark:hover:bg-indigo-900"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        )}

        {importedNote !== null && (
          <div className="border-b border-emerald-200 bg-emerald-50 px-4 py-1.5 text-[11px] text-emerald-700 dark:border-emerald-900 dark:bg-emerald-950 dark:text-emerald-300">
            {importedNote > 0 ? tr('importedCount', { count: importedNote }) : tr('importedNone')}
          </div>
        )}

        {tab === 'menus' && (
          <div className="border-b border-zinc-200 bg-zinc-50 px-4 py-1.5 text-[11px] leading-relaxed text-zinc-500 dark:border-zinc-800 dark:bg-zinc-900/60">
            {tr('menuConceptHint')}
          </div>
        )}

        {errorText && (
          <div className="border-b border-red-200 bg-red-50 px-4 py-2 text-xs text-red-600 dark:border-red-900 dark:bg-red-950">
            {errorText}
          </div>
        )}

        {/* legacy panels: full-width workspace */}
        {tab === 'panels' && (
          <div className="min-h-0 flex-1 overflow-auto p-4">
            <p className="mb-3 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-[11px] text-amber-700 dark:border-amber-900 dark:bg-amber-950 dark:text-amber-300">
              {tr('panelsTabHint')}
            </p>
            <LegacyPanels botId={botId} chatId={chatId} />
          </div>
        )}

        {/* 3-column workspace */}
        <div className={`min-h-0 flex-1 grid-cols-1 xl:grid-cols-[340px_minmax(0,1fr)_300px] ${tab === 'panels' || tab === 'menubutton' ? 'hidden' : 'grid'}`}>
          {/* left: list */}
          <aside className="overflow-auto border-r border-zinc-200 p-2 dark:border-zinc-800">
            {tab === 'commands' ? (
              <CommandTable
                commands={commands}
                selectedId={selectedId}
                onSelect={setSelectedId}
                onChange={(cmds) => patch((c) => ({ ...c, commands: cmds }))}
                tr={tr}
              />
            ) : (
              <div className="flex h-full flex-col">
                <CommandMenuList
                  commands={commands}
                  onEdit={(id) => {
                    setSelectedId(id);
                    setTab('commands');
                  }}
                  tr={tr}
                />
                <div className="min-h-0 flex-1">
                  <MenuTree
                    menus={menus}
                    selectedId={selectedMenuId}
                    onSelect={setSelectedMenuId}
                    onChange={(next) => patch((c) => ({ ...c, menus: next }))}
                    tr={tr}
                  />
                </div>
              </div>
            )}
          </aside>

          {/* center: inspector */}
          <section className="min-w-0 overflow-auto p-4">
            {tab === 'commands' ? (
              selected ? (
                <CommandInspector
                  command={selected}
                  menus={menus}
                  referencedBy={referencedBy}
                  onGotoRef={gotoRef}
                  onChange={updateCommand}
                />
              ) : (
                <div className="text-xs text-zinc-400">{tr('selectToEdit')}</div>
              )
            ) : selectedMenu ? (
              <MenuNodeEditor menu={selectedMenu} menus={menus} commands={commands} onChange={updateMenu} tr={tr} />
            ) : (
              <div className="text-xs text-zinc-400">{tr('selectMenuToEdit')}</div>
            )}
          </section>

          {/* right: issues + versions */}
          <aside className="min-w-0 space-y-4 overflow-auto border-zinc-200 p-3 lg:border-l dark:border-zinc-800">
            <div>
              <div className="mb-2 flex items-center gap-1 text-xs font-medium text-zinc-600 dark:text-zinc-300">
                <ShieldCheck className="h-3.5 w-3.5" />
                {tr('issues')}
              </div>
              <IssuePanel issues={issues} validated={validated} validating={validating} />
            </div>
            <div>
              <div className="mb-2 flex items-center gap-1 text-xs font-medium text-zinc-600 dark:text-zinc-300">
                <History className="h-3.5 w-3.5" />
                {tr('versions')}
              </div>
              <VersionHistory versions={versions} publishing={publishing} onRollback={rollback} />
            </div>
          </aside>
        </div>

        {/* 菜单按钮设置：单表单，占满工作区 */}
        {tab === 'menubutton' && (
          <div className="min-h-0 flex-1 overflow-auto p-4">
            <MenuButtonEditor
              value={config?.settings?.menu_button ?? { type: 'commands', text: '', web_app_url: '' }}
              onChange={(mb) => patch((c) => ({ ...c, settings: { ...c.settings, menu_button: mb } }))}
              tr={tr}
            />
          </div>
        )}
      </div>
    </AppShell>
  );
}
