import type { Metadata } from 'next';
import { Link } from '@/i18n/navigation';
import { getTranslations, setRequestLocale } from 'next-intl/server';
import {
  Activity,
  ArrowRight,
  Bot,
  CheckCircle2,
  Image as ImageIcon,
  KeyRound,
  Library,
  LifeBuoy,
  LockKeyhole,
  Megaphone,
  MessageSquareText,
  Network,
  RefreshCw,
  ScrollText,
  ShieldCheck,
  Terminal,
  Users2,
} from 'lucide-react';

/**
 * /commands 营销落地页（SEO 收录页）。
 * 服务端渲染：文案全部来自 messages/<locale>.json 的 `commands` 命名空间，
 * 与首页范式一致（getTranslations + setRequestLocale + t.raw 数组驱动）。
 * 不使用 AppShell，无需登录即可访问，可被搜索引擎索引。
 */
const HIGHLIGHT_ICONS = [Terminal, Users2, ImageIcon];
const FEATURE_ICONS = [Library, ShieldCheck, MessageSquareText];
const STEP_ICONS = [Bot, Terminal, RefreshCw];
const SCENARIO_ICONS = [Users2, LifeBuoy, Megaphone];
const SECURITY_ICONS = [ShieldCheck, LockKeyhole, Network, KeyRound, ScrollText, CheckCircle2];

const NAV_ITEMS = [
  { href: '#features', key: 'features' },
  { href: '#how', key: 'how' },
  { href: '#scenarios', key: 'scenarios' },
] as const;

type LabelValue = { label: string; value: string };
type TitleDesc = { title: string; description: string };
type FeatureCard = { title: string; points: string[] };

export async function generateMetadata({
  params,
}: {
  params: Promise<{ locale: string }>;
}): Promise<Metadata> {
  const { locale } = await params;
  const t = await getTranslations({ locale, namespace: 'commands' });
  return {
    title: t('meta.title'),
    description: t('meta.description'),
  };
}

