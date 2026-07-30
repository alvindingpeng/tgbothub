'use client';

import { useState } from 'react';
import Link from 'next/link';
import {
  ChevronDown,
  Search,
  CheckCircle2,
  Blocks,
  ShieldCheck,
  Gift,
  Image as ImageIcon,
  Zap,
  Sparkles,
  ArrowRight,
  Workflow,
  Users2,
} from 'lucide-react';

// ============ 类型 ============
interface SkillDetail {
  name: string;
  example: string;
}
interface Category {
  category: string;
  desc: string;
  scenario: string;
  skills: string[];
  detail: SkillDetail[];
}
interface Combo {
  name: string;
  desc: string;
  skills: string[];
  icon: typeof Blocks;
}

// ============ 数据（与最新技能库对齐） ============
const ICONS: Record<string, typeof Blocks> = {
  群管理: ShieldCheck,
  互动运营: Gift,
  '内容分发': ImageIcon,
  效率工具: Zap,
  'AI 能力': Sparkles,
};

const categories: Category[] = [
  {
    category: '群管理',
    desc: '让群秩序自动运转，无需人工值守。',
    scenario: '广告刷屏、机器人入群、敏感词、水群——交给规则自动处理，管理员只需看报表。',
    skills: ['广告过滤', '入群审核', '敏感词拦截', '自动禁言'],
    detail: [
      { name: '广告过滤', example: '自动化规则：消息含 http → 自动删除' },
      { name: '入群审核', example: '/captcha on（新成员答题通过入群）' },
      { name: '敏感词拦截', example: '规则：含敏感词 → 删除并警告' },
      { name: '自动禁言', example: '/mute @user 600（禁言 10 分钟）' },
    ],
  },
  {
    category: '互动运营',
    desc: '提升活跃与粘性，沉淀社群氛围。',
    scenario: '用签到、抽奖、投票与积分把"潜水党"变成活跃成员，形成正向循环。',
    skills: ['签到打卡', '抽奖', '投票', '积分排行'],
    detail: [
      { name: '签到打卡', example: '/checkin（连续签到领积分）' },
      { name: '抽奖', example: '/lottery（随机抽取幸运成员）' },
      { name: '投票', example: '/poll 本周主题？A/B/C' },
      { name: '积分排行', example: '/rank（查看积分榜单）' },
    ],
  },
  {
    category: '内容分发',
    desc: '图文、视频、附件规律触达成员。',
    scenario: '定时把精选内容推送到群组，支持富媒体与 RSS 自动同步，内容运营更轻松。',
    skills: ['定时推送', '富媒体', 'RSS 订阅', '媒体转存'],
    detail: [
      { name: '定时推送', example: '/sched_send 09:00 今日早报' },
      { name: '富媒体', example: '开启富文本编辑器：文本+图片+视频+附件' },
      { name: 'RSS 订阅', example: '/rss add https://blog/feed' },
      { name: '媒体转存', example: '/save（收藏群内媒体到仓库）' },
    ],
  },
  {
    category: '效率工具',
    desc: '常用查询与提醒，随手可用。',
    scenario: '翻译、汇率、天气、提醒一字命令搞定，海外社群与跨时区协作尤其好用。',
    skills: ['多语言翻译', '实时汇率', '天气', '定时提醒'],
    detail: [
      { name: '多语言翻译', example: '/tr 你好 en:zh' },
      { name: '实时汇率', example: '/rate USD CNY' },
      { name: '天气', example: '/weather 北京' },
      { name: '定时提醒', example: '/remind 30m 周会开始' },
    ],
  },
  {
    category: 'AI 能力',
    desc: '按会员套餐开放，自动应答与生成。',
    scenario: 'AI 助手 7×24 自动答疑、生成文案与摘要，把人力从重复问答中解放出来。',
    skills: ['智能助手', '内容摘要', '自动答疑'],
    detail: [
      { name: '智能助手', example: '/ai 帮我写一段群公告' },
      { name: '内容摘要', example: '/summary（长文提炼要点）' },
      { name: '自动答疑', example: '规则：消息 → AI 自动回复' },
    ],
  },
];

const combos: Combo[] = [
  {
    name: '社群运营包',
    desc: '新手友好，开箱即用的秩序与活跃组合。',
    skills: ['入群审核', '广告过滤', '自动欢迎', '签到打卡', '定时推送'],
    icon: Users2,
  },
  {
    name: '内容分发包',
    desc: '内容创作者规律触达粉丝的最佳搭配。',
    skills: ['定时推送', '富媒体', 'RSS 订阅', '媒体转存'],
    icon: ImageIcon,
  },
  {
    name: '客服助手包',
    desc: '让 AI 接管高频重复问答，提升响应速度。',
    skills: ['智能助手', '自动答疑', '多语言翻译', '实时汇率'],
    icon: Workflow,
  },
];

