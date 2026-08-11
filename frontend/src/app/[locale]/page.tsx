import { Link } from '@/i18n/navigation';
import { getTranslations, setRequestLocale } from 'next-intl/server';
import SkillStoreSection from '@/components/SkillStoreSection';
import LangDropdown from '@/components/layout/LangDropdown';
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

/**
 * 首页文案全部来自 messages/<locale>.json 的 `home` 命名空间。
 * 本文件只保留「结构 + 图标顺序」，图标数组与语言包中同名数组按下标一一对应。
 */
const HIGHLIGHT_ICONS = [Blocks, Users2, Network];
const VALUE_ICONS = [LayoutGrid, MousePointerClick, Puzzle, Coins, Database, HeartPulse, Network];
const CAPABILITY_ICONS = [Users2, Workflow, ImageIcon, Sparkles, Webhook, HeartPulse];
const FEATURE_CARD_ICONS = [Terminal, Coins, Webhook];
const STEP_ICONS = [Bot, Blocks, Workflow, Sparkles];
const SCENARIO_ICONS = [MessageSquareText, Gift, ImageIcon, Sparkles];
const SECURITY_ICONS = [LockKeyhole, ShieldCheck, KeyRound, Webhook, Activity, CreditCard];

const NAV_ITEMS = [
  { href: '#value', key: 'value' },
  { href: '#store', key: 'store' },
  { href: '#features', key: 'features' },
  { href: '#how', key: 'how' },
  { href: '#scenarios', key: 'scenarios' },
  { href: '#developer', key: 'developer' },
  { href: '#diff', key: 'diff' },
  { href: '#plans', key: 'plans' },
] as const;

const API_SNIPPET = `curl -X POST https://your-domain/api/public/messages \\
  -H "X-API-Key: tbh_sk_xxx" \\
  -H "Content-Type: application/json" \\
  -d '{"bot_id":"...","chat_id":-100123,
       "text":"<b>Order shipped</b>","parse_mode":"HTML"}'`;

const WEBHOOK_SNIPPET = `POST /your/webhook
X-Signature: sha256=<HMAC>

{"event":"member_join","bot_id":"...",
 "chat_id":-100123,
 "user":{"id":88,"username":"alice"},
 "timestamp":1753800000}`;

type TitleDesc = { title: string; description: string };
type LabelValue = { label: string; value: string };
type DemoMessage = { type: string; text: string; media?: boolean };
type FeatureCard = { title: string; points: string[] };
type PlanItem = { name: string; price: string; description: string; items: string[]; highlight?: boolean };
type DiffRow = { dim: string; tbh: string; a: string; b: string; c: string };

