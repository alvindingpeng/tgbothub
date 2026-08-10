import { createNavigation } from 'next-intl/navigation';
import { routing } from './routing';

/**
 * 本地化导航原语 —— 全站禁止直接使用 next/link 与 next/navigation 的 router，
 * 一律从这里导入，保证跳转时自动携带 / 剥离 "CN" 前缀。
 *
 *   import { Link, useRouter, usePathname } from '@/i18n/navigation';
 */
export const { Link, redirect, usePathname, useRouter, getPathname } = createNavigation(routing);
