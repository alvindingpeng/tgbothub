'use client';

import { useEffect, useState } from 'react';
import { useParams } from 'next/navigation';
import { useTranslations } from 'next-intl';
import { useRouter } from '@/i18n/navigation';
import AppShell from '@/components/layout/AppShell';
import { getBotChats, listBots, addChat, getBotProcessStatus, restartBot } from '@/lib/api';
import type { BotWithStats, Chat, ProcessStatus } from '@/lib/types';
import { Link } from '@/i18n/navigation';
import { ArrowLeft, Plus, X, Settings, Terminal, RefreshCw, Activity, LayoutGrid } from 'lucide-react';
import TwoWayInboxManager from '@/components/twoway/TwoWayInboxManager';

export default function BotDetailPage() {
  const tr = useTranslations('botDetail');
  const params = useParams();
  const router = useRouter();
  const botId = params.id as string;
  const [bot, setBot] = useState<BotWithStats | null>(null);
  const [chats, setChats] = useState<Chat[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [showAddModal, setShowAddModal] = useState(false);
  const [chatIdInput, setChatIdInput] = useState('');
  const [addingChat, setAddingChat] = useState(false);
  const [addError, setAddError] = useState('');
  const [processStatus, setProcessStatus] = useState<ProcessStatus | null>(null);
  const [restarting, setRestarting] = useState(false);

  const fetchData = () => {
    setLoading(true);
    setError('');
    Promise.all([listBots(), getBotChats(botId), getBotProcessStatus(botId)])
      .then(([botsData, chatsData, procStatus]) => {
        const found = botsData.find((b: BotWithStats) => b.id === botId);
        if (found) {
          setBot(found);
        } else {
          setError(tr('notFound'));
        }
        setChats(chatsData || []);
        setProcessStatus(procStatus);
      })
      .catch(() => {
        setError(tr('loadFailed'));
        setChats([]);
      })
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    fetchData();
    // 定时刷新进程状态
    const interval = setInterval(() => {
      getBotProcessStatus(botId).then(setProcessStatus).catch(() => {});
    }, 15000);
    return () => clearInterval(interval);
  }, [botId]);

  const handleRestart = async () => {
    setRestarting(true);
    try {
      await restartBot(botId);
      // 等待 2 秒后刷新状态
      setTimeout(() => {
        getBotProcessStatus(botId).then(setProcessStatus);
        setRestarting(false);
      }, 2000);
    } catch {
      setRestarting(false);
    }
  };

  const handleAddChat = async () => {
    const chatId = Number(chatIdInput);
    if (!chatId || isNaN(chatId)) {
      setAddError(tr('modal.invalidChatId'));
      return;
    }
    setAddingChat(true);
    setAddError('');
    try {
      await addChat(botId, chatId);
      setShowAddModal(false);
      setChatIdInput('');
      // 刷新群组列表
      const updatedChats = await getBotChats(botId);
      setChats(updatedChats || []);
    } catch (err: unknown) {
      const axiosErr = err as { response?: { data?: { error?: string } } };
      setAddError(axiosErr?.response?.data?.error || tr('modal.addFailed'));
    } finally {
      setAddingChat(false);
    }
  };

  if (loading) {
    return (
      <AppShell title={tr('title')}>
        <div className="text-sm text-text-muted">{tr('loading')}</div>
      </AppShell>
    );
  }

  if (error && !bot) {
    return (
      <AppShell title={tr('title')}>
        <div className="bg-card border border-border rounded-card p-8 text-center">
          <p className="text-sm text-text-secondary mb-4">{error}</p>
          <button
            onClick={() => router.push('/bots')}
            className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover"
          >
            {tr('backToList')}
          </button>
        </div>
      </AppShell>
    );
  }

  return (
    <AppShell
      title={bot?.first_name || tr('title')}
      subtitle={`@${bot?.username} · ${bot?.status === 'active' ? tr('statusRunning') : tr('statusPaused')}`}
    >
      <div className="space-y-6">
        {/* Bot info card */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center gap-4">
            <div className="w-12 h-12 rounded-lg flex items-center justify-center text-lg font-bold bg-accent text-white">
              {bot?.first_name?.[0] || '?'}
            </div>
            <div className="flex-1">
              <h2 className="text-lg font-bold">{bot?.first_name}</h2>
              <p className="text-sm text-text-secondary">@{bot?.username}</p>
            </div>
            <div className="flex items-center gap-2">
              {chats[0] && (
                <Link
                  href={`/studio/${botId}/${chats[0].id}`}
                  title={tr('chats.manageCommandsHint')}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-accent text-white hover:bg-accent-hover transition-colors"
                >
                  <Terminal className="w-3.5 h-3.5" />
                  {tr('chats.manageCommands')}
                  <span className="flex items-center gap-1 pl-1.5 ml-0.5 border-l border-white/30 text-[10px] font-normal opacity-90">
                    <LayoutGrid className="w-3 h-3" />
                    {tr('chats.menusBadge')}
                  </span>
                </Link>
              )}
              <span
                className={`text-xs px-2.5 py-1 rounded-full font-medium ${
                  bot?.status === 'active' ? 'bg-success/10 text-success' : 'bg-warning/10 text-warning'
                }`}
              >
                {bot?.status === 'active' ? tr('statusRunning') : tr('statusPaused')}
              </span>
            </div>
          </div>
        </div>

        {/* Process Status */}
        {processStatus && (
          <div className="bg-card border border-border rounded-card shadow-sm p-5">
            <div className="flex items-center justify-between mb-3">
              <div className="flex items-center gap-2">
                <Activity className="w-4 h-4 text-text-secondary" />
                <h3 className="text-sm font-semibold">{tr('proc.title')}</h3>
              </div>
              <button
                onClick={handleRestart}
                disabled={restarting}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-tertiary text-text-secondary hover:bg-hover transition-colors disabled:opacity-50"
              >
                <RefreshCw className={`w-3.5 h-3.5 ${restarting ? 'animate-spin' : ''}`} />
                {restarting ? tr('proc.restarting') : tr('proc.restart')}
              </button>
            </div>
            <div className="grid grid-cols-2 gap-4 text-xs sm:grid-cols-4">
              <div>
                <div className="text-text-muted mb-1">{tr('proc.state')}</div>
                <div className="flex items-center gap-1.5">
                  <span className={`w-2 h-2 rounded-full ${
                    processStatus.status === 'running' ? 'bg-success' :
                    processStatus.status === 'crashed' ? 'bg-danger' :
                    processStatus.status === 'stopped' ? 'bg-text-muted' :
                    'bg-warning'
                  }`} />
                  <span className="font-medium">
                    {processStatus.status === 'running' ? tr('proc.running') :
                     processStatus.status === 'crashed' ? tr('proc.crashed') :
                     processStatus.status === 'stopped' ? tr('proc.stopped') :
                     processStatus.status === 'starting' ? tr('proc.starting') : tr('proc.restartingState')}
                  </span>
                </div>
              </div>
              <div>
                <div className="text-text-muted mb-1">PID</div>
                <div className="font-mono">{processStatus.pid || '-'}</div>
              </div>
              <div>
                <div className="text-text-muted mb-1">{tr('proc.uptime')}</div>
                <div>{processStatus.uptime_seconds > 0 ? tr('proc.uptimeValue', { m: Math.floor(processStatus.uptime_seconds / 60), s: processStatus.uptime_seconds % 60 }) : '-'}</div>
              </div>
              <div>
                <div className="text-text-muted mb-1">{tr('proc.restartCount')}</div>
                <div className={processStatus.restart_count > 0 ? 'text-warning font-medium' : ''}>{processStatus.restart_count}</div>
              </div>
            </div>
          </div>
        )}

        <TwoWayInboxManager botId={botId} />

        {/* Chat list */}
        <div>
          <div className="flex items-center justify-between mb-3">
            <h3 className="text-sm font-semibold">{tr('chats.title', { count: chats.length })}</h3>
            <button
              onClick={() => setShowAddModal(true)}
              className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-accent text-white hover:bg-accent-hover transition-colors"
            >
              <Plus className="w-3.5 h-3.5" />
              {tr('chats.add')}
            </button>
          </div>

          {chats.length === 0 ? (
            <div className="bg-card border border-border rounded-card p-8 text-center">
              <div className="text-4xl mb-3">💬</div>
              <p className="text-sm font-medium text-text-secondary mb-1">{tr('chats.emptyTitle')}</p>
              <p className="text-xs text-text-muted mb-4 max-w-md mx-auto">
                {tr('chats.emptyDesc')}
              </p>
              <button
                onClick={() => setShowAddModal(true)}
                className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover"
              >
                {tr('chats.addManually')}
              </button>
            </div>
          ) : (
            <div className="grid grid-cols-2 gap-4">
              {chats.map((chat) => (
                <div
                  key={chat.id}
                  className="bg-card border border-border rounded-card shadow-sm p-5 hover:border-border-light hover:shadow-md hover:-translate-y-0.5 transition-all"
                >
                  <div className="flex items-center justify-between mb-2">
                    <div className="text-sm font-medium truncate">{chat.title}</div>
                    <span className="text-[10px] px-1.5 py-0.5 rounded bg-tertiary text-text-muted shrink-0 ml-2">
                      {chat.type === 'supergroup' ? tr('chats.supergroup') : chat.type === 'group' ? tr('chats.group') : chat.type}
                    </span>
                  </div>
                  <div className="flex items-center justify-between">
                    <span className="text-xs text-text-muted">{tr('chats.members', { count: chat.member_count })}</span>
                    <div className="flex items-center gap-3">
                      <Link
                        href={`/skills/config/${botId}/${chat.id}`}
                        className="flex items-center gap-1 text-xs text-accent hover:underline"
                      >
                        <Settings className="w-3 h-3" />
                        {tr('chats.configSkills')}
                      </Link>
                      <Link
                        href={`/studio/${botId}/${chat.id}`}
                        title={tr('chats.manageCommandsHint')}
                        className="flex items-center gap-1 px-2 py-1 rounded-md bg-accent/10 text-accent hover:bg-accent/20 text-xs font-medium transition-colors"
                      >
                        <Terminal className="w-3 h-3" />
                        {tr('chats.manageCommands')}
                        <span className="flex items-center gap-0.5 pl-1 ml-0.5 border-l border-accent/30 text-[10px] font-normal">
                          <LayoutGrid className="w-2.5 h-2.5" />
                          {tr('chats.menusBadge')}
                        </span>
                      </Link>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      {/* Add Chat Modal */}
      {showAddModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4">
          <div className="max-h-[calc(100dvh-2rem)] w-full max-w-md overflow-y-auto rounded-card border border-border bg-card p-6 shadow-lg">
            <div className="flex items-center justify-between mb-4">
              <h3 className="text-lg font-bold">{tr('modal.title')}</h3>
              <button
                onClick={() => { setShowAddModal(false); setChatIdInput(''); setAddError(''); }}
                className="p-1 rounded-md hover:bg-tertiary transition-colors"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            {addError && (
              <div className="mb-4 p-3 rounded-lg bg-danger/10 text-danger text-sm">{addError}</div>
            )}
            <div className="space-y-4">
              <div>
                <label className="block text-sm font-medium mb-1.5">{tr('modal.chatIdLabel')}</label>
                <input
                  type="text"
                  value={chatIdInput}
                  onChange={(e) => setChatIdInput(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                  placeholder={tr('modal.chatIdPlaceholder')}
                />
                <p className="text-[11px] text-text-muted mt-1.5">
                  {tr('modal.hint1')}{' '}
                  {tr.rich('modal.hint2', {
                    code: (chunks) => <code className="bg-tertiary px-1 rounded">{chunks}</code>,
                  })}
                </p>
              </div>
              <div className="flex gap-3">
                <button
                  onClick={handleAddChat}
                  disabled={!chatIdInput || addingChat}
                  className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50"
                >
                  {addingChat ? tr('modal.adding') : tr('modal.add')}
                </button>
                <button
                  onClick={() => { setShowAddModal(false); setChatIdInput(''); setAddError(''); }}
                  className="px-4 py-2 rounded-lg text-sm font-medium bg-tertiary text-text-secondary"
                >
                  {tr('modal.cancel')}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </AppShell>
  );
}
