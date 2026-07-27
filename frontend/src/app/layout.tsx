import type { Metadata } from 'next';
import './globals.css';

export const metadata: Metadata = {
  title: 'TelegramBotHub - 多用户 Telegram Bot 商业运营平台',
  description: '统一管理 Telegram Bot、群组技能、会员套餐、Webhook 配置、消息趋势和后台健康状态。',
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="zh-CN">
      <body style={{ fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, "Noto Sans", "PingFang SC", "Microsoft YaHei", sans-serif' }}>
        {children}
      </body>
    </html>
  );
}
