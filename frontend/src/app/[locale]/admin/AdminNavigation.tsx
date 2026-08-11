import { Activity, Bell, Bot, CreditCard, Crown, History, MessageSquare, Package, Server, Settings, Shield, ShoppingCart, Users } from 'lucide-react';
import { cn } from '@/lib/utils';

export type AdminTab = 'overview' | 'health' | 'users' | 'bots' | 'settings' | 'webhook' | 'plans' | 'payment' | 'orders' | 'skills' | 'audit' | 'nodes' | 'monitor' | 'marketplace';

const tabs = [
  ['overview', MessageSquare], ['health', Activity], ['users', Users], ['bots', Bot],
  ['plans', Crown], ['orders', ShoppingCart], ['payment', CreditCard], ['settings', Settings],
  ['webhook', Activity], ['skills', Shield], ['nodes', Server], ['monitor', Bell],
  ['audit', History], ['marketplace', Package],
] as const;

export default function AdminNavigation({ tab, onChange, label }: { tab: AdminTab; onChange: (tab: AdminTab) => void; label: (key: string) => string }) {
  return <div className="flex gap-2 overflow-x-auto pb-1" aria-label="Admin sections">{tabs.map(([key, Icon]) => (
    <button key={key} type="button" onClick={() => onChange(key)} aria-current={tab === key ? 'page' : undefined}
      className={cn('flex shrink-0 items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition-colors', tab === key ? 'bg-accent text-white' : 'bg-tertiary text-text-secondary hover:bg-hover')}>
      <Icon className="h-3.5 w-3.5" />{key === 'marketplace' ? 'Plugin review' : label(`tabs.${key}`)}
    </button>
  ))}</div>;
}
