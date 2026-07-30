import Link from 'next/link';
import SkillStoreSection from '@/components/SkillStoreSection';
import {
  Activity,
  ArrowRight,
  ArrowUpRight,
  Blocks,
  Bot,
  CalendarCheck,
  CheckCircle2,
  Code2,
  Coins,
  CreditCard,
  Database,
  Gift,
  HeartPulse,
  Image as ImageIcon,
  KeyRound,
  LayoutGrid,
  ListChecks,
  LockKeyhole,
  MessageSquareText,
  MousePointerClick,
  Network,
  Puzzle,
  ShieldCheck,
  Sparkles,
  Terminal,
  Users2,
  Webhook,
  Workflow,
} from 'lucide-react';

const highlights = [
  { label: '技能商店', value: '27 模块 / 自由组合', icon: Blocks },
  { label: '多 Bot 统管', value: '一套后台', icon: Users2 },
  { label: '开放 API + Webhook', value: '打通企业系统', icon: Network },
];

const valueProps = [
  {
    title: '集中运营，告别散兵游勇',
    description: '多个 Bot、多个群组统一在一个控制台；权限、配置、数据、计费全部集中，运营者不再在十几个聊天窗口间来回切换。',
    icon: LayoutGrid,
  },
  {
    title: '可视化配置，零代码上手',
    description: '技能开关、命令面板、定时任务、自动化规则全部表单化。会填表就会用，运营团队当天即可投产。',
    icon: MousePointerClick,
  },
  {
    title: '可插拔技能 + 规则引擎',
    description: '群管、互动、内容、信息、AI 五大类技能自由组合；用「触发—条件—动作」编排无代码自动化，替代重复人工操作。',
    icon: Puzzle,
  },
  {
    title: '内置会员变现',
    description: '免费 / 专业 / 企业三档套餐、配额与用量计量开箱即用，支持付费升级与订单管理，直接把流量转化为收入。',
    icon: Coins,
  },
  {
    title: '数据安全与私有化',
    description: '机器人令牌 AES-256 加密存储、多租户隔离、审计日志；支持私有化部署，数据完全自持。',
    icon: Database,
  },
  {
    title: '高可用与水平扩展',
    description: '每个机器人独立进程、心跳监控、异常自动重启；调度器多实例部署由分布式锁协调，定时任务永远只触发一次。',
    icon: HeartPulse,
  },
  {
    title: '开放集成，不做数据孤岛',
    description: '开放 API + API Key 按 scope 授权，机器人、群组、规则、消息发送都能被你的 CRM、工单、BI 系统直接调用。',
    icon: Network,
  },
];

const featureHighlightCards = [
  {
    title: '命令与多实例：把功能用「表单」管起来',
    points: [
      '可视化命令面板：每个命令自带参数 Schema，前端自动渲染表单，告别记忆命令语法。',
      '多实例能力：如「定时消息」可在同一群组配置多条独立规则（早报、整点提醒、喝水提醒……），互不冲突。',
      '按钮面板：为群组配置快捷按钮菜单，普通成员也能一键触发。',
      '权限分层：「所有人可用 / 仅管理员」精确控制，命令仅在已启用对应技能的群组执行。',
    ],
    icon: Terminal,
  },
  {
    title: '会员与变现：套餐即产品',
    points: [
      '三档套餐与配额在后台可视化配置，可随时调整并即时生效。',
      '配额超限（如每日发送次数）时系统自动跳过并顺延，不会刷屏。',
      '用量可计量、可审计，便于按量收费或按档订阅。',
      '支持支付宝、微信、信用卡、PayPal 多种支付与月付 / 年付。',
    ],
    icon: Coins,
  },
  {
    title: '开放 API 与事件订阅：双向打通企业系统',
    points: [
      '开放 API：机器人、群组、技能、自动化规则、消息发送全部可编程调用。',
      'API Key 按 scope 最小授权（read:bots、write:messages 等 8 类），可随时吊销、带频率限制。',
      '事件订阅：入群、退群、规则命中、群消息实时 Webhook 推送到你的系统。',
      '推送带 HMAC-SHA256 签名可验真，失败自动重试并在持续异常时自动停用，避免打爆下游。',
    ],
    icon: Webhook,
  },
];

