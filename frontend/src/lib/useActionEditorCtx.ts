'use client';

import { useEffect, useMemo, useState } from 'react';
import { useLocale } from 'next-intl';
import api, { getRuleSchemas } from '@/lib/api';
import type { RuleSchemas, SchemaParamSpec } from '@/lib/types';
import type { ActionEditorCtx, ActionMeta } from '@/app/[locale]/automation/ActionListEditor';

interface CredLite {
  id: string;
  name: string;
  preview: string;
}

/**
 * 复用 CommandInspector 里的 ctx 构建逻辑，供任意需要挂载 ActionListEditor 的地方使用
 * （菜单 on_enter、按钮 run_actions 等）。返回 ActionEditorCtx 以及 schema 是否就绪。
 */
export function useActionEditorCtx(trA: (k: string) => string) {
  const locale = useLocale();
  const [schemas, setSchemas] = useState<RuleSchemas | null>(null);
  const [credentials, setCredentials] = useState<CredLite[]>([]);

  useEffect(() => {
    getRuleSchemas()
      .then(setSchemas)
      .catch(() => setSchemas(null));
    api
      .get('/credentials')
      .then((r) => {
        const arr = Array.isArray(r.data) ? r.data : [];
        setCredentials(
          arr.map((c: { id: string; name?: string; title?: string; preview?: string }) => ({
            id: c.id,
            name: c.name || c.title || c.id,
            preview: c.preview || '',
          })),
        );
      })
      .catch(() => setCredentials([]));
  }, []);

  const pickLabel = (key?: string, zh?: string, en?: string): string => {
    const fallback = locale === 'zh-CN' ? zh || en || '' : en || zh || '';
    if (!key) return fallback;
    const t = trA(key);
    return t === key ? fallback : t;
  };

  const schemaActions = useMemo(
    () =>
      (schemas?.actions || []).map((a) => ({
        value: a.type,
        label: pickLabel(a.i18n_key, a.label_zh, a.label_en),
        desc: pickLabel(a.desc_i18n_key, a.desc_zh, a.desc_en),
        params: a.params || [],
        is_branch: !!a.is_branch,
      })),
    [schemas, locale],
  );
  const schemaFields = useMemo(
    () => (schemas?.fields || []).map((f) => ({ value: f.value, label: pickLabel(f.i18n_key, f.label_zh, f.label_en) })),
    [schemas, locale],
  );
  const schemaOperators = useMemo(
    () =>
      (schemas?.operators || []).map((o) => ({
        value: o.value,
        label: pickLabel(o.i18n_key, o.label_zh, o.label_en),
        needsValue: o.needs_value,
      })),
    [schemas, locale],
  );

  const FALLBACK_ACTIONS: ActionMeta[] = [
    { value: 'delete_message', label: trA('act.delete'), desc: trA('act.deleteDesc'), params: [] as SchemaParamSpec[] },
    {
      value: 'reply',
      label: trA('act.reply'),
      desc: trA('act.replyDesc'),
      params: [{ key: 'text', type: 'text', label_zh: trA('cfg.replyText'), label_en: trA('cfg.replyText') }],
    },
    {
      value: 'send_to_chat',
      label: trA('act.sendToChat'),
      desc: trA('act.sendToChatDesc'),
      params: [{ key: 'text', type: 'text', label_zh: trA('cfg.sendText'), label_en: trA('cfg.sendText') }],
    },
    { value: 'warn', label: trA('act.warn'), desc: trA('act.warnDesc'), params: [] as SchemaParamSpec[] },
    { value: 'kick', label: trA('act.kick'), desc: trA('act.kickDesc'), params: [] as SchemaParamSpec[] },
    { value: 'ban', label: trA('act.ban'), desc: trA('act.banDesc'), params: [] as SchemaParamSpec[] },
  ];
  const FALLBACK_FIELDS = [
    { value: 'text', label: trA('field.text') },
    { value: 'caption', label: trA('field.caption') },
    { value: 'username', label: trA('field.username') },
  ];
  const FALLBACK_OPERATORS = [
    { value: 'contains', label: trA('op.contains'), needsValue: true },
    { value: 'equals', label: trA('op.equals'), needsValue: true },
    { value: 'regex', label: trA('op.regex'), needsValue: true },
    { value: 'is_empty', label: trA('op.isEmpty'), needsValue: false },
  ];

  const ctx: ActionEditorCtx = useMemo(
    () => ({
      ACTIONS: schemas ? schemaActions : FALLBACK_ACTIONS,
      FIELDS: schemas ? schemaFields : FALLBACK_FIELDS,
      OPERATORS: schemas ? schemaOperators : FALLBACK_OPERATORS,
      credentials,
      pickLabel,
      tr: trA,
      locale,
    }),
    [
      schemas,
      schemaActions,
      schemaFields,
      schemaOperators,
      credentials,
      locale,
    ],
  );

  return { ctx, ready: !!schemas || true };
}
