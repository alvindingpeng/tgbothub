'use client';

import { useState } from 'react';
import { useTranslations } from 'next-intl';
import type { InteractionVersion } from '@/lib/types';
import { History, RotateCcw } from 'lucide-react';

interface Props {
  versions: InteractionVersion[];
  publishing: boolean;
  onRollback: (version: number) => void;
}

function fmt(ts: string | null): string {
  if (!ts) return '—';
  const d = new Date(ts);
  return Number.isNaN(d.getTime()) ? ts : d.toLocaleString();
}

export default function VersionHistory({ versions, publishing, onRollback }: Props) {
  const tr = useTranslations('interaction');
  const [pending, setPending] = useState<number | null>(null);

  const statusLabel = (s: string) =>
    s === 'published'
      ? tr('versionStatusPublished')
      : s === 'archived'
        ? tr('versionStatusArchived')
        : tr('versionStatusDraft');

  const sorted = [...versions].sort((a, b) => b.version - a.version);

  return (
    <div className="space-y-2">
      {sorted.length === 0 && <div className="text-xs text-zinc-400">{tr('versionPlaceholder')}</div>}

      {sorted.map((v) => (
        <div key={v.version} className="rounded border border-zinc-200 p-2 text-xs dark:border-zinc-800">
          <div className="flex items-center justify-between">
            <span className="font-mono font-medium text-zinc-700 dark:text-zinc-200">
              v{v.version}
              {v.status === 'published' && (
                <span className="ml-1 rounded bg-emerald-100 px-1 text-[10px] text-emerald-700 dark:bg-emerald-900 dark:text-emerald-200">
                  {tr('currentVersion')}
                </span>
              )}
            </span>
            <span className="text-[10px] text-zinc-400">{statusLabel(v.status)}</span>
          </div>
          {v.note && <div className="mt-0.5 text-zinc-500">{v.note}</div>}
          <div className="mt-0.5 text-[10px] text-zinc-400">
            {tr('versionBy', { user: v.created_by || '—' })} · {fmt(v.created_at)}
          </div>
          <div className="mt-1 flex flex-wrap items-center gap-1 text-[10px]">
            <span className={`rounded px-1.5 py-0.5 ${
              v.deployment_status === 'applied'
                ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900 dark:text-emerald-200'
                : v.deployment_status === 'failed'
                  ? 'bg-red-100 text-red-700 dark:bg-red-950 dark:text-red-300'
                  : 'bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300'
            }`}>
              {tr(`deploymentStatus${v.deployment_status === 'applied' ? 'Applied' : v.deployment_status === 'failed' ? 'Failed' : 'Pending'}`)}
            </span>
            {v.worker_applied_at && <span className="text-zinc-400">{tr('workerApplied')}</span>}
            {v.telegram_synced_at && <span className="text-zinc-400">{tr('telegramSynced')}</span>}
          </div>
          {v.sync_error && (
            <div className="mt-1 break-words rounded bg-red-50 p-1.5 text-[10px] text-red-700 dark:bg-red-950 dark:text-red-300">
              {v.sync_error}
            </div>
          )}

          {pending === v.version ? (
            <div className="mt-2 rounded border border-red-200 bg-red-50 p-2 text-red-600 dark:border-red-900 dark:bg-red-950 dark:text-red-300">
              <div className="mb-2">{tr('rollbackConfirm', { v: v.version })}</div>
              <div className="flex gap-2">
                <button
                  type="button"
                  disabled={publishing}
                  onClick={() => {
                    onRollback(v.version);
                    setPending(null);
                  }}
                  className="rounded bg-red-600 px-2 py-1 text-white hover:bg-red-500 disabled:opacity-50"
                >
                  {tr('confirm')}
                </button>
                <button
                  type="button"
                  onClick={() => setPending(null)}
                  className="rounded border border-zinc-200 px-2 py-1 text-zinc-600 dark:border-zinc-700 dark:text-zinc-300"
                >
                  {tr('cancel')}
                </button>
              </div>
            </div>
          ) : (
            <button
              type="button"
              disabled={publishing}
              onClick={() => setPending(v.version)}
              className="mt-2 inline-flex items-center gap-1 rounded border border-zinc-200 px-2 py-1 text-[11px] text-zinc-600 hover:bg-zinc-50 disabled:opacity-50 dark:border-zinc-700 dark:text-zinc-300 dark:hover:bg-zinc-800"
            >
              <RotateCcw className="h-3 w-3" />
              {tr('rollback')}
            </button>
          )}
        </div>
      ))}

      {publishing && (
        <div className="flex items-center gap-1 text-[11px] text-zinc-400">
          <History className="h-3 w-3" />
          {tr('publishing')}
        </div>
      )}
    </div>
  );
}