const featureAdvantages = [
  '零代码表单化运营，会填表就会用，当天即可投产。',
  '命令多实例互不串台，同一群组多条规则独立运行。',
  '配额超限自动跳过不刷屏，会员体验不被打扰。',
  '令牌 AES-256 加密 + 多租户隔离，数据安全自持。',
  '开放 API + API Key，按 scope 授权打通企业系统。',
  'Webhook 事件订阅带签名校验，群内动态实时同步业务系统。',
  '多实例部署由分布式锁协调，定时任务不重复、不漏发。',
  '高可用进程监控与自愈，单 Bot 异常不波及其他。',
];

const diffRows = [
  { dim: '统一多机器人 / 多群组管理', tbh: '一个控制台', a: '仅建单 Bot', b: '单 Bot 视角', c: '需自建' },
  { dim: '可视化 Web 控制台', tbh: '有', a: '仅对话式', b: '有限', c: '高成本自研' },
  { dim: '技能 / 插件生态', tbh: '27 款可插拔', a: '无', b: '固定功能', c: '全部自写' },
  { dim: '无代码自动化规则', tbh: '触发-条件-动作', a: '无', b: '简单关键字', c: '耗时长' },
  { dim: '定时消息多规则', tbh: '多实例', a: '无', b: '单一', c: '需开发' },
  { dim: '会员套餐与变现', tbh: '内置', a: '无', b: '无', c: '另搭支付' },
  { dim: '私有化 / 数据自持', tbh: '支持', a: '官方云', b: '他人云', c: '支持' },
  { dim: '开放 API 集成', tbh: 'API Key（8 scope）', a: '原始 API', b: '无', c: '需自建' },
  { dim: '事件 Webhook 推送', tbh: '订阅制 + 签名', a: '需自建服务', b: '无', c: '需自建' },
  { dim: '多实例水平扩展', tbh: '分布式锁去重', a: '不适用', b: '厂商黑盒', c: '需自建' },
  { dim: '上线与运维成本', tbh: '低（表单化）', a: '低', b: '低', c: '高' },
];

const capabilities = [
  {
    title: '多 Bot 统一后台',
    description: '一个后台同时管理你名下的多个 Telegram 机器人与群组，运行状态、技能分配与成员互动集中掌控。',
    icon: Users2,
  },
  {
    title: '可视化自动化规则',
    description: '用「如果……就……」配置触发器→条件→动作，无需写代码。内置广告删除、新成员欢迎、关键词封禁等模板。',
    icon: Workflow,
  },
  {
    title: '富媒体消息推送',
    description: '文本、图片、视频、附件可组合发送，并支持定时推送到群组，让内容分发更生动。',
    icon: ImageIcon,
  },
  {
    title: 'AI 智能助手',
    description: '按会员等级开放 GPT-4o 能力，7×24 自动应答群内提问、生成文案与摘要。',
    icon: Sparkles,
  },
  {
    title: '开放 API 与事件订阅',
    description: '用 API Key 调用机器人、群组、规则与消息发送；群内事件通过带签名的 Webhook 实时推送给你的系统。',
    icon: Webhook,
  },
  {
    title: '稳定调度与水平扩展',
    description: '定时任务由分布式锁协调，多实例部署也只触发一次；进程心跳自愈，业务量增长直接加机器。',
    icon: HeartPulse,
  },
];

const steps = [
  {
    title: '接入你的多个 Bot',
    description: '填入机器人 Token，1 分钟上线，多个 Bot 进入同一套后台。',
    icon: Bot,
  },
  {
    title: '从技能商店选模块',
    description: '按需开启签到、欢迎、群管、AI 助手等模块，免开发、自由组合。',
    icon: Blocks,
  },
  {
    title: '配置自动化规则',
    description: '拖选触发器与动作，把欢迎、清理广告、定时推送交给系统自动跑。',
    icon: Workflow,
  },
  {
    title: '升级会员解锁更多',
    description: '升级专业版 / 企业版，解锁高级技能、更高额度与更强 AI 模型。',
    icon: Sparkles,
  },
];