export default async function HomePage({ params }: { params: Promise<{ locale: string }> }) {
  const { locale } = await params;
  setRequestLocale(locale);
  const t = await getTranslations('home');

  const highlights = t.raw('highlights') as LabelValue[];
  const demoMessages = t.raw('demo.messages') as DemoMessage[];
  const valueItems = t.raw('value.items') as TitleDesc[];
  const capabilityItems = t.raw('capabilities.items') as TitleDesc[];
  const featureCards = t.raw('features.cards') as FeatureCard[];
  const featureAdvantages = t.raw('features.advantages') as string[];
  const steps = t.raw('how.steps') as TitleDesc[];
  const scenarios = t.raw('scenarios.items') as TitleDesc[];
  const apiPoints = t.raw('developer.apiPoints') as string[];
  const webhookPoints = t.raw('developer.webhookPoints') as string[];
  const plans = t.raw('plans.items') as PlanItem[];
  const diffRows = t.raw('diff.rows') as DiffRow[];
  const securityItems = t.raw('security.items') as string[];

  return (
    <main className="min-h-screen bg-[#F8FAFC] text-[#0F172A]">
      <header className="sticky top-0 z-30 border-b border-slate-200 bg-white/92 backdrop-blur">
        <div className="mx-auto flex h-16 max-w-7xl items-center justify-between px-5 sm:px-6 lg:px-8">
          <Link href="/" className="flex items-center gap-3" aria-label="TelegramBotHub">
            <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-[#229ED9] text-white shadow-sm">
              <Bot className="h-5 w-5" />
            </span>
            <span>
              <span className="block text-sm font-bold leading-4">TelegramBotHub</span>
              <span className="block text-[11px] text-slate-500">{t('brandTagline')}</span>
            </span>
          </Link>

          <nav className="hidden items-center gap-5 text-sm text-slate-600 lg:flex">
            {NAV_ITEMS.map((item) => (
              <a key={item.key} href={item.href} className="hover:text-[#2563EB]">
                {t(`nav.${item.key}`)}
              </a>
            ))}
          </nav>

          <div className="flex items-center gap-3">
            <LangDropdown />
            <Link
              href="/login"
              className="inline-flex h-10 items-center gap-2 rounded-lg bg-[#2563EB] px-4 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]"
            >
              {t('loginConsole')}
              <ArrowRight className="h-4 w-4" />
            </Link>
          </div>
        </div>
      </header>

      <section className="border-b border-slate-200 bg-white">
        <div className="mx-auto grid max-w-7xl gap-10 px-5 py-14 sm:px-6 lg:grid-cols-[1.02fr_0.98fr] lg:px-8 lg:py-20">
          <div className="flex flex-col justify-center">
            <div className="mb-5 inline-flex w-fit items-center gap-2 rounded-full border border-blue-100 bg-blue-50 px-3 py-1 text-xs font-semibold text-[#2563EB]">
              <Activity className="h-3.5 w-3.5" />
              {t('hero.badge')}
            </div>
            <h1 className="max-w-3xl text-4xl font-bold leading-tight tracking-normal text-slate-950 sm:text-5xl">
              {t('hero.title')}
            </h1>
            <p className="mt-5 max-w-2xl text-base leading-8 text-slate-600">{t('hero.desc')}</p>

            <div className="mt-8 flex flex-col gap-3 sm:flex-row">
              <Link
                href="/login"
                className="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-[#2563EB] px-5 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]"
              >
                {t('hero.ctaPrimary')}
                <ArrowRight className="h-4 w-4" />
              </Link>
              <a
                href="#store"
                className="inline-flex h-11 items-center justify-center rounded-lg border border-slate-300 bg-white px-5 text-sm font-semibold text-slate-700 transition hover:border-slate-400 hover:bg-slate-50"
              >
                {t('hero.ctaSecondary')}
              </a>
            </div>

            <div className="mt-10 grid gap-3 sm:grid-cols-3">
              {highlights.map((item, i) => {
                const Icon = HIGHLIGHT_ICONS[i] ?? Blocks;
                return (
                  <div key={item.label} className="rounded-lg border border-slate-200 bg-slate-50 p-4">
                    <Icon className="mb-3 h-5 w-5 text-[#2563EB]" />
                    <div className="text-lg font-bold text-slate-950">{item.value}</div>
                    <div className="mt-1 text-xs text-slate-500">{item.label}</div>
                  </div>
                );
              })}
            </div>
          </div>

          <div className="relative">
            <div className="overflow-hidden rounded-lg border border-slate-200 bg-[#F8FAFC] shadow-xl shadow-slate-200/70">
              <div className="flex items-center justify-between border-b border-slate-200 bg-[#12618C] px-4 py-3 text-white">
                <div>
                  <div className="text-sm font-semibold">{t('demo.groupName')}</div>
                  <div className="mt-0.5 text-xs text-white/80">{t('demo.memberStatus')}</div>
                </div>
                <div className="inline-flex items-center gap-2 rounded-full bg-white/15 px-3 py-1 text-xs font-semibold">
                  <span className="h-2 w-2 rounded-full bg-emerald-300" />
                  {t('demo.running')}
                </div>
              </div>

              <div className="space-y-3 p-4">
                {demoMessages.map((msg, i) => {
                  if (msg.type === 'system') {
                    return (
                      <div key={i} className="text-center text-[11px] text-slate-600">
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

                <div className="flex items-center justify-center gap-2 pt-1 text-[11px] text-slate-600">
                  <CalendarCheck className="h-3.5 w-3.5 text-emerald-500" />
                  {t('demo.footer')}
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      <section id="value" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <div className="text-sm font-semibold text-[#2563EB]">{t('value.eyebrow')}</div>
          <h2 className="mt-3 text-3xl font-bold text-slate-950">{t('value.heading')}</h2>
        </div>
        <div className="mt-8 grid gap-4 md:grid-cols-2 lg:grid-cols-3">
          {valueItems.map((v, i) => {
            const Icon = VALUE_ICONS[i] ?? LayoutGrid;
            return (
              <div key={v.title} className="flex flex-col rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
                <div className="mb-4 flex h-10 w-10 items-center justify-center rounded-lg bg-blue-50 text-[#2563EB]">
                  <Icon className="h-5 w-5" />
                </div>
                <h3 className="text-base font-bold text-slate-950">{v.title}</h3>
                <p className="mt-2 text-sm leading-6 text-slate-600">{v.description}</p>
              </div>
            );
          })}
        </div>
        <div className="mt-6 rounded-lg border-l-4 border-[#2563EB] bg-blue-50/60 px-5 py-4 text-sm leading-7 text-slate-700">
          <b className="text-slate-950">{t('value.summaryLabel')}</b>
          {t('value.summary')}
        </div>
      </section>

      <section id="store" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <div className="text-sm font-semibold text-[#2563EB]">{t('store.eyebrow')}</div>
          <h2 className="mt-3 text-3xl font-bold text-slate-950">{t('store.heading')}</h2>
          <p className="mt-3 text-sm leading-7 text-slate-600">{t('store.desc')}</p>
          <div className="mt-4 inline-flex items-center gap-2 rounded-full border border-emerald-100 bg-emerald-50 px-3 py-1 text-xs font-semibold text-emerald-700">
            <Blocks className="h-3.5 w-3.5" />
            {t('store.badge')}
          </div>
        </div>

        <SkillStoreSection />
      </section>

      <section className="border-y border-slate-200 bg-white">
        <div className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
          <div className="max-w-2xl">
            <div className="text-sm font-semibold text-[#2563EB]">{t('capabilities.eyebrow')}</div>
            <h2 className="mt-3 text-3xl font-bold text-slate-950">{t('capabilities.heading')}</h2>
            <p className="mt-3 text-sm leading-7 text-slate-600">{t('capabilities.desc')}</p>
          </div>
          <div className="mt-8 grid gap-4 md:grid-cols-2 lg:grid-cols-3">
            {capabilityItems.map((cap, i) => {
              const Icon = CAPABILITY_ICONS[i] ?? Users2;
              return (
                <div key={cap.title} className="rounded-lg border border-slate-200 bg-slate-50 p-5">
                  <div className="mb-4 flex h-10 w-10 items-center justify-center rounded-lg bg-purple-50 text-[#8B5CF6]">
                    <Icon className="h-5 w-5" />
                  </div>
                  <h3 className="text-base font-bold text-slate-950">{cap.title}</h3>
                  <p className="mt-2 text-sm leading-6 text-slate-600">{cap.description}</p>
                </div>
              );
            })}
          </div>
        </div>
      </section>

      <section id="features" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <div className="text-sm font-semibold text-[#2563EB]">{t('features.eyebrow')}</div>
          <h2 className="mt-3 text-3xl font-bold text-slate-950">{t('features.heading')}</h2>
          <p className="mt-3 text-sm leading-7 text-slate-600">{t('features.desc')}</p>
        </div>
        <div className="mt-8 grid gap-4 lg:grid-cols-2">
          {featureCards.map((card, i) => {
            const Icon = FEATURE_CARD_ICONS[i] ?? Terminal;
            return (
              <div key={card.title} className="rounded-lg border border-slate-200 bg-white p-6 shadow-sm">
                <div className="mb-4 flex items-center gap-3">
                  <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-purple-50 text-[#8B5CF6]">
                    <Icon className="h-5 w-5" />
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
            );
          })}
          <div className="rounded-lg border border-slate-200 bg-slate-50 p-6">
            <div className="mb-4 flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-blue-50 text-[#2563EB]">
                <ListChecks className="h-5 w-5" />
              </div>
              <h3 className="text-base font-bold text-slate-950">{t('features.whyTitle')}</h3>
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
          <div className="text-sm font-semibold text-[#2563EB]">{t('how.eyebrow')}</div>
          <h2 className="mt-3 text-3xl font-bold text-slate-950">{t('how.heading')}</h2>
        </div>
        <div className="mt-8 grid gap-4 md:grid-cols-2 lg:grid-cols-4">
          {steps.map((step, idx) => {
            const Icon = STEP_ICONS[idx] ?? Bot;
            return (
              <div key={step.title} className="relative rounded-lg border border-slate-200 bg-slate-50 p-5">
                <div className="mb-4 flex h-9 w-9 items-center justify-center rounded-full bg-[#2563EB] text-sm font-bold text-white">
                  {idx + 1}
                </div>
                <div className="mb-2 flex items-center gap-2 text-[#2563EB]">
                  <Icon className="h-4 w-4" />
                  <h3 className="text-base font-bold text-slate-950">{step.title}</h3>
                </div>
                <p className="text-sm leading-6 text-slate-600">{step.description}</p>
              </div>
            );
          })}
        </div>
      </section>

      <section id="scenarios" className="border-y border-slate-200 bg-white">
        <div className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
          <div className="max-w-2xl">
            <div className="text-sm font-semibold text-[#2563EB]">{t('scenarios.eyebrow')}</div>
            <h2 className="mt-3 text-3xl font-bold text-slate-950">{t('scenarios.heading')}</h2>
          </div>
          <div className="mt-8 grid gap-4 md:grid-cols-2 lg:grid-cols-4">
            {scenarios.map((s, i) => {
              const Icon = SCENARIO_ICONS[i] ?? MessageSquareText;
              return (
                <div key={s.title} className="rounded-lg border border-slate-200 bg-slate-50 p-5">
                  <div className="mb-4 flex h-10 w-10 items-center justify-center rounded-lg bg-purple-50 text-[#8B5CF6]">
                    <Icon className="h-5 w-5" />
                  </div>
                  <h3 className="text-base font-bold text-slate-950">{s.title}</h3>
                  <p className="mt-2 text-sm leading-6 text-slate-600">{s.description}</p>
                </div>
              );
            })}
          </div>
        </div>
      </section>

      <section id="developer" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <div className="text-sm font-semibold text-[#2563EB]">{t('developer.eyebrow')}</div>
          <h2 className="mt-3 text-3xl font-bold text-slate-950">{t('developer.heading')}</h2>
          <p className="mt-3 text-sm leading-7 text-slate-600">{t('developer.desc')}</p>
        </div>

        <div className="mt-8 grid gap-4 lg:grid-cols-2">
          <div className="min-w-0 rounded-lg border border-slate-200 bg-white p-6 shadow-sm">
            <div className="mb-4 flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-blue-50 text-[#2563EB]">
                <Code2 className="h-5 w-5" />
              </div>
              <div>
                <h3 className="text-base font-bold text-slate-950">{t('developer.apiTitle')}</h3>
                <p className="text-xs text-slate-500">{t('developer.apiSubtitle')}</p>
              </div>
            </div>
            <pre tabIndex={0} className="overflow-x-auto rounded-lg bg-slate-950 p-4 text-[12.5px] leading-6 text-slate-100">
              {API_SNIPPET}
            </pre>
            <ul className="mt-4 space-y-2">
              {apiPoints.map((p) => (
                <li key={p} className="flex gap-2 text-sm leading-6 text-slate-600">
                  <CheckCircle2 className="mt-0.5 h-4 w-4 flex-shrink-0 text-emerald-600" />
                  <span>{p}</span>
                </li>
              ))}
            </ul>
          </div>

          <div className="min-w-0 rounded-lg border border-slate-200 bg-white p-6 shadow-sm">
            <div className="mb-4 flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-purple-50 text-[#8B5CF6]">
                <Webhook className="h-5 w-5" />
              </div>
              <div>
                <h3 className="text-base font-bold text-slate-950">{t('developer.webhookTitle')}</h3>
                <p className="text-xs text-slate-500">{t('developer.webhookSubtitle')}</p>
              </div>
            </div>
            <pre tabIndex={0} className="overflow-x-auto rounded-lg bg-slate-950 p-4 text-[12.5px] leading-6 text-slate-100">
              {WEBHOOK_SNIPPET}
            </pre>
            <ul className="mt-4 space-y-2">
              {webhookPoints.map((p) => (
                <li key={p} className="flex gap-2 text-sm leading-6 text-slate-600">
                  <CheckCircle2 className="mt-0.5 h-4 w-4 flex-shrink-0 text-emerald-600" />
                  <span>{p}</span>
                </li>
              ))}
            </ul>
          </div>
        </div>

        <div className="mt-6 flex flex-col items-start gap-3 rounded-lg border border-slate-200 bg-slate-50 px-5 py-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-start gap-3 text-sm leading-7 text-slate-700">
            <KeyRound className="mt-1 h-4 w-4 flex-shrink-0 text-[#2563EB]" />
            <span>
              <b className="text-slate-950">{t('developer.ctaNoteBold')}</b>
              {t('developer.ctaNoteRest')}
            </span>
          </div>
          <a
            href="/docs/open-api.html"
            target="_blank"
            rel="noreferrer"
            className="inline-flex h-10 flex-shrink-0 items-center gap-2 rounded-lg bg-[#2563EB] px-4 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]"
          >
            {t('developer.docsBtn')}
            <ArrowUpRight className="h-4 w-4" />
          </a>
        </div>
      </section>

      <section id="plans" className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
        <div className="flex flex-col justify-between gap-4 md:flex-row md:items-end">
          <div>
            <div className="text-sm font-semibold text-[#2563EB]">{t('plans.eyebrow')}</div>
            <h2 className="mt-3 text-3xl font-bold text-slate-950">{t('plans.heading')}</h2>
            <p className="mt-3 text-sm leading-7 text-slate-600">{t('plans.desc')}</p>
          </div>
          <Link
            href="/login"
            className="inline-flex h-10 w-fit items-center gap-2 rounded-lg border border-slate-300 bg-white px-4 text-sm font-semibold text-slate-700 hover:bg-slate-50"
          >
            {t('plans.loginBtn')}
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
                  <span className="rounded-full bg-[#2563EB] px-2.5 py-0.5 text-[11px] font-semibold text-white">
                    {t('plans.recommended')}
                  </span>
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
                {t('plans.choose', { name: plan.name })}
                <ArrowRight className="h-4 w-4" />
              </Link>
            </div>
          ))}
        </div>
      </section>

      <section id="diff" className="border-y border-slate-200 bg-white">
        <div className="mx-auto max-w-7xl px-5 py-14 sm:px-6 lg:px-8">
          <div className="max-w-2xl">
            <div className="text-sm font-semibold text-[#2563EB]">{t('diff.eyebrow')}</div>
            <h2 className="mt-3 text-3xl font-bold text-slate-950">{t('diff.heading')}</h2>
            <p className="mt-3 text-sm leading-7 text-slate-600">{t('diff.desc')}</p>
          </div>
          <div className="mt-8 max-w-full overflow-x-auto" tabIndex={0} aria-label={t('diff.heading')}>
            <table className="w-full min-w-[680px] border-collapse text-sm">
              <thead>
                <tr>
                  <th className="border border-slate-200 bg-slate-100 px-4 py-3 text-left font-semibold text-slate-700">
                    {t('diff.colDim')}
                  </th>
                  <th className="border border-slate-200 bg-[#2563EB] px-4 py-3 text-left font-semibold text-white">
                    TelegramBotHub
                  </th>
                  <th className="border border-slate-200 bg-slate-100 px-4 py-3 text-left font-semibold text-slate-700">
                    {t('diff.colA')}
                  </th>
                  <th className="border border-slate-200 bg-slate-100 px-4 py-3 text-left font-semibold text-slate-700">
                    {t('diff.colB')}
                  </th>
                  <th className="border border-slate-200 bg-slate-100 px-4 py-3 text-left font-semibold text-slate-700">
                    {t('diff.colC')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {diffRows.map((row) => (
                  <tr key={row.dim}>
                    <td className="border border-slate-200 bg-white px-4 py-3 font-medium text-slate-800">{row.dim}</td>
                    <td className="border border-slate-200 bg-blue-50/70 px-4 py-3 font-semibold text-[#2563EB]">
                      {row.tbh}
                    </td>
                    <td className="border border-slate-200 bg-white px-4 py-3 text-slate-600">{row.a}</td>
                    <td className="border border-slate-200 bg-white px-4 py-3 text-slate-600">{row.b}</td>
                    <td className="border border-slate-200 bg-white px-4 py-3 text-slate-600">{row.c}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="mt-6 rounded-lg border-l-4 border-[#2563EB] bg-blue-50/60 px-5 py-4 text-sm leading-7 text-slate-700">
            <b className="text-slate-950">{t('diff.summaryLabel')}</b>
            {t('diff.summaryA')}
            <b className="text-slate-950">{t('diff.summaryB')}</b>
          </div>
        </div>
      </section>

      <section className="bg-gradient-to-br from-[#2563EB] to-[#1D4ED8] text-white">
        <div className="mx-auto max-w-7xl px-5 py-14 text-center sm:px-6 lg:px-8">
          <h2 className="text-2xl font-bold sm:text-3xl">{t('cta.heading')}</h2>
          <p className="mt-3 text-sm leading-7 text-white/80">{t('cta.desc')}</p>
          <div className="mt-7 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <Link
              href="/login"
              className="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-white px-6 text-sm font-semibold text-[#2563EB] shadow-sm transition hover:bg-slate-100"
            >
              {t('cta.primary')}
              <ArrowRight className="h-4 w-4" />
            </Link>
            <Link
              href="/upgrade"
              className="inline-flex h-11 items-center justify-center gap-2 rounded-lg border border-white/40 px-6 text-sm font-semibold text-white transition hover:bg-white/10"
            >
              {t('cta.secondary')}
            </Link>
          </div>
        </div>
      </section>

      <section className="bg-slate-950 text-white">
        <div className="mx-auto grid max-w-7xl gap-8 px-5 py-12 sm:px-6 lg:grid-cols-[1.1fr_0.9fr] lg:px-8">
          <div>
            <div className="text-sm font-semibold text-blue-300">{t('security.eyebrow')}</div>
            <h2 className="mt-3 text-2xl font-bold">{t('security.heading')}</h2>
            <p className="mt-4 text-sm leading-7 text-slate-300">{t('security.desc')}</p>
            <div className="mt-6">
              <Link
                href="/login"
                className="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-[#2563EB] px-6 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]"
              >
                {t('security.cta')}
                <ArrowRight className="h-4 w-4" />
              </Link>
            </div>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            {securityItems.map((text, i) => {
              const Icon = SECURITY_ICONS[i] ?? ShieldCheck;
              return (
                <div
                  key={text}
                  className="flex items-center gap-3 rounded-lg border border-white/10 bg-white/5 p-4 text-sm text-slate-200"
                >
                  <div className="flex h-9 w-9 flex-shrink-0 items-center justify-center rounded-lg bg-white/10 text-blue-200">
                    <Icon className="h-4 w-4" />
                  </div>
                  <span>{text}</span>
                </div>
              );
            })}
          </div>
        </div>
      </section>

      <footer className="border-t border-slate-200 bg-white">
        <div className="mx-auto flex max-w-7xl flex-col gap-4 px-5 py-8 text-sm text-slate-500 sm:px-6 md:flex-row md:items-center md:justify-between lg:px-8">
          <span>{t('footer.brand')}</span>
          <Link href="/login" className="font-semibold text-[#2563EB] hover:text-[#1D4ED8]">
            {t('loginConsole')}
          </Link>
        </div>
      </footer>
    </main>
  );
}
