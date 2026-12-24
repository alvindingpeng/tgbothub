import Image from 'next/image';
import { getTranslations, setRequestLocale } from 'next-intl/server';
import {
  Activity, ArrowRight, ArrowUpRight, Blocks, Bot, Check, ChevronRight,
  Code2, Gauge, KeyRound, LockKeyhole, Network, Radio, ShieldCheck,
  Sparkles, Users2, Webhook, Workflow,
} from 'lucide-react';
import { Link } from '@/i18n/navigation';
import LangDropdown from '@/components/layout/LangDropdown';
import LandingReveal from '@/components/marketing/LandingReveal';
import SkillStoreSection from '@/components/SkillStoreSection';

type TitleDesc = { title: string; description: string };
type LabelValue = { label: string; value: string };
type PlanItem = { name: string; price: string; description: string; items: string[]; highlight?: boolean };

const NAV_ITEMS = [
  { href: '#store', key: 'store' },
  { href: '#features', key: 'features' },
  { href: '#how', key: 'how' },
  { href: '#developer', key: 'developer' },
  { href: '#plans', key: 'plans' },
] as const;

const VALUE_ICONS = [Blocks, Workflow, Sparkles, Gauge, LockKeyhole, Activity, Network];
const CAPABILITY_ICONS = [Bot, Workflow, Radio, Sparkles, Webhook, Network];

const API_SNIPPET = `curl -X POST https://your-domain/api/public/messages \\
  -H "X-API-Key: tbh_sk_xxx" \\
  -H "Content-Type: application/json" \\
  -d '{"bot_id":"...","chat_id":-100123,
       "text":"<b>Order shipped</b>"}'`;