export default function SkillStoreSection() {
  const [q, setQ] = useState('');
  const [openCat, setOpenCat] = useState<string | null>(null);

  const keyword = q.trim();
  const filtered = categories.filter(
    (c) =>
      !keyword ||
      c.category.includes(keyword) ||
      c.skills.some((s) => s.includes(keyword)) ||
      c.detail.some((d) => d.name.includes(keyword)),
  );

  return (
    <div>
      {/* 搜索 / 筛选 */}
      <div className="mt-6 flex items-center gap-2 rounded-lg border border-slate-200 bg-white px-3 py-2 shadow-sm">
        <Search className="h-4 w-4 text-slate-400" />
        <input
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder="搜索技能名称，如：签到 / 翻译 / 富媒体"
          className="w-full bg-transparent text-sm text-slate-700 outline-none placeholder:text-slate-400"
        />
        {keyword && (
          <button
            onClick={() => setQ('')}
            className="text-xs text-slate-400 hover:text-slate-600"
          >
            清除
          </button>
        )}
      </div>

      {/* 分类卡片（可展开） */}
      <div className="mt-6 grid gap-4 md:grid-cols-2 lg:grid-cols-3">
        {filtered.length === 0 ? (
          <div className="col-span-full rounded-lg border border-dashed border-slate-200 bg-white p-8 text-center text-sm text-slate-400">
            没有匹配「{keyword}」的技能，换个关键词试试。
          </div>
        ) : (
          filtered.map((cat) => {
            const Icon = ICONS[cat.category] || Blocks;
            const isOpen = openCat === cat.category;
            return (
              <div key={cat.category} className="flex flex-col rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
                <button
                  onClick={() => setOpenCat(isOpen ? null : cat.category)}
                  className="flex items-center justify-between text-left"
                >
                  <div className="flex items-center gap-3">
                    <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-blue-50 text-[#2563EB]">
                      <Icon className="h-5 w-5" />
                    </div>
                    <div>
                      <h3 className="text-base font-bold text-slate-950">{cat.category}</h3>
                      <div className="text-xs text-slate-500">点击展开 {cat.skills.length} 个技能</div>
                    </div>
                  </div>
                  <ChevronDown
                    className={`h-5 w-5 text-slate-400 transition-transform ${isOpen ? 'rotate-180' : ''}`}
                  />
                </button>

                <p className="mt-3 text-sm leading-6 text-slate-600">{cat.desc}</p>

                <div className="mt-4 flex flex-wrap gap-2">
                  {cat.skills.map((s) => (
                    <span
                      key={s}
                      className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-slate-50 px-2 py-1 text-xs text-slate-700"
                    >
                      <CheckCircle2 className="h-3 w-3 text-emerald-500" />
                      {s}
                    </span>
                  ))}
                </div>

                {isOpen && (
                  <div className="mt-4 space-y-3 border-t border-slate-100 pt-4">
                    <p className="text-[11px] leading-5 text-slate-500">{cat.scenario}</p>
                    <ul className="space-y-2">
                      {cat.detail.map((d) => (
                        <li key={d.name} className="rounded-md bg-slate-50 px-3 py-2">
                          <div className="text-xs font-semibold text-slate-800">{d.name}</div>
                          <div className="mt-0.5 font-mono text-[11px] text-slate-500">{d.example}</div>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                <div className="mt-4 border-t border-slate-100 pt-3 text-[11px] font-semibold text-[#2563EB]">
                  可自由开关 · 任意组合
                </div>
              </div>
            );
          })
        )}
      </div>

      {/* 推荐组合 */}
      <div className="mt-10">
        <div className="flex items-center gap-2">
          <Blocks className="h-4 w-4 text-[#2563EB]" />
          <h3 className="text-lg font-bold text-slate-950">推荐组合 · 一键套用</h3>
        </div>
        <p className="mt-1 text-sm text-slate-600">
          不知道从哪开始？挑一套预设组合，登录后即可批量启用对应技能。
        </p>
        <div className="mt-5 grid gap-4 md:grid-cols-3">
          {combos.map((combo) => {
            const Icon = combo.icon;
            return (
              <div key={combo.name} className="flex flex-col rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
                <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-lg bg-purple-50 text-[#8B5CF6]">
                  <Icon className="h-5 w-5" />
                </div>
                <h4 className="text-base font-bold text-slate-950">{combo.name}</h4>
                <p className="mt-1 text-sm leading-6 text-slate-600">{combo.desc}</p>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  {combo.skills.map((s) => (
                    <span key={s} className="rounded bg-slate-100 px-2 py-0.5 text-[11px] text-slate-600">
                      {s}
                    </span>
                  ))}
                </div>
                <Link
                  href="/login"
                  className="mt-4 inline-flex h-9 items-center justify-center gap-1.5 rounded-lg bg-[#2563EB] px-4 text-xs font-semibold text-white transition hover:bg-[#1D4ED8]"
                >
                  登录后一键启用
                  <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
