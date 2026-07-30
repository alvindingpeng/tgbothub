'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import AppShell from '@/components/layout/AppShell';
import { me, changePassword, updateProfile, getUsage } from '@/lib/api';
import type { User, ProfileUsage } from '@/lib/types';
import { Key, User as UserIcon, BarChart3, Crown, Save, ArrowUp } from 'lucide-react';
import { cn } from '@/lib/utils';

const planLabels: Record<string, string> = { free: '免费版', pro: '专业版', enterprise: '企业版' };
const planColors: Record<string, string> = { free: 'bg-text-secondary/10 text-text-secondary', pro: 'bg-accent/10 text-accent', enterprise: 'bg-warning/10 text-warning' };

export default function ProfilePage() {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [usage, setUsage] = useState<ProfileUsage | null>(null);
  const [loading, setLoading] = useState(true);

  // Password form
  const [oldPwd, setOldPwd] = useState('');
  const [newPwd, setNewPwd] = useState('');
  const [pwdMsg, setPwdMsg] = useState('');
  const [changingPwd, setChangingPwd] = useState(false);

  // Profile form
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [profileMsg, setProfileMsg] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    Promise.all([me(), getUsage()])
      .then(([u, ug]) => {
        setUser(u);
        setName(u.name);
        setEmail(u.email);
        setUsage(ug);
      })
      .catch(() => router.push('/login'))
      .finally(() => setLoading(false));
  }, [router]);

  const handleChangePassword = async () => {
    if (!oldPwd || !newPwd) { setPwdMsg('请填写完整'); return; }
    setChangingPwd(true);
    try {
      await changePassword(oldPwd, newPwd);
      setPwdMsg('✅ 密码已修改');
      setOldPwd('');
      setNewPwd('');
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string } } };
      setPwdMsg('❌ ' + (e?.response?.data?.error || '修改失败'));
    }
    setChangingPwd(false);
  };

  const handleUpdateProfile = async () => {
    setSaving(true);
    try {
      const data: { name?: string; email?: string } = {};
      if (name !== user?.name) data.name = name;
      if (email !== user?.email) data.email = email;
      if (Object.keys(data).length === 0) { setProfileMsg('没有需要修改的项'); setSaving(false); return; }
      const updated = await updateProfile(data);
      setUser(updated);
      setProfileMsg('✅ 资料已更新');
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string } } };
      setProfileMsg('❌ ' + (e?.response?.data?.error || '修改失败'));
    }
    setSaving(false);
  };

  if (loading) return <AppShell title="用户中心"><div className="text-sm text-text-muted">加载中...</div></AppShell>;

  return (
    <AppShell title="用户中心" subtitle="管理你的账户信息">
      <div className="max-w-2xl space-y-6">

        {/* User Info Card */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center gap-4">
            <div className="w-12 h-12 rounded-lg flex items-center justify-center text-lg font-bold bg-accent text-white">
              {user?.name?.[0] || '?'}
            </div>
            <div className="flex-1">
              <h2 className="text-lg font-bold">{user?.name}</h2>
              <p className="text-sm text-text-secondary">{user?.email}</p>
            </div>
            <div className="text-right">
              <span className={cn('text-xs px-2.5 py-1 rounded-full font-medium', planColors[user?.plan || 'free'])}>
                {planLabels[user?.plan || 'free']}
              </span>
              <div className="text-xs text-text-muted mt-1">
                {user?.role === 'admin' ? '管理员' : '普通用户'}
              </div>
              {user?.plan !== 'free' && usage?.plan_expires_at && (
                <div className={cn('text-xs mt-1',
                  new Date(usage.plan_expires_at).getTime() - Date.now() < 7 * 86400000 ? 'text-danger font-semibold' : 'text-text-muted')}>
                  {new Date(usage.plan_expires_at).toLocaleDateString('zh-CN')} 到期
                </div>
              )}
              {user?.plan !== 'free' && !usage?.plan_expires_at && (
                <div className="text-xs text-text-muted mt-1">长期有效</div>
              )}
            </div>
          </div>
        </div>

        {/* Usage Card */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center gap-2 mb-3">
            <BarChart3 className="w-4 h-4 text-text-secondary" />
            <h3 className="text-sm font-semibold">使用情况</h3>
          </div>
          {usage && (
            <div className="space-y-4">
              <div className="grid grid-cols-3 gap-4 text-sm">
                <div>
                  <div className="text-text-muted text-xs mb-1">Bot 数量</div>
                  <div className="font-semibold">{usage.current_bots} / {usage.max_bots === '-1' ? '∞' : usage.max_bots}</div>
                  {usage.max_bots !== '-1' && (
                    <div className="mt-1.5 h-1.5 rounded-full bg-tertiary overflow-hidden">
                      <div className="h-full rounded-full bg-accent transition-all" style={{ width: `${Math.min(100, (usage.current_bots / Number(usage.max_bots)) * 100)}%` }} />
                    </div>
                  )}
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">群组数量</div>
                  <div className="font-semibold">{usage.current_chats} / {usage.max_chats === '-1' ? '∞' : usage.max_chats}</div>
                  {usage.max_chats !== '-1' && (
                    <div className="mt-1.5 h-1.5 rounded-full bg-tertiary overflow-hidden">
                      <div className="h-full rounded-full bg-accent transition-all" style={{ width: `${Math.min(100, (usage.current_chats / Number(usage.max_chats)) * 100)}%` }} />
                    </div>
                  )}
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">消息总量</div>
                  <div className="font-semibold">{usage.total_messages}</div>
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">今日 API 调用</div>
                  <div className="font-semibold">{usage.today_api_calls || 0}</div>
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">本月 API 调用</div>
                  <div className="font-semibold">{usage.month_api_calls || 0}</div>
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">定时消息任务</div>
                  <div className="font-semibold">
                    {usage.current_scheduled || 0} / {(usage.max_scheduled_messages === '-1') ? '∞' : (usage.max_scheduled_messages ?? '0')}
                  </div>
                  {usage.max_scheduled_messages && usage.max_scheduled_messages !== '-1' && Number(usage.max_scheduled_messages) > 0 && (
                    <div className="mt-1.5 h-1.5 rounded-full bg-tertiary overflow-hidden">
                      <div className="h-full rounded-full bg-accent transition-all" style={{ width: `${Math.min(100, ((usage.current_scheduled || 0) / Number(usage.max_scheduled_messages)) * 100)}%` }} />
                    </div>
                  )}
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">今日定时发送</div>
                  <div className="font-semibold">
                    {usage.today_scheduled_sends || 0} / {(usage.max_daily_scheduled_sends === '-1') ? '∞' : (usage.max_daily_scheduled_sends ?? '0')}
                  </div>
                </div>
                <div>
                  <div className="text-text-muted text-xs mb-1">AI 助手权益</div>
                  <div className="font-semibold">{!usage.ai_assistant || usage.ai_assistant === 'none' ? '不含' : usage.ai_assistant}</div>
                </div>
              </div>
              {user?.plan === 'free' && (
                <div className="flex items-center justify-between p-3 rounded-lg bg-accent/5">
                  <div className="text-xs text-accent">💡 试用版有 Bot 和群组数量限制</div>
                  <a href="/upgrade" className="flex items-center gap-1 text-xs font-semibold text-white bg-accent px-3 py-1.5 rounded-lg hover:bg-accent-hover transition-colors">
                    <ArrowUp className="w-3 h-3" /> 升级方案
                  </a>
                </div>
              )}
            </div>
          )}
        </div>

        {/* Edit Profile */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center gap-2 mb-3">
            <UserIcon className="w-4 h-4 text-text-secondary" />
            <h3 className="text-sm font-semibold">个人资料</h3>
          </div>
          {profileMsg && (
            <div className={cn('mb-3 p-2 rounded text-xs', profileMsg.startsWith('✅') ? 'bg-success/10 text-success' : 'bg-danger/10 text-danger')}>
              {profileMsg}
            </div>
          )}
          <div className="space-y-3">
            <div>
              <label className="block text-xs font-medium mb-1">名称</label>
              <input value={name} onChange={e => setName(e.target.value)}
                className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent" />
            </div>
            <div>
              <label className="block text-xs font-medium mb-1">邮箱</label>
              <input value={email} onChange={e => setEmail(e.target.value)}
                className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent" />
            </div>
            <button onClick={handleUpdateProfile} disabled={saving}
              className="flex items-center gap-1.5 px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50">
              <Save className="w-4 h-4" />{saving ? '保存中...' : '保存修改'}
            </button>
          </div>
        </div>

        {/* Change Password */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center gap-2 mb-3">
            <Key className="w-4 h-4 text-text-secondary" />
            <h3 className="text-sm font-semibold">修改密码</h3>
          </div>
          {pwdMsg && (
            <div className={cn('mb-3 p-2 rounded text-xs', pwdMsg.startsWith('✅') ? 'bg-success/10 text-success' : 'bg-danger/10 text-danger')}>
              {pwdMsg}
            </div>
          )}
          <div className="space-y-3">
            <input type="password" value={oldPwd} onChange={e => setOldPwd(e.target.value)} placeholder="当前密码"
              className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent" />
            <input type="password" value={newPwd} onChange={e => setNewPwd(e.target.value)} placeholder="新密码"
              className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent" />
            <button onClick={handleChangePassword} disabled={changingPwd}
              className="flex items-center gap-1.5 px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50">
              <Key className="w-4 h-4" />{changingPwd ? '修改中...' : '修改密码'}
            </button>
          </div>
        </div>

      </div>
    </AppShell>
  );
}