const scenarios = [
  {
    title: '社群运营官',
    description: '新成员自动欢迎、违规广告自动清理、敏感词自动封禁，群秩序零值守维护。',
    icon: MessageSquareText,
  },
  {
    title: '粉丝社群主',
    description: '每日签到打卡 + 积分奖励 + 抽奖互动，持续激活成员、沉淀活跃氛围。',
    icon: Gift,
  },
  {
    title: '内容创作者',
    description: '定时把图文、视频、附件推送到群组，稳定输出、规律触达粉丝。',
    icon: ImageIcon,
  },
  {
    title: '客服与社群团队',
    description: 'AI 助手 7×24 自动答疑，汇率、天气、翻译等查询即时响应。',
    icon: Sparkles,
  },
];

const plans = [
  {
    name: '免费版',
    price: '0 元起',
    description: '适合个人验证单个机器人与基础群管理。',
    items: ['核心技能免费试用', '基础自动化规则', '基础 Bot 接入'],
    highlight: false,
  },
  {
    name: '专业版',
    price: '团队升级',
    description: '适合小团队同时运营多个群组与机器人。',
    items: ['全部高级技能开放', '多 Bot 与群组管理', 'AI 助手（GPT-4o-mini）', '更高发送与配额'],
    highlight: true,
  },
  {
    name: '企业版',
    price: '规模化商业',
    description: '适合代理、社群矩阵与付费机器人服务。',
    items: ['企业级技能与配额', 'AI 助手（GPT-4o）', '开放 API + Webhook 事件订阅', '优先支持与定制能力'],
    highlight: false,
  },
];

