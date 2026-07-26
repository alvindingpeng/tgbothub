'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import AppShell from '@/components/layout/AppShell';
import { listBots, createBot, deleteBot, toggleBotStatus } from '@/lib/api';
import { formatNumber } from '@/lib/utils';
import type { BotWithStats } from '@/lib/types';
import { Plus, Trash2, Power, PowerOff, ExternalLink } from 'lucide-react';

export default function BotsPage() {
  const router = useRouter();
  const [bots, setBots] = useState<BotWithStats[]>([]);
  const [showModal, setShowModal] = useState(false);
  const [token, setToken] = useState('');
  const [botName, setBotName] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    listBots()
      .then(setBots)
      .catch(() => {
        setError('加载机器人列表失败');
        setBots([]);
      })
      .finally(() => setLoading(false));
  }, []);

  const handleCreate = async () => {
    setError('');
    setCreating(true);
    try {
      const newBot = await createBot({ token });
      setBots((prev) => [...prev, newBot]);
      setShowModal(false);
      setToken('');
      setBotName('');
    } catch (err: unknown) {
      const axiosErr = err as { response?: { data?: { error?: string } }; message?: string; code?: string };
      let msg = '';
      if (axiosErr?.response?.data?.error) {
        msg = axiosErr.response.data.error;
      } else if (axiosErr?.code === 'ECONNABORTED') {
        msg = '请求超时，请检查网络连接';
      } else if (axiosErr?.message) {
        msg = '网络错误: ' + axiosErr.message;
      } else {
        msg = '创建失败，请检查 Token 是否正确';
      }
      setError(msg);
    } finally {
      setCreating(false);
    }
  };

  const handleDelete = async (id: string) => {
    try {
      await deleteBot(id);
      setBots((prev) => prev.filter((b) => b.id !== id));
    } catch {
      /* ignore */
    }
  };

  const handleToggle = async (id: string, current: string) => {
    const newStatus = current === 'active' ? 'paused' : 'active';
    try {
      await toggleBotStatus(id);
      setBots((prev) => prev.map((b) => (b.id === id ? { ...b, status: newStatus as BotWithStats['status'] } : b)));
    } catch {
      /* ignore */
    }
  };

  return (
    <AppShell title="机器人管理" subtitle="管理你的 Telegram 机器人" onAddBot={() => setShowModal(true)}>
      {loading ? (
        <div className="text-sm text-text-muted">加载中...</div>
      ) : error && bots.length === 0 ? (
        <div className="bg-card border border-border rounded-card p-8 text-center">
          <p className="text-sm text-text-secondary mb-4">{error}</p>
          <button
            onClick={() => setShowModal(true)}
            className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover"
          >
            添加第一个机器人
          </button>
        </div>
      ) : (
        <div className="bg-card border border-border rounded-card shadow-sm overflow-hidden">
          <table className="w-full">
            <thead>
              <tr className="border-b border-border bg-tertiary">
                <th className="px-5 py-3 text-left text-xs font-semibold text-text-secondary">名称</th>
                <th className="px-5 py-3 text-left text-xs font-semibold text-text-secondary">状态</th>
                <th className="px-5 py-3 text-left text-xs font-semibold text-text-secondary">群组数</th>
                <th className="px-5 py-3 text-left text-xs font-semibold text-text-secondary">消息量</th>
                <th className="px-5 py-3 text-right text-xs font-semibold text-text-secondary">操作</th>
              </tr>
            </thead>
            <tbody>
              {bots.map((bot) => (
                <tr
                  key={bot.id}
                  className="border-b border-border hover:bg-tertiary/50 transition-colors cursor-pointer"
                  onClick={() => router.push(`/bots/${bot.id}`)}
                >
                  <td className="px-5 py-4">
                    <div className="flex items-center gap-3">
                      <div className="w-8 h-8 rounded-lg flex items-center justify-center text-xs font-bold bg-accent text-white">
                        {bot.first_name[0]}
                      </div>
                      <div>
                        <div className="text-sm font-medium hover:text-accent transition-colors">{bot.first_name}</div>
                        <div className="text-[11px] text-text-muted">@{bot.username}</div>
                      </div>
                    </div>
                  </td>
                  <td className="px-5 py-4">
                    <span
                      className={`text-xs px-2.5 py-1 rounded-full font-medium ${
                        bot.status === 'active'
                          ? 'bg-success/10 text-success'
                          : 'bg-warning/10 text-warning'
                      }`}
                    >
                      {bot.status === 'active' ? '运行中' : '已暂停'}
                    </span>
                  </td>
                  <td className="px-5 py-4 text-sm text-text-secondary">{bot.chat_count}</td>
                  <td className="px-5 py-4 text-sm text-text-secondary">{formatNumber(bot.msg_count)}</td>
                  <td className="px-5 py-4 text-right">
                    <div className="flex items-center gap-2 justify-end">
                      <button
                        onClick={(e) => {
                          e.stopPropagation();
                          router.push(`/bots/${bot.id}`);
                        }}
                        className="p-1.5 rounded-md hover:bg-tertiary transition-colors text-text-secondary hover:text-accent"
                        title="查看详情"
                      >
                        <ExternalLink className="w-4 h-4" />
                      </button>
                      <button
                        onClick={(e) => {
                          e.stopPropagation();
                          handleToggle(bot.id, bot.status);
                        }}
                        className="p-1.5 rounded-md hover:bg-tertiary transition-colors text-text-secondary hover:text-accent"
                        title={bot.status === 'active' ? '暂停' : '启动'}
                      >
                        {bot.status === 'active' ? <PowerOff className="w-4 h-4" /> : <Power className="w-4 h-4" />}
                      </button>
                      <button
                        onClick={(e) => {
                          e.stopPropagation();
                          handleDelete(bot.id);
                        }}
                        className="p-1.5 rounded-md hover:bg-tertiary transition-colors text-text-secondary hover:text-danger"
                        title="删除"
                      >
                        <Trash2 className="w-4 h-4" />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {/* Modal */}
      {showModal && (
        <div className="fixed inset-0 bg-black/30 flex items-center justify-center z-50">
          <div className="bg-card border border-border rounded-card shadow-lg p-6 w-full max-w-md">
            <h3 className="text-lg font-bold mb-4">添加机器人</h3>
            {error && <div className="mb-4 p-3 rounded-lg bg-danger/10 text-danger text-sm">{error}</div>}
            <div className="space-y-4">
              <div>
                <label className="block text-sm font-medium mb-1.5">Bot Token</label>
                <input
                  type="text"
                  value={token}
                  onChange={(e) => setToken(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                  placeholder="从 @BotFather 获取的 Token"
                />
              </div>
              <div>
                <label className="block text-sm font-medium mb-1.5">名称（可选）</label>
                <input
                  type="text"
                  value={botName}
                  onChange={(e) => setBotName(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                  placeholder="机器人的显示名称"
                />
              </div>
              <div className="flex gap-3">
                <button
                  onClick={handleCreate}
                  disabled={!token || creating}
                  className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50"
                >
                  {creating ? '创建中...' : '创建'}
                </button>
                <button
                  onClick={() => { setShowModal(false); setToken(''); setBotName(''); setError(''); }}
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
