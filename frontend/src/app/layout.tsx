import type { Metadata } from 'next';
import './globals.css';

export const metadata: Metadata = {
  title: 'TelegramBotHub - 控制台',
  description: 'TelegramBotHub 管理控制台',
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="zh-CN">
      <body style={{ fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, "Noto Sans", "PingFang SC", "Microsoft YaHei", sans-serif' }}>{children}</body>
    </html>
  );
}
