'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import AppShell from '@/components/layout/AppShell';
import { listBots, getBotChats } from '@/lib/api';
import { Users, MessageSquare, Settings, ExternalLink, Bot as BotIcon } from 'lucide-react';
import { cn } from '@/lib/utils';

interface BotInfo {
  id: string;
  first_name: string;
  username: string;
  status: string;
}

interface ChatInfo {
  id: number;
  bot_id: string;
  title: string;
  type: string;
  member_count: number;
  created_at: string;
}

interface GroupItem {
  id: number;
  title: string;
  type: string;
  member_count: number;
  bot_name: string;
  bot_username: string;
  bot_id: string;
}

export default function GroupsPage() {
  const [groups, setGroups] = useState<GroupItem[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    listBots()
      .then(async (bots: BotInfo[]) => {
        const allGroups: GroupItem[] = [];
        for (const bot of bots) {
          try {
            const chats = await getBotChats(bot.id);
            for (const chat of (chats || []) as ChatInfo[]) {
              allGroups.push({
                id: chat.id,
                title: chat.title,
                type: chat.type,
                member_count: chat.member_count || 0,
                bot_name: bot.first_name,
                bot_username: bot.username,
                bot_id: bot.id,
              });
            }
          } catch {}
        }
        setGroups(allGroups);
      })
      .catch(() => {})
      .finally(() => setLoading(false));
  }, []);

  return (
    <AppShell title="群组管理" subtitle={`共 ${groups.length} 个群组`}>
      {loading ? (
        <div className="text-sm text-text-muted">加载中...</div>
      ) : groups.length === 0 ? (
        <div className="bg-card border border-border rounded-card p-8 text-center">
          <MessageSquare className="w-10 h-10 mx-auto text-text-muted mb-3" />
          <div className="text-sm text-text-secondary">暂无群组数据</div>
          <div className="text-xs text-text-muted mt-1">请先在机器人管理中添加 Bot 并加入群组</div>
          <Link href="/bots" className="inline-block mt-3 text-xs text-accent hover:underline">前往 Bot 管理</Link>
        </div>
      ) : (
        <div className="bg-card border border-border rounded-card overflow-hidden">
          <table className="w-full">
            <thead>
              <tr className="border-b border-border bg-tertiary">
                {['群组名称', '类型', '成员数', '所属 Bot', '操作'].map(h => (
                  <th key={h} className="px-4 py-2 text-left text-xs font-semibold text-text-secondary">{h}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {groups.map(g => (
                <tr key={`${g.bot_id}-${g.id}`} className="border-b border-border hover:bg-tertiary/30">
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-2">
                      <MessageSquare className="w-4 h-4 text-text-muted shrink-0" />
                      <div>
                        <div className="text-sm font-medium">{g.title}</div>
                        <div className="text-xs text-text-muted font-mono">{g.id}</div>
                      </div>
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <span className="text-xs px-2 py-0.5 rounded-full bg-tertiary text-text-secondary">
                      {g.type === 'supergroup' ? '超级群组' : g.type === 'group' ? '群组' : g.type}
                    </span>
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-1 text-sm">
                      <Users className="w-3.5 h-3.5 text-text-muted" />
                      {g.member_count}
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-1.5 text-sm">
                      <BotIcon className="w-3.5 h-3.5 text-accent" />
                      <span>{g.bot_name}</span>
                      <span className="text-xs text-text-muted">@{g.bot_username}</span>
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <Link href={`/skills/config/${g.bot_id}/${g.id}`} className="flex items-center gap-1 text-xs text-accent hover:underline">
                      <Settings className="w-3 h-3" /> 配置技能
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </AppShell>
  );
}