export default async function CommandsPage({
  params,
}: {
  params: Promise<{ locale: string }>;
}) {
  const { locale } = await params;
  setRequestLocale(locale);
  const t = await getTranslations('commands');

  const highlights = t.raw('highlights') as LabelValue[];
  const featureCards = t.raw('features.cards') as FeatureCard[];
  const steps = t.raw('how.steps') as TitleDesc[];
  const scenarios = t.raw('scenarios.items') as TitleDesc[];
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

          <Link
            href="/login"
            className="inline-flex h-9 items-center justify-center rounded-lg bg-[#2563EB] px-4 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]"
          >
            {t('loginConsole')}
          </Link>
        </div>
      </header>

      <section className="relative overflow-hidden bg-gradient-to-b from-white to-[#F1F5F9]">
        <div className="mx-auto max-w-7xl px-5 py-16 text-center sm:px-6 lg:px-8 lg:py-24">
          <div className="mx-auto inline-flex items-center gap-2 rounded-full border border-[#2563EB]/20 bg-[#2563EB]/5 px-4 py-1.5 text-xs font-semibold text-[#2563EB]">
            {t('hero.eyebrow')}
          </div>
          <h1 className="mx-auto mt-6 max-w-3xl text-3xl font-bold leading-tight tracking-tight sm:text-4xl lg:text-5xl">
            {t('hero.title')}
          </h1>
          <p className="mx-auto mt-5 max-w-2xl text-base leading-7 text-slate-600 sm:text-lg">
            {t('hero.subtitle')}
          </p>
          <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <Link
              href="/login"
              className="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-[#2563EB] px-6 text-sm font-semibold text-white shadow-sm transition hover:bg-[#1D4ED8]"
            >
              {t('hero.primaryCta')}
              <ArrowRight className="h-4 w-4" />
            </Link>
            <Link
              href="/upgrade"
              className="inline-flex h-11 items-center justify-center gap-2 rounded-lg border border-slate-300 bg-white px-6 text-sm font-semibold text-slate-700 transition hover:border-slate-400"
            >
              {t('hero.secondaryCta')}
            </Link>
          </div>
        </div>
      </section>

      <section className="bg-white">
        <div className="mx-auto grid max-w-7xl gap-5 px-5 py-14 sm:px-6 lg:grid-cols-3 lg:px-8">
          {highlights.map((item, i) => {
            const Icon = HIGHLIGHT_ICONS[i] ?? Terminal;
            return (
              <div
                key={item.label}
                className="flex items-start gap-4 rounded-xl border border-slate-200 bg-[#F8FAFC] p-5"
              >
                <div className="flex h-11 w-11 flex-shrink-0 items-center justify-center rounded-lg bg-[#229ED9]/10 text-[#229ED9]">
                  <Icon className="h-5 w-5" />
                </div>
                <div>
                  <div className="text-sm font-semibold text-slate-900">{item.label}</div>
                  <p className="mt-1 text-sm leading-6 text-slate-600">{item.value}</p>
                </div>
              </div>
            );
          })}
        </div>
      </section>

      <section id="features" className="bg-[#F8FAFC]">
        <div className="mx-auto max-w-7xl px-5 py-16 sm:px-6 lg:px-8">
          <div className="mx-auto max-w-2xl text-center">
            <h2 className="text-2xl font-bold sm:text-3xl">{t('features.title')}</h2>
            <p className="mt-3 text-sm leading-7 text-slate-600">{t('features.intro')}</p>
          </div>
          <div className="mt-10 grid gap-5 lg:grid-cols-3">
            {featureCards.map((card, i) => {
              const Icon = FEATURE_ICONS[i] ?? Library;
              return (
                <div
                  key={card.title}
                  className="flex flex-col rounded-2xl border border-slate-200 bg-white p-6 shadow-sm"
                >
                  <div className="flex h-11 w-11 items-center justify-center rounded-lg bg-[#2563EB]/10 text-[#2563EB]">
                    <Icon className="h-5 w-5" />
                  </div>
                  <h3 className="mt-4 text-lg font-semibold text-slate-900">{card.title}</h3>
                  <ul className="mt-4 space-y-2.5">
                    {card.points.map((point) => (
                      <li key={point} className="flex items-start gap-2 text-sm leading-6 text-slate-600">
                        <CheckCircle2 className="mt-0.5 h-4 w-4 flex-shrink-0 text-[#2563EB]" />
                        <span>{point}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              );
            })}
          </div>
        </div>
      </section>

      <section id="how" className="bg-white">
        <div className="mx-auto max-w-7xl px-5 py-16 sm:px-6 lg:px-8">
          <div className="mx-auto max-w-2xl text-center">
            <h2 className="text-2xl font-bold sm:text-3xl">{t('how.title')}</h2>
          </div>
          <div className="mt-10 grid gap-6 md:grid-cols-3">
            {steps.map((step, i) => {
              const Icon = STEP_ICONS[i] ?? Bot;
              return (
                <div key={step.title} className="relative rounded-2xl border border-slate-200 bg-[#F8FAFC] p-6">
                  <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-[#229ED9] text-white">
                    <Icon className="h-5 w-5" />
                  </div>
                  <div className="mt-4 text-xs font-bold uppercase tracking-wide text-[#229ED9]">
                    {String(i + 1).padStart(2, '0')}
                  </div>
                  <h3 className="mt-1 text-lg font-semibold text-slate-900">{step.title}</h3>
                  <p className="mt-2 text-sm leading-6 text-slate-600">{step.description}</p>
                </div>
              );
            })}
          </div>
        </div>
      </section>

      <section id="scenarios" className="bg-[#F8FAFC]">
        <div className="mx-auto max-w-7xl px-5 py-16 sm:px-6 lg:px-8">
          <div className="mx-auto max-w-2xl text-center">
            <h2 className="text-2xl font-bold sm:text-3xl">{t('scenarios.title')}</h2>
          </div>
          <div className="mt-10 grid gap-5 md:grid-cols-3">
            {scenarios.map((item, i) => {
              const Icon = SCENARIO_ICONS[i] ?? Users2;
              return (
                <div key={item.title} className="rounded-2xl border border-slate-200 bg-white p-6">
                  <div className="flex h-11 w-11 items-center justify-center rounded-lg bg-[#229ED9]/10 text-[#229ED9]">
                    <Icon className="h-5 w-5" />
                  </div>
                  <h3 className="mt-4 text-lg font-semibold text-slate-900">{item.title}</h3>
                  <p className="mt-2 text-sm leading-6 text-slate-600">{item.description}</p>
                </div>
              );
            })}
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
