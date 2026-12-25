'use client';

import type { InteractionMenuButton } from '@/lib/types';

type Props = {
  value: InteractionMenuButton;
  onChange: (mb: InteractionMenuButton) => void;
  tr: (key: string, values?: Record<string, string | number>) => string;
};

export default function MenuButtonEditor({ value, onChange, tr }: Props) {
  const setType = (type: string) =>
    onChange({ ...value, type: type as InteractionMenuButton['type'] });
  const setText = (text: string) => onChange({ ...value, text });
  const setUrl = (url: string) => onChange({ ...value, web_app_url: url });

  return (
    <div className="mx-auto max-w-2xl space-y-5">
      <div>
        <h2 className="text-sm font-semibold text-zinc-800 dark:text-zinc-100">{tr('menuButtonTitle')}</h2>
        <p className="mt-1 text-xs text-zinc-500">{tr('menuButtonHint')}</p>
      </div>

      <div className="space-y-1.5">
        <label className="text-xs font-medium text-zinc-600 dark:text-zinc-300">{tr('menuButtonType')}</label>
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
          {[
            { v: 'commands', l: tr('menuButtonTypeCommands') },
            { v: 'web_app', l: tr('menuButtonTypeWebApp') },
            { v: 'default', l: tr('menuButtonTypeDefault') },
          ].map((opt) => (
            <button
              key={opt.v}
              type="button"
              onClick={() => setType(opt.v)}
              className={`rounded-md border px-3 py-2 text-xs font-medium transition-colors ${
                value.type === opt.v
                  ? 'border-indigo-500 bg-indigo-50 text-indigo-600 dark:bg-indigo-950 dark:text-indigo-300'
                  : 'border-zinc-200 text-zinc-600 hover:bg-zinc-50 dark:border-zinc-700 dark:text-zinc-300 dark:hover:bg-zinc-800'
              }`}
            >
              {opt.l}
            </button>
          ))}
        </div>
      </div>

      {value.type === 'web_app' && (
        <>
          <div className="space-y-1.5">
            <label className="text-xs font-medium text-zinc-600 dark:text-zinc-300">{tr('menuButtonText')}</label>
            <input
              type="text"
              value={value.text}
              maxLength={16}
              onChange={(e) => setText(e.target.value)}
              placeholder={tr('menuButtonTextPlaceholder')}
              className="w-full rounded-md border border-zinc-200 px-3 py-1.5 text-xs text-zinc-800 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-100"
            />
            <p className="text-[11px] text-zinc-400">{tr('menuButtonTextHint')}</p>
          </div>
          <div className="space-y-1.5">
            <label className="text-xs font-medium text-zinc-600 dark:text-zinc-300">{tr('menuButtonUrl')}</label>
            <input
              type="url"
              value={value.web_app_url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder={tr('menuButtonUrlPlaceholder')}
              className="w-full rounded-md border border-zinc-200 px-3 py-1.5 text-xs text-zinc-800 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-100"
            />
          </div>
        </>
      )}

      {value.type === 'default' && (
        <p className="rounded-md border border-zinc-200 bg-zinc-50 px-3 py-2 text-[11px] leading-relaxed text-zinc-500 dark:border-zinc-800 dark:bg-zinc-900/60">
          {tr('menuButtonDefaultHint')}
        </p>
      )}

      {value.type === 'commands' && (
        <p className="rounded-md border border-zinc-200 bg-zinc-50 px-3 py-2 text-[11px] leading-relaxed text-zinc-500 dark:border-zinc-800 dark:bg-zinc-900/60">
          {tr('menuButtonCommandsHint')}
        </p>
      )}
    </div>
  );
}
