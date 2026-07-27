import Link from 'next/link';
import {
  Activity,
  ArrowRight,
  Bot,
  CheckCircle2,
  Gauge,
  Layers3,
  LockKeyhole,
  MessageSquareText,
  PlugZap,
  Settings2,
  ShieldCheck,
  Sparkles,
  Users2,
  Workflow,
} from 'lucide-react';

const highlights = [
  { label: '多 Bot 统一管理', value: '不限场景', icon: Bot },
  { label: '消息策略自动执行', value: '实时生效', icon: Workflow },
  { label: '会员与技能分层', value: '商业化闭环', icon: Layers3 },
];

const features = [
  {
    title: '多用户多机器人控制台',
    description: '每个用户可独立接入自己的 Telegram Bot，后台统一查看机器人、所有者、进程、PID、创建时间与运行状态。',
    icon: Users2,
  },
  {
    title: '技能插件化运营',
    description: '关键词、欢迎语、群管、自动回复等能力可按会员等级开放，并支持后台启用、停用和分级配置。',
    icon: PlugZap,
  },
  {
    title: '群消息治理自动化',
    description: '正常消息、拦截动作、群组统计和处理趋势统一采集，帮助运营团队判断机器人实际价值。',
    icon: MessageSquareText,
  },
  {
    title: 'Webhook 与轮询可切换',
    description: '系统管理后台可独立维护 Webhook 模式、域名、端口与状态，适配不同部署环境。',
    icon: Settings2,
  },
  {
    title: '商业会员方案',
    description: '套餐价格、机器人数量、群组额度、技能权益和用量展示同步到运营端，减少人工对账。',
    icon: Sparkles,
  },
  {
    title: '安全与审计基础',
    description: '登录限流、注册控制、API Key、审计日志、加密存储和迁移版本表，为正式运营打底。',
    icon: ShieldCheck,
  },
];

const metrics = [
  { label: '消息趋势', value: '14 天', note: '正常 / 拦截双维度' },
  { label: '机器人状态', value: '实时', note: '进程、PID、在线状态' },
  { label: '会员权益', value: '同步', note: '套餐、用量、技能权限' },
  { label: '后台健康', value: '可视', note: '服务、数据库、缓存状态' },
];

const plans = [
  {
    name: '试用版',
    price: '免费体验',
    description: '适合验证单个机器人和基础群管理流程。',
    items: ['基础机器人接入', '核心技能试用', '基础用量统计'],
  },
  {
    name: '白银版',
    price: '团队运营',
    description: '适合小团队同时管理多个群组和机器人。',
    items: ['多 Bot 管理', '群组策略配置', '会员用量看板'],
  },
  {
    name: '黄金版',
    price: '规模化商业',
    description: '适合代理、社群矩阵和商业化机器人服务。',
    items: ['高级技能开放', 'API Key 能力', '审计与健康监控'],
  },
];

