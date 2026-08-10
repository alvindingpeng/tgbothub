import { redirect } from '@/i18n/navigation';

/**
 * 旧命令管理页 —— 已被 Command Studio 取代。
 *
 * 单一入口决策：`/commands/[botId]/[chatId]` 永久重定向到
 * `/studio/[botId]/[chatId]`。原页面的三块能力去向：
 *   1. 命令权限（admin_only / in_menu）→ Studio「命令」Tab（menu_only 覆盖命令）
 *   2. 多实例定时配置                    → Studio「定时 & 面板」Tab
 *   3. 旧版按钮面板                      → Studio「定时 & 面板」Tab
 *
 * 保留本文件（而非 next.config redirects）是为了让 /CN 前缀由 next-intl 自动处理。
 */
export default async function LegacyCommandsRedirect({
  params,
}: {
  params: Promise<{ locale: string; botId: string; chatId: string }>;
}) {
  const { locale, botId, chatId } = await params;
  redirect({ href: `/studio/${botId}/${chatId}`, locale });
  return null;
}
