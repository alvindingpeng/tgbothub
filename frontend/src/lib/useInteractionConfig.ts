'use client';

import { useCallback, useEffect, useState } from 'react';
import {
  getInteraction,
  saveInteraction,
  validateInteraction,
  publishInteraction,
  listInteractionVersions,
  rollbackInteraction,
  getCommands,
} from '@/lib/api';
import { mergeBuiltinCommands, syncBuiltinMeta } from '@/lib/interactionModel';
import type {
  InteractionConfig,
  InteractionValidationIssue,
  InteractionVersion,
  InteractionSaveResult,
  CommandSetting,
} from '@/lib/types';

/** pull the server-provided message out of an axios (or plain) error */
function extractError(e: unknown): string {
  const ax = e as { response?: { data?: { error?: string } }; message?: string };
  return ax?.response?.data?.error || ax?.message || 'request failed';
}

function extractIssues(e: unknown): InteractionValidationIssue[] | null {
  const ax = e as { response?: { data?: { issues?: unknown } } };
  const issues = ax?.response?.data?.issues;
  return Array.isArray(issues) ? issues as InteractionValidationIssue[] : null;
}

const emptyConfig = (botId: string, chatId: string): InteractionConfig => ({
  schema_version: 1,
  bot_id: botId,
  chat_id: Number(chatId),
  meta: { name: '', updated_by: '', updated_at: '' },
  commands: [],
  menus: [],
  settings: {
    menu_button: { type: 'commands', text: '', web_app_url: '' },
    callback_ttl_hours: 24,
    fallback: { enabled: false, text: '' },
  },
});

