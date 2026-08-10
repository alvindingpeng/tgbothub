'use client';

import { useLocale, useTranslations } from 'next-intl';
import type { InteractionValidationIssue } from '@/lib/types';
import { ShieldCheck, AlertTriangle } from 'lucide-react';

interface Props {
  issues: InteractionValidationIssue[];
  validated: boolean;
  validating: boolean;
}

export default function IssuePanel({ issues, validated, validating }: Props) {
  const tr = useTranslations('interaction');
  const locale = useLocale();

  const msg = (i: InteractionValidationIssue) => (locale === 'zh-CN' ? i.message : i.message_en) || i.message;

  let body: React.ReactNode;
  if (validating) {
    body = <div className="text-xs text-zinc-400">{tr('validating')}</div>;
  } else if (!validated) {
    body = <div className="text-xs text-zinc-400">{tr('issuePlaceholder')}</div>;
  } else if (issues.length === 0) {
    body = (
      <div className="flex items-center gap-1 text-xs text-emerald-600 dark:text-emerald-400">
        <ShieldCheck className="h-3.5 w-3.5" />
        {tr('noIssues')}
      </div>
    );
  } else {
    const errors = issues.filter((i) => i.severity === 'error').length;
    const warnings = issues.length - errors;
    body = (
      <div className="space-y-2">
        <div className="text-[11px] text-zinc-500">
          {errors > 0 && (
            <span className="mr-2 font-medium text-red-500">
              {errors} {tr('issueError')}
            </span>
          )}
          {warnings > 0 && (
            <span className="font-medium text-amber-500">
              {warnings} {tr('issueWarning')}
            </span>
          )}
        </div>
        <ul className="space-y-1.5">
          {issues.map((i, idx) => {
            const isErr = i.severity === 'error';
            return (
              <li
                key={idx}
                className={`rounded border p-1.5 text-[11px] ${
                  isErr
                    ? 'border-red-200 bg-red-50 dark:border-red-900 dark:bg-red-950'
                    : 'border-amber-200 bg-amber-50 dark:border-amber-900 dark:bg-amber-950'
                }`}
              >
                <div className="flex items-center gap-1">
                  <AlertTriangle
                    className={`h-3 w-3 shrink-0 ${isErr ? 'text-red-500' : 'text-amber-500'}`}
                  />
                  <span className="font-mono text-zinc-400">{i.path}</span>
                </div>
                <div className="mt-0.5 text-zinc-600 dark:text-zinc-300">{msg(i)}</div>
              </li>
            );
          })}
        </ul>
      </div>
    );
  }

  return <div>{body}</div>;
}