export default async function HomePage({ params }: { params: Promise<{ locale: string }> }) {
  const { locale } = await params;
  setRequestLocale(locale);
  const t = await getTranslations('home');
  const highlights = t.raw('highlights') as LabelValue[];
  const valueItems = t.raw('value.items') as TitleDesc[];
  const capabilityItems = t.raw('capabilities.items') as TitleDesc[];
  const steps = t.raw('how.steps') as TitleDesc[];
  const scenarios = t.raw('scenarios.items') as TitleDesc[];
  const apiPoints = t.raw('developer.apiPoints') as string[];
  const webhookPoints = t.raw('developer.webhookPoints') as string[];
  const plans = t.raw('plans.items') as PlanItem[];
  const securityItems = t.raw('security.items') as string[];

  return (
    <main className="marketing-page min-h-[100dvh] overflow-hidden bg-[#07100f] text-[#e8f0ed]">
      <header className="sticky top-0 z-30 border-b border-white/10 bg-[#07100f]/88 backdrop-blur-xl">
        <div className="mx-auto flex h-[72px] max-w-[1400px] items-center justify-between px-4 sm:px-6 lg:px-10">
          <Link href="/" className="group flex items-center gap-3" aria-label="TelegramBotHub">
            <span className="grid h-10 w-10 place-items-center rounded-[14px] border border-[#75d8c0]/30 bg-[#0d2420] text-[#75d8c0] transition group-hover:border-[#75d8c0]/60">
              <Bot className="h-5 w-5" strokeWidth={1.8} />
            </span>
            <span className="text-[15px] font-semibold tracking-[-0.02em] text-white">TelegramBotHub</span>
          </Link>

          <nav className="hidden items-center gap-7 text-[13px] text-[#9caeaa] lg:flex" aria-label="Primary">
            {NAV_ITEMS.map((item) => (
              <a key={item.key} href={item.href} className="whitespace-nowrap transition hover:text-white">
                {t(`nav.${item.key}`)}
              </a>
            ))}
          </nav>

          <div className="flex items-center gap-2 sm:gap-3">
            <LangDropdown />
            <Link href="/login" className="marketing-button marketing-button-primary hidden sm:inline-flex">
              {t('loginConsole')} <ArrowRight className="h-4 w-4" />
            </Link>
            <Link href="/login" aria-label={t('loginConsole')} className="grid h-10 w-10 place-items-center rounded-full bg-[#75d8c0] text-[#07100f] sm:hidden">
              <ArrowRight className="h-4 w-4" />
            </Link>
          </div>
        </div>
      </header>

      <section className="relative min-h-[calc(100dvh-72px)] border-b border-white/10">
        <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_76%_28%,rgba(59,161,138,0.16),transparent_32%)]" />
        <div className="mx-auto grid min-h-[calc(100dvh-72px)] max-w-[1400px] items-center gap-10 px-4 py-12 sm:px-6 lg:grid-cols-[0.88fr_1.12fr] lg:px-10 lg:py-16">
          <LandingReveal className="relative z-10 max-w-[650px]">
            <p className="mb-5 flex items-center gap-2 text-xs font-medium tracking-[0.14em] text-[#75d8c0] uppercase">
              <Activity className="h-4 w-4" /> {t('hero.badge')}
            </p>
            <h1 className="max-w-[14ch] text-[clamp(2.75rem,4.5vw,4.6rem)] font-semibold leading-[0.98] tracking-[-0.055em] text-white">
              {t('hero.title')}
            </h1>
            <p className="mt-6 max-w-[58ch] text-base leading-7 text-[#a9b8b4] lg:text-lg">{t('hero.desc')}</p>
            <div className="mt-8 flex flex-col gap-3 sm:flex-row">
              <Link href="/login" className="marketing-button marketing-button-primary">
                {t('hero.ctaPrimary')} <ArrowRight className="h-4 w-4" />
              </Link>
              <a href="#store" className="marketing-button marketing-button-secondary">{t('hero.ctaSecondary')}</a>
            </div>
          </LandingReveal>

          <LandingReveal delay={120} className="relative min-h-[360px] lg:min-h-[620px]">
            <div className="absolute inset-0 overflow-hidden rounded-[28px] border border-white/10 bg-[#0b1514] shadow-[0_40px_100px_rgba(0,0,0,0.35)]">
              <Image
                src="/marketing/platform-orchestration.webp"
                alt={t('capabilities.heading')}
                fill
                priority
                sizes="(max-width: 1024px) 100vw, 56vw"
                className="object-cover object-center"
              />
              <div className="absolute inset-0 bg-gradient-to-t from-[#07100f]/70 via-transparent to-transparent" />
              <div className="absolute bottom-5 left-5 right-5 flex items-center justify-between rounded-[16px] border border-white/10 bg-[#07100f]/75 p-4 backdrop-blur-md">
                <div>
                  <div className="text-sm font-semibold text-white">{t('capabilities.heading')}</div>
                  <div className="mt-1 text-xs text-[#9caeaa]">Trigger / Condition / Action</div>
                </div>
                <span className="flex items-center gap-2 text-xs font-medium text-[#75d8c0]"><span className="h-2 w-2 rounded-full bg-[#75d8c0]" />{t('demo.running')}</span>
              </div>
            </div>
          </LandingReveal>
        </div>
      </section>

      <section id="value" className="border-b border-white/10">
        <div className="mx-auto grid max-w-[1400px] gap-px bg-white/10 sm:grid-cols-3">
          {highlights.map((item) => (
            <div key={item.label} className="bg-[#07100f] px-6 py-7 lg:px-10">
              <div className="text-lg font-semibold tracking-[-0.02em] text-white">{item.value}</div>
              <div className="mt-1 text-sm text-[#82948f]">{item.label}</div>
            </div>
          ))}
        </div>
      </section>

      <section id="features" className="marketing-section">
        <div className="marketing-container">
          <LandingReveal className="max-w-3xl">
            <h2 className="marketing-heading">{t('value.heading')}</h2>
            <p className="marketing-copy mt-5">{t('value.summary')}</p>
          </LandingReveal>
          <div className="mt-14 grid gap-4 md:grid-cols-2 lg:grid-cols-12">
            {valueItems.map((item, index) => {
              const Icon = VALUE_ICONS[index] ?? Blocks;
              const spans = ['lg:col-span-7', 'lg:col-span-5', 'lg:col-span-4', 'lg:col-span-4', 'lg:col-span-4', 'lg:col-span-5', 'lg:col-span-7'];
              return (
                <LandingReveal key={item.title} delay={(index % 3) * 70} className={`${spans[index]} group rounded-[20px] border border-white/10 bg-[#0b1614] p-6 transition hover:-translate-y-1 hover:border-[#75d8c0]/35 lg:p-8`}>
                  <Icon className="h-6 w-6 text-[#75d8c0]" strokeWidth={1.6} />
                  <h3 className="mt-10 max-w-[24ch] text-xl font-semibold tracking-[-0.025em] text-white">{item.title}</h3>
                  <p className="mt-3 max-w-[58ch] text-sm leading-6 text-[#91a29e]">{item.description}</p>
                </LandingReveal>
              );
            })}
          </div>
        </div>
      </section>

      <section id="store" className="marketing-section border-y border-white/10 bg-[#091311]">
        <div className="marketing-container">
          <LandingReveal className="max-w-3xl">
            <p className="marketing-kicker">{t('store.eyebrow')}</p>
            <h2 className="marketing-heading mt-4">{t('store.heading')}</h2>
            <p className="marketing-copy mt-5">{t('store.desc')}</p>
          </LandingReveal>
          <div className="marketing-store mt-10 rounded-[24px] border border-white/10 bg-[#0d1917] p-3 sm:p-5 lg:p-7">
            <SkillStoreSection />
          </div>
        </div>
      </section>

      <section className="marketing-section">
        <div className="marketing-container grid gap-14 lg:grid-cols-[0.72fr_1.28fr]">
          <LandingReveal className="lg:sticky lg:top-28 lg:self-start">
            <h2 className="marketing-heading">{t('capabilities.heading')}</h2>
            <p className="marketing-copy mt-5">{t('capabilities.desc')}</p>
          </LandingReveal>
          <div className="grid gap-px overflow-hidden rounded-[20px] border border-white/10 bg-white/10 sm:grid-cols-2">
            {capabilityItems.map((item, index) => {
              const Icon = CAPABILITY_ICONS[index] ?? Bot;
              return (
                <LandingReveal key={item.title} delay={(index % 2) * 80} className="bg-[#0a1413] p-6 lg:p-8">
                  <Icon className="h-5 w-5 text-[#75d8c0]" strokeWidth={1.7} />
                  <h3 className="mt-12 text-lg font-semibold text-white">{item.title}</h3>
                  <p className="mt-3 text-sm leading-6 text-[#91a29e]">{item.description}</p>
                </LandingReveal>
              );
            })}
          </div>
        </div>
      </section>

      <section id="how" className="marketing-section border-y border-white/10 bg-[#091311]">
        <div className="marketing-container">
          <LandingReveal className="max-w-3xl"><h2 className="marketing-heading">{t('how.heading')}</h2></LandingReveal>
          <div className="mt-14 grid gap-8 lg:grid-cols-4">
            {steps.map((step, index) => (
              <LandingReveal key={step.title} delay={index * 70} className="relative border-l border-[#75d8c0]/30 pl-6">
                <h3 className="text-xl font-semibold tracking-[-0.02em] text-white">{step.title}</h3>
                <p className="mt-3 text-sm leading-6 text-[#91a29e]">{step.description}</p>
              </LandingReveal>
            ))}
          </div>
          <div id="scenarios" className="mt-20 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {scenarios.map((scenario) => (
              <div key={scenario.title} className="rounded-[16px] border border-white/10 bg-[#0d1917] p-5">
                <h3 className="font-semibold text-white">{scenario.title}</h3>
                <p className="mt-2 text-sm leading-6 text-[#82948f]">{scenario.description}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section id="developer" className="marketing-section">
        <div className="marketing-container grid gap-10 lg:grid-cols-2 lg:items-center">
          <LandingReveal>
            <p className="marketing-kicker">{t('developer.eyebrow')}</p>
            <h2 className="marketing-heading mt-4">{t('developer.heading')}</h2>
            <p className="marketing-copy mt-5">{t('developer.desc')}</p>
            <div className="mt-8 grid gap-5 sm:grid-cols-2">
              <div><Code2 className="h-5 w-5 text-[#75d8c0]" /><h3 className="mt-4 font-semibold text-white">{t('developer.apiTitle')}</h3><p className="mt-2 text-sm leading-6 text-[#82948f]">{apiPoints[0]}</p></div>
              <div><Webhook className="h-5 w-5 text-[#75d8c0]" /><h3 className="mt-4 font-semibold text-white">{t('developer.webhookTitle')}</h3><p className="mt-2 text-sm leading-6 text-[#82948f]">{webhookPoints[0]}</p></div>
            </div>
            <a href="/docs/open-api.html" target="_blank" rel="noreferrer" className="marketing-button marketing-button-secondary mt-8">
              {t('developer.docsBtn')} <ArrowUpRight className="h-4 w-4" />
            </a>
          </LandingReveal>
          <LandingReveal delay={100} className="overflow-hidden rounded-[24px] border border-white/10 bg-[#0c1715] shadow-[0_35px_80px_rgba(0,0,0,0.28)]">
            <div className="flex items-center gap-2 border-b border-white/10 px-5 py-4 text-xs text-[#82948f]"><KeyRound className="h-4 w-4 text-[#75d8c0]" /> Scoped API access</div>
            <pre tabIndex={0} className="overflow-x-auto p-5 text-[12px] leading-7 text-[#c5d5d0] sm:p-7">{API_SNIPPET}</pre>
          </LandingReveal>
        </div>
      </section>

      <section id="plans" className="marketing-section border-y border-white/10 bg-[#091311]">
        <div className="marketing-container">
          <LandingReveal className="max-w-3xl">
            <h2 className="marketing-heading">{t('plans.heading')}</h2>
            <p className="marketing-copy mt-5">{t('plans.desc')}</p>
          </LandingReveal>
          <div className="mt-14 grid gap-4 lg:grid-cols-[0.9fr_1.15fr_0.9fr] lg:items-start">
            {plans.map((plan, index) => (
              <LandingReveal key={plan.name} delay={index * 70} className={`rounded-[20px] border p-6 lg:p-8 ${plan.highlight ? 'border-[#75d8c0]/55 bg-[#10231f] lg:-translate-y-4' : 'border-white/10 bg-[#0b1614]'}`}>
                <div className="flex items-center justify-between gap-4"><h3 className="text-lg font-semibold text-white">{plan.name}</h3>{plan.highlight && <span className="text-xs font-medium text-[#75d8c0]">{t('plans.recommended')}</span>}</div>
                <div className="mt-7 text-3xl font-semibold tracking-[-0.04em] text-white">{plan.price}</div>
                <p className="mt-3 min-h-12 text-sm leading-6 text-[#91a29e]">{plan.description}</p>
                <div className="mt-7 space-y-3">{plan.items.map((item) => <div key={item} className="flex gap-3 text-sm text-[#b3c0bc]"><Check className="mt-0.5 h-4 w-4 shrink-0 text-[#75d8c0]" />{item}</div>)}</div>
                <Link href="/login" className={`marketing-button mt-8 w-full ${plan.highlight ? 'marketing-button-primary' : 'marketing-button-secondary'}`}>{t('plans.choose', { name: plan.name })}<ChevronRight className="h-4 w-4" /></Link>
              </LandingReveal>
            ))}
          </div>
        </div>
      </section>

      <section id="diff" className="marketing-section">
        <div className="marketing-container grid gap-10 lg:grid-cols-[1.05fr_0.95fr] lg:items-center">
          <LandingReveal>
            <p className="marketing-kicker">{t('security.eyebrow')}</p>
            <h2 className="marketing-heading mt-4">{t('security.heading')}</h2>
            <p className="marketing-copy mt-5">{t('security.desc')}</p>
          </LandingReveal>
          <div className="grid gap-px overflow-hidden rounded-[20px] border border-white/10 bg-white/10 sm:grid-cols-2">
            {securityItems.map((item, index) => (
              <div key={item} className="flex gap-3 bg-[#0a1413] p-5 text-sm leading-6 text-[#b3c0bc]">
                {index % 2 ? <ShieldCheck className="mt-0.5 h-5 w-5 shrink-0 text-[#75d8c0]" /> : <LockKeyhole className="mt-0.5 h-5 w-5 shrink-0 text-[#75d8c0]" />}{item}
              </div>
            ))}
          </div>
        </div>
      </section>

      <section className="border-t border-white/10 px-4 py-20 sm:px-6 lg:px-10 lg:py-28">
        <LandingReveal className="mx-auto flex max-w-[1400px] flex-col items-start justify-between gap-8 rounded-[28px] border border-[#75d8c0]/25 bg-[#10231f] p-7 sm:p-10 lg:flex-row lg:items-center lg:p-14">
          <div><h2 className="max-w-3xl text-3xl font-semibold tracking-[-0.04em] text-white sm:text-5xl">{t('cta.heading')}</h2><p className="mt-4 text-[#9caeaa]">{t('cta.desc')}</p></div>
          <Link href="/login" className="marketing-button marketing-button-primary shrink-0">{t('cta.primary')}<ArrowRight className="h-4 w-4" /></Link>
        </LandingReveal>
      </section>

      <footer className="border-t border-white/10">
        <div className="mx-auto flex max-w-[1400px] flex-col gap-4 px-4 py-8 text-sm text-[#71827d] sm:px-6 md:flex-row md:items-center md:justify-between lg:px-10">
          <span>{t('footer.brand')} · v{process.env.NEXT_PUBLIC_APP_VERSION || 'dev'}</span><Link href="/login" className="font-medium text-[#75d8c0]">{t('loginConsole')}</Link>
        </div>
      </footer>
    </main>
  );
}