const chatMessages = [
  { type: 'system', text: 'Alice 加入了「我的运营社群」' },
  { type: 'bot', text: '👋 欢迎 Alice！发送 /checkin 完成今日签到领取积分～' },
  { type: 'user', text: '签到' },
  { type: 'bot', text: '✅ 签到成功，+10 积分 · 连续 3 天 🔥' },
  { type: 'bot', media: true, text: '📢 今日精选图文已送达群组' },
  { type: 'bot', text: '🚫 已自动移除一条广告消息' },
  { type: 'user', text: '今天美元汇率多少？' },
  { type: 'bot', text: '💡 当前 USD/CNY ≈ 7.23，较昨日 ↑0.4%' },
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
              <span className="block text-[11px] text-slate-500">多 Bot 灵活运营平台</span>
            </span>
          </Link>

          <nav className="hidden items-center gap-5 text-sm text-slate-600 lg:flex">
            <a href="#value" className="hover:text-[#2563EB]">价值主张</a>
            <a href="#store" className="hover:text-[#2563EB]">技能商店</a>
            <a href="#features" className="hover:text-[#2563EB]">功能亮点</a>
            <a href="#how" className="hover:text-[#2563EB]">操作流程</a>
            <a href="#scenarios" className="hover:text-[#2563EB]">使用场景</a>
            <a href="#developer" className="hover:text-[#2563EB]">开放平台</a>
            <a href="#diff" className="hover:text-[#2563EB]">差异化</a>
            <a href="#plans" className="hover:text-[#2563EB]">会员</a>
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
              面向 Telegram 社群的灵活运营系统
            </div>
            <h1 className="max-w-3xl text-4xl font-bold leading-tight tracking-normal text-slate-950 sm:text-5xl">
              从技能商店挑模块，几分钟搭好你的专属运营机器人
            </h1>
            <p className="mt-5 max-w-2xl text-base leading-8 text-slate-600">
              TelegramBotHub 把技能商店、可视化自动化、富媒体推送与 AI 助手集成到一个后台。从商店挑模块、自由组合，让每个机器人都刚好长成你需要的样子。
            </p>

            <div className="mt-8 flex flex-col gap-3 sm:flex-row">
              <Link
                href="/login"
                className="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-[#2563EB] px-5 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]"
              >
                免费开始使用
                <ArrowRight className="h-4 w-4" />
              </Link>
              <a
                href="#store"
                className="inline-flex h-11 items-center justify-center rounded-lg border border-slate-300 bg-white px-5 text-sm font-semibold text-slate-700 transition hover:border-slate-400 hover:bg-slate-50"
              >
                逛逛技能商店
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
            <div className="overflow-hidden rounded-lg border border-slate-200 bg-[#F8FAFC] shadow-xl shadow-slate-200/70">
              <div className="flex items-center justify-between border-b border-slate-200 bg-[#229ED9] px-4 py-3 text-white">
                <div>
                  <div className="text-sm font-semibold">我的运营社群</div>
                  <div className="mt-0.5 text-xs text-white/80">成员在线 · Bot 运行中</div>
                </div>
                <div className="inline-flex items-center gap-2 rounded-full bg-white/15 px-3 py-1 text-xs font-semibold">
                  <span className="h-2 w-2 rounded-full bg-emerald-300" />
                  运行中
                </div>
              </div>

              <div className="space-y-3 p-4">
                {chatMessages.map((msg, i) => {
                  if (msg.type === 'system') {
                    return (
                      <div key={i} className="text-center text-[11px] text-slate-400">
                        {msg.text}
                      </div>
                    );
                  }
                  const isUser = msg.type === 'user';
                  return (
                    <div key={i} className={`flex ${isUser ? 'justify-end' : 'justify-start'}`}>
                      <div
                        className={
                          isUser
                            ? 'max-w-[80%] rounded-2xl rounded-br-sm bg-[#2563EB] px-3.5 py-2 text-sm text-white'
                            : 'max-w-[80%] rounded-2xl rounded-bl-sm bg-white px-3.5 py-2 text-sm text-slate-800 shadow-sm'
                        }
                      >
                        {msg.media && (
                          <div className="mb-2 flex h-28 w-44 items-center justify-center rounded-lg bg-gradient-to-br from-blue-100 to-purple-100 text-[#8B5CF6]">
                            <ImageIcon className="h-7 w-7" />
                          </div>
                        )}
                        {msg.text}
                      </div>
                    </div>
                  );
                })}

                <div className="flex items-center justify-center gap-2 pt-1 text-[11px] text-slate-400">
                  <CalendarCheck className="h-3.5 w-3.5 text-emerald-500" />
                  技能按需组合 · 自动欢迎 · 广告拦截 · AI 答疑 实时进行中
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      <section id="value" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <div className="text-sm font-semibold text-[#2563EB]">核心价值主张</div>
          <h2 className="mt-3 text-3xl font-bold text-slate-950">我们解决的不是「怎么建一个 Bot」，而是「怎么把 Bot 当成业务来运营」</h2>
        </div>
        <div className="mt-8 grid gap-4 md:grid-cols-2 lg:grid-cols-3">
          {valueProps.map((v) => (
            <div key={v.title} className="flex flex-col rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
              <div className="mb-4 flex h-10 w-10 items-center justify-center rounded-lg bg-blue-50 text-[#2563EB]">
                <v.icon className="h-5 w-5" />
              </div>
              <h3 className="text-base font-bold text-slate-950">{v.title}</h3>
              <p className="mt-2 text-sm leading-6 text-slate-600">{v.description}</p>
            </div>
          ))}
        </div>
        <div className="mt-6 rounded-lg border-l-4 border-[#2563EB] bg-blue-50/60 px-5 py-4 text-sm leading-7 text-slate-700">
          <b className="text-slate-950">一句话总结：</b>TelegramBotHub = BotFather（建机器人）+ 群管后台（管群组）+ 规则引擎（自动化）+ 技能商店（扩展能力）+ 会员系统（变现）+ 开放 API（接入企业系统）——全都装进一个你说了算的控制台。
        </div>
      </section>

      <section id="store" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <div className="text-sm font-semibold text-[#2563EB]">技能商店</div>
          <h2 className="mt-3 text-3xl font-bold text-slate-950">像搭积木一样，组合你的专属 Bot</h2>
          <p className="mt-3 text-sm leading-7 text-slate-600">
            不用写代码，从技能商店挑选模块，按需开启、自由组合。只为你真正用到的能力做配置，并随时在商店中增删——灵活、可扩展，从小群到社群矩阵都能适配。
          </p>
          <div className="mt-4 inline-flex items-center gap-2 rounded-full border border-emerald-100 bg-emerald-50 px-3 py-1 text-xs font-semibold text-emerald-700">
            <Blocks className="h-3.5 w-3.5" />
            全部 27 个技能 · 119+ 命令，随时增删、配置即时生效
          </div>
        </div>

        <SkillStoreSection />
      </section>

      <section className="border-y border-slate-200 bg-white">
        <div className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
          <div className="max-w-2xl">
            <div className="text-sm font-semibold text-[#2563EB]">平台核心能力</div>
            <h2 className="mt-3 text-3xl font-bold text-slate-950">支撑技能灵活组合的底层引擎</h2>
            <p className="mt-3 text-sm leading-7 text-slate-600">
              技能商店之上是统一的多 Bot 后台与自动化、富媒体、AI 能力，再向外开放 API 与事件订阅——让你组合出的每个 Bot 都稳定、好用、能接进现有业务系统。
            </p>
          </div>
          <div className="mt-8 grid gap-4 md:grid-cols-2 lg:grid-cols-3">
            {capabilities.map((cap) => (
              <div key={cap.title} className="rounded-lg border border-slate-200 bg-slate-50 p-5">
                <div className="mb-4 flex h-10 w-10 items-center justify-center rounded-lg bg-purple-50 text-[#8B5CF6]">
                  <cap.icon className="h-5 w-5" />
                </div>
                <h3 className="text-base font-bold text-slate-950">{cap.title}</h3>
                <p className="mt-2 text-sm leading-6 text-slate-600">{cap.description}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section id="features" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <div className="text-sm font-semibold text-[#2563EB]">主要功能亮点与优势</div>
          <h2 className="mt-3 text-3xl font-bold text-slate-950">把「运营」真正交还给业务，而不是交给开发</h2>
          <p className="mt-3 text-sm leading-7 text-slate-600">
            从命令级多实例到内置会员变现，每一项能力都为「低门槛、可成长、可商业化」而设计。
          </p>
        </div>
        <div className="mt-8 grid gap-4 lg:grid-cols-2">
          {featureHighlightCards.map((card) => (
            <div key={card.title} className="rounded-lg border border-slate-200 bg-white p-6 shadow-sm">
              <div className="mb-4 flex items-center gap-3">
                <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-purple-50 text-[#8B5CF6]">
                  <card.icon className="h-5 w-5" />
                </div>
                <h3 className="text-base font-bold text-slate-950">{card.title}</h3>
              </div>
              <ul className="space-y-2.5">
                {card.points.map((p) => (
                  <li key={p} className="flex gap-2 text-sm leading-6 text-slate-600">
                    <CheckCircle2 className="mt-0.5 h-4 w-4 flex-shrink-0 text-emerald-600" />
                    <span>{p}</span>
                  </li>
                ))}
              </ul>
            </div>
          ))}
          <div className="rounded-lg border border-slate-200 bg-slate-50 p-6">
            <div className="mb-4 flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-blue-50 text-[#2563EB]">
                <ListChecks className="h-5 w-5" />
              </div>
              <h3 className="text-base font-bold text-slate-950">为什么这些能力重要</h3>
            </div>
            <ul className="space-y-3">
              {featureAdvantages.map((a) => (
                <li key={a} className="flex gap-2 text-sm leading-6 text-slate-700">
                  <ArrowUpRight className="mt-0.5 h-4 w-4 flex-shrink-0 text-[#2563EB]" />
                  <span>{a}</span>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </section>

      <section id="how" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <div className="text-sm font-semibold text-[#2563EB]">操作流程</div>
          <h2 className="mt-3 text-3xl font-bold text-slate-950">四步上手，几分钟跑通你的第一个组合 Bot</h2>
        </div>
        <div className="mt-8 grid gap-4 md:grid-cols-2 lg:grid-cols-4">
          {steps.map((step, idx) => (
            <div key={step.title} className="relative rounded-lg border border-slate-200 bg-slate-50 p-5">
              <div className="mb-4 flex h-9 w-9 items-center justify-center rounded-full bg-[#2563EB] text-sm font-bold text-white">
                {idx + 1}
              </div>
              <div className="mb-2 flex items-center gap-2 text-[#2563EB]">
                <step.icon className="h-4 w-4" />
                <h3 className="text-base font-bold text-slate-950">{step.title}</h3>
              </div>
              <p className="text-sm leading-6 text-slate-600">{step.description}</p>
            </div>
          ))}
        </div>
      </section>

      <section id="scenarios" className="border-y border-slate-200 bg-white">
        <div className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
          <div className="max-w-2xl">
            <div className="text-sm font-semibold text-[#2563EB]">使用场景</div>
            <h2 className="mt-3 text-3xl font-bold text-slate-950">不同角色，都能按需组合出顺手的玩法</h2>
          </div>
          <div className="mt-8 grid gap-4 md:grid-cols-2 lg:grid-cols-4">
            {scenarios.map((s) => (
              <div key={s.title} className="rounded-lg border border-slate-200 bg-slate-50 p-5">
                <div className="mb-4 flex h-10 w-10 items-center justify-center rounded-lg bg-purple-50 text-[#8B5CF6]">
                  <s.icon className="h-5 w-5" />
                </div>
                <h3 className="text-base font-bold text-slate-950">{s.title}</h3>
                <p className="mt-2 text-sm leading-6 text-slate-600">{s.description}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section id="developer" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <div className="text-sm font-semibold text-[#2563EB]">开放平台</div>
          <h2 className="mt-3 text-3xl font-bold text-slate-950">你的社群数据，能自由流进自己的系统</h2>
          <p className="mt-3 text-sm leading-7 text-slate-600">
            对外「可调用」，对内「可接收」。用 API Key 主动调用平台能力，用 Webhook 事件订阅实时接收群内动态——CRM、工单、BI、企业微信都能几十行代码打通。
          </p>
        </div>

        <div className="mt-8 grid gap-4 lg:grid-cols-2">
          <div className="rounded-lg border border-slate-200 bg-white p-6 shadow-sm">
            <div className="mb-4 flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-blue-50 text-[#2563EB]">
                <Code2 className="h-5 w-5" />
              </div>
              <div>
                <h3 className="text-base font-bold text-slate-950">主动调用：开放 API</h3>
                <p className="text-xs text-slate-500">用一个 API Key 把消息推进群里</p>
              </div>
            </div>
            <pre className="overflow-x-auto rounded-lg bg-slate-950 p-4 text-[12.5px] leading-6 text-slate-100">
{`curl -X POST https://your-domain/api/public/messages \\
  -H "X-API-Key: tbh_sk_xxx" \\
  -H "Content-Type: application/json" \\
  -d '{"bot_id":"...","chat_id":-100123,
       "text":"<b>订单已发货</b>","parse_mode":"HTML"}'`}
            </pre>
            <ul className="mt-4 space-y-2">
              {['机器人 / 群组 / 技能 / 自动化规则 / 消息发送均可编程调用', 'API Key 按 scope 最小授权，可随时吊销并带频率限制'].map((t) => (
                <li key={t} className="flex gap-2 text-sm leading-6 text-slate-600">
                  <CheckCircle2 className="mt-0.5 h-4 w-4 flex-shrink-0 text-emerald-600" />
                  <span>{t}</span>
                </li>
              ))}
            </ul>
          </div>

          <div className="rounded-lg border border-slate-200 bg-white p-6 shadow-sm">
            <div className="mb-4 flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-purple-50 text-[#8B5CF6]">
                <Webhook className="h-5 w-5" />
              </div>
              <div>
                <h3 className="text-base font-bold text-slate-950">被动接收：事件订阅</h3>
                <p className="text-xs text-slate-500">群内发生了什么，你的系统第一时间知道</p>
              </div>
            </div>
            <pre className="overflow-x-auto rounded-lg bg-slate-950 p-4 text-[12.5px] leading-6 text-slate-100">
{`POST /your/webhook
X-Signature: sha256=<HMAC 签名>

{"event":"member_join","bot_id":"...",
 "chat_id":-100123,
 "user":{"id":88,"username":"alice"},
 "timestamp":1753800000}`}
            </pre>
            <ul className="mt-4 space-y-2">
              {['支持入群、退群、规则命中、群消息四类事件，按需订阅', 'HMAC-SHA256 签名可验真，持续失败自动停用保护下游'].map((t) => (
                <li key={t} className="flex gap-2 text-sm leading-6 text-slate-600">
                  <CheckCircle2 className="mt-0.5 h-4 w-4 flex-shrink-0 text-emerald-600" />
                  <span>{t}</span>
                </li>
              ))}
            </ul>
          </div>
        </div>

        <div className="mt-6 flex flex-col items-start gap-3 rounded-lg border border-slate-200 bg-slate-50 px-5 py-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-start gap-3 text-sm leading-7 text-slate-700">
            <KeyRound className="mt-1 h-4 w-4 flex-shrink-0 text-[#2563EB]" />
            <span>
              <b className="text-slate-950">在控制台「设置」中一键生成 API Key 与事件订阅</b>，无需申请、无需工单，创建即用。
            </span>
          </div>
          <a
            href="/docs/open-api.html"
            target="_blank"
            rel="noreferrer"
            className="inline-flex h-10 flex-shrink-0 items-center gap-2 rounded-lg bg-[#2563EB] px-4 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]"
          >
            查看开放 API 文档
            <ArrowUpRight className="h-4 w-4" />
          </a>
        </div>
      </section>

      <section id="plans" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="flex flex-col justify-between gap-4 md:flex-row md:items-end">
          <div>
            <div className="text-sm font-semibold text-[#2563EB]">会员方案</div>
            <h2 className="mt-3 text-3xl font-bold text-slate-950">按需求成长，只为用到的能力付费</h2>
            <p className="mt-3 text-sm leading-7 text-slate-600">
              支持支付宝、微信支付、信用卡与 PayPal 多种支付方式，月付 / 年付灵活选择。
            </p>
          </div>
          <Link href="/login" className="inline-flex h-10 w-fit items-center gap-2 rounded-lg border border-slate-300 bg-white px-4 text-sm font-semibold text-slate-700 hover:bg-slate-50">
            登录查看权益
            <ArrowRight className="h-4 w-4" />
          </Link>
        </div>
        <div className="mt-8 grid gap-4 lg:grid-cols-3">
          {plans.map((plan) => (
            <div
              key={plan.name}
              className={
                plan.highlight
                  ? 'rounded-lg border-2 border-[#2563EB] bg-white p-6 shadow-md'
                  : 'rounded-lg border border-slate-200 bg-white p-6 shadow-sm'
              }
            >
              <div className="flex items-center justify-between">
                <div className="text-sm font-semibold text-[#2563EB]">{plan.name}</div>
                {plan.highlight && (
                  <span className="rounded-full bg-[#2563EB] px-2.5 py-0.5 text-[11px] font-semibold text-white">推荐</span>
                )}
              </div>
              <div className="mt-3 text-2xl font-bold text-slate-950">{plan.price}</div>
              <p className="mt-2 text-sm leading-6 text-slate-600">{plan.description}</p>
              <div className="mt-5 space-y-3">
                {plan.items.map((item) => (
                  <div key={item} className="flex items-center gap-2 text-sm text-slate-700">
                    <CheckCircle2 className="h-4 w-4 flex-shrink-0 text-emerald-600" />
                    {item}
                  </div>
                ))}
              </div>
              <Link
                href="/login"
                className={
                  plan.highlight
                    ? 'mt-6 inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg bg-[#2563EB] px-4 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]'
                    : 'mt-6 inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg border border-slate-300 bg-white px-4 text-sm font-semibold text-slate-700 transition hover:bg-slate-50'
                }
              >
                选择{plan.name}
                <ArrowRight className="h-4 w-4" />
              </Link>
            </div>
          ))}
        </div>
      </section>

      <section id="diff" className="border-y border-slate-200 bg-white">
        <div className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
          <div className="max-w-2xl">
            <div className="text-sm font-semibold text-[#2563EB]">差异化对比</div>
            <h2 className="mt-3 text-3xl font-bold text-slate-950">为什么是 TelegramBotHub，而不是其他方案</h2>
            <p className="mt-3 text-sm leading-7 text-slate-600">
              我们不与单一功能的群管机器人竞争，而是提供「平台 + 生态 + 商业化」的完整能力。
            </p>
          </div>
          <div className="mt-8 overflow-x-auto">
            <table className="w-full min-w-[680px] border-collapse text-sm">
              <thead>
                <tr>
                  <th className="border border-slate-200 bg-slate-100 px-4 py-3 text-left font-semibold text-slate-700">能力维度</th>
                  <th className="border border-slate-200 bg-[#2563EB] px-4 py-3 text-left font-semibold text-white">TelegramBotHub</th>
                  <th className="border border-slate-200 bg-slate-100 px-4 py-3 text-left font-semibold text-slate-700">BotFather（官方）</th>
                  <th className="border border-slate-200 bg-slate-100 px-4 py-3 text-left font-semibold text-slate-700">第三方群管机器人</th>
                  <th className="border border-slate-200 bg-slate-100 px-4 py-3 text-left font-semibold text-slate-700">完全自研</th>
                </tr>
              </thead>
              <tbody>
                {diffRows.map((row) => (
                  <tr key={row.dim}>
                    <td className="border border-slate-200 bg-white px-4 py-3 font-medium text-slate-800">{row.dim}</td>
                    <td className="border border-slate-200 bg-blue-50/70 px-4 py-3 font-semibold text-[#2563EB]">{row.tbh}</td>
                    <td className="border border-slate-200 bg-white px-4 py-3 text-slate-600">{row.a}</td>
                    <td className="border border-slate-200 bg-white px-4 py-3 text-slate-600">{row.b}</td>
                    <td className="border border-slate-200 bg-white px-4 py-3 text-slate-600">{row.c}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="mt-6 rounded-lg border-l-4 border-[#2563EB] bg-blue-50/60 px-5 py-4 text-sm leading-7 text-slate-700">
            <b className="text-slate-950">差异点一句话：</b>第三方群管机器人「功能固定、数据在别人那、没法变现」；自研「灵活但要养团队」；BotFather「只能生 Bot 不能运营」。<b className="text-slate-950">TelegramBotHub 让你用「表单化低门槛」获得「平台级能力 + 数据自持 + 商业化闭环」。</b>
          </div>
        </div>
      </section>

      <section className="bg-gradient-to-br from-[#2563EB] to-[#1D4ED8] text-white">
        <div className="mx-auto max-w-7xl px-5 py-14 text-center sm:px-6 lg:px-8">
          <h2 className="text-2xl font-bold sm:text-3xl">现在就搭好你的第一个组合 Bot</h2>
          <p className="mt-3 text-sm leading-7 text-white/80">
            免费开始，按需启用技能，几分钟跑通自动化运营。
          </p>
          <div className="mt-7 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <Link
              href="/login"
              className="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-white px-6 text-sm font-semibold text-[#2563EB] shadow-sm transition hover:bg-slate-100"
            >
              立即免费开始
              <ArrowRight className="h-4 w-4" />
            </Link>
            <Link
              href="/upgrade"
              className="inline-flex h-11 items-center justify-center gap-2 rounded-lg border border-white/40 px-6 text-sm font-semibold text-white transition hover:bg-white/10"
            >
              查看会员方案
            </Link>
          </div>
        </div>
      </section>

      <section className="bg-slate-950 text-white">
        <div className="mx-auto grid max-w-7xl gap-8 px-5 py-12 sm:px-6 lg:grid-cols-[1.1fr_0.9fr] lg:px-8">
          <div>
            <div className="text-sm font-semibold text-blue-300">安全与稳定</div>
            <h2 className="mt-3 text-2xl font-bold">放心运营，基础保障已就位</h2>
            <p className="mt-4 text-sm leading-7 text-slate-300">
              机器人凭证加密存储、登录与访问防护、运行健康可监控。你可以专注于社群与内容，把底层安全交给系统。
            </p>
            <div className="mt-6">
              <Link
                href="/login"
                className="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-[#2563EB] px-6 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]"
              >
                立即免费开始
                <ArrowRight className="h-4 w-4" />
              </Link>
            </div>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            {[
              { icon: LockKeyhole, text: 'Bot Token 加密存储，运行环境受控读取' },
              { icon: ShieldCheck, text: '登录与访问防护，降低滥用风险' },
              { icon: KeyRound, text: 'API Key 最小权限授权，可随时吊销与限流' },
              { icon: Webhook, text: 'Webhook 推送带签名校验，拦截内网回调风险' },
              { icon: Activity, text: '服务、数据库与机器人运行状态可监控' },
              { icon: CreditCard, text: '支付宝 / 微信 / 信用卡 / PayPal 多种支付' },
            ].map((item) => (
              <div key={item.text} className="flex items-center gap-3 rounded-lg border border-white/10 bg-white/5 p-4 text-sm text-slate-200">
                <div className="flex h-9 w-9 flex-shrink-0 items-center justify-center rounded-lg bg-white/10 text-blue-200">
                  <item.icon className="h-4 w-4" />
                </div>
                <span>{item.text}</span>
              </div>
            ))}
          </div>
        </div>
      </section>

      <footer className="border-t border-slate-200 bg-white">
        <div className="mx-auto flex max-w-7xl flex-col gap-4 px-5 py-8 text-sm text-slate-500 sm:px-6 md:flex-row md:items-center md:justify-between lg:px-8">
          <span>TelegramBotHub · 多 Bot 灵活运营平台</span>
          <Link href="/login" className="font-semibold text-[#2563EB] hover:text-[#1D4ED8]">
            登录控制台
          </Link>
        </div>
      </footer>
    </main>
  );
}