export function useInteractionConfig(botId: string, chatId: string) {
  const [config, setConfig] = useState<InteractionConfig | null>(null);
  const [etag, setEtag] = useState<string>('');
  const [versions, setVersions] = useState<InteractionVersion[]>([]);
  const [issues, setIssues] = useState<InteractionValidationIssue[]>([]);
  const [validated, setValidated] = useState(false);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [validating, setValidating] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [savedAt, setSavedAt] = useState<number | null>(null);
  /** 本群所有内置技能命令（旧「命令管理」的数据源），用于自动填充与「补导入」 */
  const [builtins, setBuiltins] = useState<CommandSetting[]>([]);
  /** 首次打开自动填充了多少条内置命令（>0 时页面顶部提示，用户保存后即固化） */
  const [autoFilled, setAutoFilled] = useState(0);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const loaded = await getInteraction(botId, chatId);
      const cfg: InteractionConfig = loaded.config;
      setEtag(loaded.etag);

      // 兼容旧数据：menu_button.type 可能为空串（早期版本未默认）。归一化为 default，
      // 否则校验/发布会报 MENU_BUTTON_TYPE_INVALID，且编辑器无高亮选中。
      if (cfg?.settings?.menu_button && !cfg.settings.menu_button.type) {
        cfg.settings.menu_button.type = 'default';
      }

      // 拉取内置技能命令（失败不阻断主流程：Studio 仍能编辑自定义命令）
      let list: CommandSetting[] = [];
      try {
        const raw = await getCommands(botId, chatId);
        list = Array.isArray(raw) ? (raw as CommandSetting[]) : [];
      } catch {
        /* non-fatal */
      }
      setBuiltins(list);

      // 首次打开（草稿里一条命令都没有）→ 自动把已启用技能的命令导入成「仅菜单覆盖」命令，
      // 这样旧的命令管理内容立刻能在可视化编辑器里看到并编辑，而行为完全不受影响。
      if ((cfg?.commands?.length ?? 0) === 0 && list.length > 0) {
        const { commands, added } = mergeBuiltinCommands([], list);
        setConfig({ ...cfg, commands });
        setAutoFilled(added);
      } else {
        // 已有命令：刷新技能元数据（skill_enabled 等），否则技能后来启用/停用了，
        // 左侧列表徽标仍是导入那一刻的陈旧快照，会和详情页的「启用命令」勾选看起来自相矛盾。
        const merged = mergeBuiltinCommands(cfg?.commands ?? [], list);
        const commands = syncBuiltinMeta(merged.commands, list);
        setConfig({ ...cfg, commands });
        setAutoFilled(merged.added);
      }
    } catch (e: unknown) {
      setError(extractError(e));
    } finally {
      setLoading(false);
      setValidated(false);
    }
  }, [botId, chatId]);

  /** 手动补导入：新启用技能后，把列表里还缺的内置命令追加进来（不覆盖已有配置） */
  const importBuiltins = useCallback((): number => {
    if (!config) return 0;
    const current = config.commands ?? [];
    // 补导入的同时刷新已有命令的技能元数据，否则刚启用的技能其旧命令仍挂着「技能未启用」
    const merged = mergeBuiltinCommands(current, builtins);
    const commands = syncBuiltinMeta(merged.commands, builtins);
    if (merged.added === 0 && commands === current) return 0;
    setConfig({ ...config, commands });
    setValidated(false);
    return merged.added;
  }, [config, builtins]);

  const loadVersions = useCallback(async () => {
    try {
      const loaded = await listInteractionVersions(botId, chatId);
      setVersions(Array.isArray(loaded) ? loaded : []);
    } catch {
      /* non-fatal */
    }
  }, [botId, chatId]);

  useEffect(() => {
    load();
    loadVersions();
  }, [load, loadVersions]);

  // Publishing and Telegram application are separate steps. Keep the visible
  // deployment state current while a published version is pending or being
  // retried after a partial/temporary Telegram failure.
  useEffect(() => {
    const needsRefresh = versions.some(v => v.status === 'published' && v.deployment_status !== 'applied');
    if (!needsRefresh) return;
    const timer = window.setInterval(() => { void loadVersions(); }, 5000);
    return () => window.clearInterval(timer);
  }, [versions, loadVersions]);

  useEffect(() => {
    let revision = 0;
    const refresh = async () => {
      const current = ++revision;
      try {
        const list: CommandSetting[] = await getCommands(botId, chatId);
        if (current !== revision || !Array.isArray(list)) return;
        setBuiltins(list);
        setConfig(prev => {
          if (!prev) return prev;
          const merged = mergeBuiltinCommands(prev.commands, list);
          const commands = syncBuiltinMeta(merged.commands, list);
          return commands === prev.commands ? prev : { ...prev, commands };
        });
        setValidated(false);
      } catch {
        // Keep unsaved edits on transient API failures.
      }
    };
    window.addEventListener('focus', refresh);
    window.addEventListener('tbh:skills', refresh);
    return () => {
      revision++;
      window.removeEventListener('focus', refresh);
      window.removeEventListener('tbh:skills', refresh);
    };
  }, [botId, chatId]);

  const patch = useCallback((updater: (c: InteractionConfig) => InteractionConfig) => {
    setConfig((prev) => (prev ? updater(prev) : prev));
    setValidated(false);
  }, []);

  const save = useCallback(async () => {
    if (!config) return;
    setSaving(true);
    setError(null);
    try {
      const res: InteractionSaveResult = await saveInteraction(botId, chatId, config, etag || undefined);
      setEtag(res.checksum);
      setSavedAt(Date.now());
      setAutoFilled(0); // 草稿已落库，自动填充提示可以撤掉
      return res;
    } catch (e: unknown) {
      setError(extractError(e));
      throw e;
    } finally {
      setSaving(false);
    }
  }, [botId, chatId, config, etag]);

  const validate = useCallback(async () => {
    if (!config) return;
    setValidating(true);
    setError(null);
    try {
      const res = await validateInteraction(botId, chatId, config);
      setIssues(res.issues || []);
      setValidated(true);
      return res;
    } catch (e: unknown) {
      setError(extractError(e));
      throw e;
    } finally {
      setValidating(false);
    }
  }, [botId, chatId, config]);

  const publish = useCallback(
    async (note?: string) => {
      if (!config) return;
      setPublishing(true);
      setError(null);
      try {
        await publishInteraction(botId, chatId, { note: note || '', config });
        await load();
        await loadVersions();
      } catch (e: unknown) {
        const publishIssues = extractIssues(e);
        if (publishIssues) {
          setIssues(publishIssues);
          setValidated(true);
        }
        await loadVersions();
        setError(extractError(e));
      } finally {
        setPublishing(false);
      }
    },
    [botId, chatId, config, load, loadVersions],
  );

  const rollback = useCallback(
    async (version: number) => {
      setPublishing(true);
      setError(null);
      try {
        await rollbackInteraction(botId, chatId, version);
        await load();
        await loadVersions();
      } catch (e: unknown) {
        await loadVersions();
        setError(extractError(e));
        throw e;
      } finally {
        setPublishing(false);
      }
    },
    [botId, chatId, load, loadVersions],
  );

  return {
    config,
    etag,
    versions,
    issues,
    validated,
    loading,
    saving,
    validating,
    publishing,
    error,
    savedAt,
    builtins,
    autoFilled,
    dismissAutoFilled: () => setAutoFilled(0),
    importBuiltins,
    setConfig,
    patch,
    load,
    refreshVersions: loadVersions,
    save,
    validate,
    publish,
    rollback,
  };
}

export default useInteractionConfig;