export default function HomePage() {
  return (
    <main className="min-h-screen bg-[#F8FAFC] text-[#0F172A]">
      <header className="sticky top-0 z-30 border-b border-slate-200 bg-white/92 backdrop-blur">
        <div className="mx-auto flex h-16 max-w-7xl items-center justify-between px-5 sm:px-6 lg:px-8">
          <Link href="/" className="flex items-center gap-3" aria-label="TelegramBotHub 首页">
            <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-[#229ED9] text-white shadow-sm">
              <Bot className="h-5 w-5" />
            </span>
            <span>
              <span className="block text-sm font-bold leading-4">TelegramBotHub</span>
              <span className="block text-[11px] text-slate-500">多 Bot 商业运营平台</span>
            </span>
          </Link>

          <nav className="hidden items-center gap-7 text-sm text-slate-600 md:flex">
            <a href="#features" className="hover:text-[#2563EB]">功能</a>
            <a href="#operations" className="hover:text-[#2563EB]">运营</a>
            <a href="#plans" className="hover:text-[#2563EB]">会员</a>
            <a href="#security" className="hover:text-[#2563EB]">安全</a>
          </nav>

          <Link
            href="/login"
            className="inline-flex h-10 items-center gap-2 rounded-lg bg-[#2563EB] px-4 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]"
          >
            登录控制台
            <ArrowRight className="h-4 w-4" />
          </Link>
        </div>
      </header>

      <section className="border-b border-slate-200 bg-white">
        <div className="mx-auto grid max-w-7xl gap-10 px-5 py-14 sm:px-6 lg:grid-cols-[1.02fr_0.98fr] lg:px-8 lg:py-20">
          <div className="flex flex-col justify-center">
            <div className="mb-5 inline-flex w-fit items-center gap-2 rounded-full border border-blue-100 bg-blue-50 px-3 py-1 text-xs font-semibold text-[#2563EB]">
              <Activity className="h-3.5 w-3.5" />
              面向 Telegram 社群运营的商业化系统
            </div>
            <h1 className="max-w-3xl text-4xl font-bold leading-tight tracking-normal text-slate-950 sm:text-5xl">
              用一个后台管理所有 Telegram Bot、技能、会员和运营数据
            </h1>
            <p className="mt-5 max-w-2xl text-base leading-8 text-slate-600">
              TelegramBotHub 将机器人接入、群消息治理、技能权限、会员套餐、Webhook 配置和运行健康监控集中到统一控制台，适合社群矩阵、代理运营和付费机器人服务。
            </p>

            <div className="mt-8 flex flex-col gap-3 sm:flex-row">
              <Link
                href="/login"
                className="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-[#2563EB] px-5 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]"
              >
                进入管理后台
                <ArrowRight className="h-4 w-4" />
              </Link>
              <a
                href="#features"
                className="inline-flex h-11 items-center justify-center rounded-lg border border-slate-300 bg-white px-5 text-sm font-semibold text-slate-700 transition hover:border-slate-400 hover:bg-slate-50"
              >
                查看系统能力
              </a>
            </div>

            <div className="mt-10 grid gap-3 sm:grid-cols-3">
              {highlights.map((item) => (
                <div key={item.label} className="rounded-lg border border-slate-200 bg-slate-50 p-4">
                  <item.icon className="mb-3 h-5 w-5 text-[#2563EB]" />
                  <div className="text-lg font-bold text-slate-950">{item.value}</div>
                  <div className="mt-1 text-xs text-slate-500">{item.label}</div>
                </div>
              ))}
            </div>
          </div>

          <div className="relative">
            <div className="rounded-lg border border-slate-200 bg-[#F8FAFC] p-4 shadow-xl shadow-slate-200/70">
              <div className="mb-4 flex items-center justify-between rounded-lg border border-slate-200 bg-white px-4 py-3">
                <div>
                  <div className="text-sm font-semibold">运营工作台</div>
                  <div className="mt-0.5 text-xs text-slate-500">实时掌握 Bot 与群组运行</div>
                </div>
                <div className="inline-flex items-center gap-2 rounded-full bg-emerald-50 px-3 py-1 text-xs font-semibold text-emerald-700">
                  <span className="h-2 w-2 rounded-full bg-emerald-500" />
                  正常运行
                </div>
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                {metrics.map((metric) => (
                  <div key={metric.label} className="rounded-lg border border-slate-200 bg-white p-4">
                    <div className="text-xs text-slate-500">{metric.label}</div>
                    <div className="mt-2 text-2xl font-bold text-slate-950">{metric.value}</div>
                    <div className="mt-1 text-xs text-slate-500">{metric.note}</div>
                  </div>
                ))}
              </div>

              <div className="mt-3 rounded-lg border border-slate-200 bg-white p-4">
                <div className="mb-4 flex items-center justify-between">
                  <div>
                    <div className="text-sm font-semibold">Bot 总览</div>
                    <div className="mt-0.5 text-xs text-slate-500">名称、用户名、进程和所有者统一展示</div>
                  </div>
                  <Gauge className="h-5 w-5 text-[#8B5CF6]" />
                </div>
                {[
                  ['群管助手 Pro', '@group_guard_bot', '运行中', 'pid 24816'],
                  ['会员客服 Bot', '@member_service_bot', '运行中', 'pid 25102'],
                  ['内容审核 Bot', '@content_audit_bot', '待启用', '-'],
                ].map(([name, username, status, pid]) => (
                  <div key={username} className="flex items-center justify-between border-t border-slate-100 py-3 first:border-t-0">
                    <div className="min-w-0">
                      <div className="truncate text-sm font-semibold text-slate-900">{name}</div>
                      <div className="truncate text-xs text-slate-500">{username}</div>
                    </div>
                    <div className="text-right">
                      <div className="text-xs font-semibold text-slate-700">{status}</div>
                      <div className="mt-0.5 text-[11px] text-slate-400">{pid}</div>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>
      </section>

      <section id="features" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <div className="text-sm font-semibold text-[#2563EB]">核心能力</div>
          <h2 className="mt-3 text-3xl font-bold text-slate-950">从机器人接入到商业化运营的一体化闭环</h2>
        </div>
        <div className="mt-8 grid gap-4 md:grid-cols-2 lg:grid-cols-3">
          {features.map((feature) => (
            <div key={feature.title} className="rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
              <div className="mb-4 flex h-10 w-10 items-center justify-center rounded-lg bg-blue-50 text-[#2563EB]">
                <feature.icon className="h-5 w-5" />
              </div>
              <h3 className="text-base font-bold text-slate-950">{feature.title}</h3>
              <p className="mt-2 text-sm leading-6 text-slate-600">{feature.description}</p>
            </div>
          ))}
        </div>
      </section>

      <section id="operations" className="border-y border-slate-200 bg-white">
        <div className="mx-auto grid max-w-7xl gap-8 px-5 py-14 sm:px-6 lg:grid-cols-[0.9fr_1.1fr] lg:px-8">
          <div>
            <div className="text-sm font-semibold text-[#2563EB]">运营优势</div>
            <h2 className="mt-3 text-3xl font-bold text-slate-950">后台不是展示页，而是每天可用的运营工具</h2>
            <p className="mt-4 text-sm leading-7 text-slate-600">
              系统围绕 Telegram Bot 的实际运营流程设计：添加机器人、配置技能、绑定群组、查看消息趋势、调整会员权益、检查服务健康，减少在服务器和聊天窗口之间来回排查。
            </p>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            {[
              'Bot 名称与 Telegram 用户名一致展示',
              '进程状态、后台 PID 和所有者可追踪',
              '会员等级向上兼容技能权限',
              'Webhook 独立子模块配置',
              '登录限流和注册开关降低滥用风险',
              '数据库迁移版本表便于持续迭代',
            ].map((item) => (
              <div key={item} className="flex gap-3 rounded-lg border border-slate-200 bg-slate-50 p-4 text-sm text-slate-700">
                <CheckCircle2 className="mt-0.5 h-4 w-4 flex-shrink-0 text-emerald-600" />
                <span>{item}</span>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section id="plans" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="flex flex-col justify-between gap-4 md:flex-row md:items-end">
          <div>
            <div className="text-sm font-semibold text-[#2563EB]">商业化方案</div>
            <h2 className="mt-3 text-3xl font-bold text-slate-950">会员、权益、用量和技能开放统一配置</h2>
          </div>
          <Link href="/login" className="inline-flex h-10 w-fit items-center gap-2 rounded-lg border border-slate-300 bg-white px-4 text-sm font-semibold text-slate-700 hover:bg-slate-50">
            登录后配置套餐
            <ArrowRight className="h-4 w-4" />
          </Link>
        </div>
        <div className="mt-8 grid gap-4 lg:grid-cols-3">
          {plans.map((plan) => (
            <div key={plan.name} className="rounded-lg border border-slate-200 bg-white p-6 shadow-sm">
              <div className="text-sm font-semibold text-[#2563EB]">{plan.name}</div>
              <div className="mt-3 text-2xl font-bold text-slate-950">{plan.price}</div>
              <p className="mt-2 text-sm leading-6 text-slate-600">{plan.description}</p>
              <div className="mt-5 space-y-3">
                {plan.items.map((item) => (
                  <div key={item} className="flex items-center gap-2 text-sm text-slate-700">
                    <CheckCircle2 className="h-4 w-4 text-emerald-600" />
                    {item}
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </section>

      <section id="security" className="border-t border-slate-200 bg-slate-950 text-white">
        <div className="mx-auto grid max-w-7xl gap-8 px-5 py-14 sm:px-6 lg:grid-cols-[1fr_1fr] lg:px-8">
          <div>
            <div className="text-sm font-semibold text-blue-300">安全与部署</div>
            <h2 className="mt-3 text-3xl font-bold">为长期运营保留必要的安全边界</h2>
            <p className="mt-4 text-sm leading-7 text-slate-300">
              从注册入口、登录频控、敏感配置、支付回调、Bot Token 存储到审计日志，系统已具备面向商业运营继续扩展的基础结构。
            </p>
          </div>
          <div className="grid gap-3">
            {[
              { icon: LockKeyhole, text: '账号认证使用 Cookie，会话管理更适合后台系统' },
              { icon: ShieldCheck, text: 'Bot Token 加密存储，运行进程通过受控环境变量读取' },
              { icon: Activity, text: '健康页集中展示服务、数据库、缓存和机器人运行状态' },
            ].map((item) => (
              <div key={item.text} className="flex items-center gap-4 rounded-lg border border-white/10 bg-white/5 p-4 text-sm text-slate-200">
                <div className="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-lg bg-white/10 text-blue-200">
                  <item.icon className="h-5 w-5" />
                </div>
                <span>{item.text}</span>
              </div>
            ))}
          </div>
        </div>
      </section>

      <footer className="border-t border-slate-200 bg-white">
        <div className="mx-auto flex max-w-7xl flex-col gap-4 px-5 py-8 text-sm text-slate-500 sm:px-6 md:flex-row md:items-center md:justify-between lg:px-8">
          <span>TelegramBotHub · 多用户多 Telegram Bot 管理平台</span>
          <Link href="/login" className="font-semibold text-[#2563EB] hover:text-[#1D4ED8]">
            登录控制台
          </Link>
        </div>
      </footer>
    </main>
  );
}
