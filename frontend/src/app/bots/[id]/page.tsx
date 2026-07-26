'use client';

import { useEffect, useState } from 'react';
import { useParams, useRouter } from 'next/navigation';
import AppShell from '@/components/layout/AppShell';
import { getBotChats, listBots, addChat, getBotProcessStatus, restartBot } from '@/lib/api';
import type { BotWithStats, Chat, ProcessStatus } from '@/lib/types';
import Link from 'next/link';
import { ArrowLeft, Plus, X, Settings, Terminal, RefreshCw, Activity } from 'lucide-react';

export default function BotDetailPage() {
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
          setError('机器人不存在或无权访问');
        }
        setChats(chatsData || []);
        setProcessStatus(procStatus);
      })
      .catch(() => {
        setError('加载失败，请稍后重试');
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
      setAddError('请输入有效的 Chat ID');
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
      setAddError(axiosErr?.response?.data?.error || '添加失败');
    } finally {
      setAddingChat(false);
    }
  };

  if (loading) {
    return (
      <AppShell title="机器人详情">
        <div className="text-sm text-text-muted">加载中...</div>
      </AppShell>
    );
  }

  if (error && !bot) {
    return (
      <AppShell title="机器人详情">
        <div className="bg-card border border-border rounded-card p-8 text-center">
          <p className="text-sm text-text-secondary mb-4">{error}</p>
          <button
            onClick={() => router.push('/bots')}
            className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover"
          >
            返回机器人列表
          </button>
        </div>
      </AppShell>
    );
  }

  return (
    <AppShell
      title={bot?.first_name || '机器人详情'}
      subtitle={`@${bot?.username} · ${bot?.status === 'active' ? '运行中' : '已暂停'}`}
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
            <span
              className={`text-xs px-2.5 py-1 rounded-full font-medium ${
                bot?.status === 'active' ? 'bg-success/10 text-success' : 'bg-warning/10 text-warning'
              }`}
            >
              {bot?.status === 'active' ? '运行中' : '已暂停'}
            </span>
          </div>
        </div>

        {/* Process Status */}
        {processStatus && (
          <div className="bg-card border border-border rounded-card shadow-sm p-5">
            <div className="flex items-center justify-between mb-3">
              <div className="flex items-center gap-2">
                <Activity className="w-4 h-4 text-text-secondary" />
                <h3 className="text-sm font-semibold">进程状态</h3>
              </div>
              <button
                onClick={handleRestart}
                disabled={restarting}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-tertiary text-text-secondary hover:bg-hover transition-colors disabled:opacity-50"
              >
                <RefreshCw className={`w-3.5 h-3.5 ${restarting ? 'animate-spin' : ''}`} />
                {restarting ? '重启中...' : '重启进程'}
              </button>
            </div>
            <div className="grid grid-cols-4 gap-4 text-xs">
              <div>
                <div className="text-text-muted mb-1">状态</div>
                <div className="flex items-center gap-1.5">
                  <span className={`w-2 h-2 rounded-full ${
                    processStatus.status === 'running' ? 'bg-success' :
                    processStatus.status === 'crashed' ? 'bg-danger' :
                    processStatus.status === 'stopped' ? 'bg-text-muted' :
                    'bg-warning'
                  }`} />
                  <span className="font-medium">
                    {processStatus.status === 'running' ? '运行中' :
                     processStatus.status === 'crashed' ? '已崩溃' :
                     processStatus.status === 'stopped' ? '已停止' :
                     processStatus.status === 'starting' ? '启动中' : '重启中'}
                  </span>
                </div>
              </div>
              <div>
                <div className="text-text-muted mb-1">PID</div>
                <div className="font-mono">{processStatus.pid || '-'}</div>
              </div>
              <div>
                <div className="text-text-muted mb-1">运行时长</div>
                <div>{processStatus.uptime_seconds > 0 ? `${Math.floor(processStatus.uptime_seconds / 60)}分${processStatus.uptime_seconds % 60}秒` : '-'}</div>
              </div>
              <div>
                <div className="text-text-muted mb-1">重启次数</div>
                <div className={processStatus.restart_count > 0 ? 'text-warning font-medium' : ''}>{processStatus.restart_count}</div>
              </div>
            </div>
          </div>
        )}

        {/* Chat list */}
        <div>
          <div className="flex items-center justify-between mb-3">
            <h3 className="text-sm font-semibold">管理群组 ({chats.length})</h3>
            <button
              onClick={() => setShowAddModal(true)}
              className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-accent text-white hover:bg-accent-hover transition-colors"
            >
              <Plus className="w-3.5 h-3.5" />
              添加群组
            </button>
          </div>

          {chats.length === 0 ? (
            <div className="bg-card border border-border rounded-card p-8 text-center">
              <div className="text-4xl mb-3">💬</div>
              <p className="text-sm font-medium text-text-secondary mb-1">尚未发现群组</p>
              <p className="text-xs text-text-muted mb-4 max-w-md mx-auto">
                将机器人添加到 Telegram 群组后，群组将自动出现在此列表中。
                也可以手动输入群组 Chat ID 来添加。
              </p>
              <button
                onClick={() => setShowAddModal(true)}
                className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover"
              >
                手动添加群组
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
                      {chat.type === 'supergroup' ? '超级群组' : chat.type === 'group' ? '群组' : chat.type}
                    </span>
                  </div>
                  <div className="flex items-center justify-between">
                    <span className="text-xs text-text-muted">{chat.member_count} 成员</span>
                    <div className="flex items-center gap-3">
                      <Link
                        href={`/skills/config/${botId}/${chat.id}`}
                        className="flex items-center gap-1 text-xs text-accent hover:underline"
                      >
                        <Settings className="w-3 h-3" />
                        配置技能
                      </Link>
                      <Link
                        href={`/commands/${botId}/${chat.id}`}
                        className="flex items-center gap-1 text-xs text-accent hover:underline"
                      >
                        <Terminal className="w-3 h-3" />
                        命令管理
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
        <div className="fixed inset-0 bg-black/30 flex items-center justify-center z-50">
          <div className="bg-card border border-border rounded-card shadow-lg p-6 w-full max-w-md">
            <div className="flex items-center justify-between mb-4">
              <h3 className="text-lg font-bold">手动添加群组</h3>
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
                <label className="block text-sm font-medium mb-1.5">群组 Chat ID</label>
                <input
                  type="text"
                  value={chatIdInput}
                  onChange={(e) => setChatIdInput(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                  placeholder="例如: -1001234567890"
                />
                <p className="text-[11px] text-text-muted mt-1.5">
                  在 Telegram 群组中发送消息后，Bot 会自动发现群组。也可以手动输入 Chat ID。
                  超级群组 ID 以 <code className="bg-tertiary px-1 rounded">-100</code> 开头。
                </p>
              </div>
              <div className="flex gap-3">
                <button
                  onClick={handleAddChat}
                  disabled={!chatIdInput || addingChat}
                  className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50"
                >
                  {addingChat ? '添加中...' : '添加'}
                </button>
                <button
                  onClick={() => { setShowAddModal(false); setChatIdInput(''); setAddError(''); }}
                  className="px-4 py-2 rounded-lg text-sm font-medium bg-tertiary text-text-secondary"
                >
                  取消
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </AppShell>
  );
}
