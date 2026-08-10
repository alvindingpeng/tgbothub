'use client';

import { useRef, useState, useMemo } from 'react';
import {
  Bold,
  Italic,
  Underline,
  Strikethrough,
  Code,
  Link2,
  EyeOff,
  Quote,
  Braces,
} from 'lucide-react';

interface Props {
  value: string;
  onChange: (v: string) => void;
  rows?: number;
  placeholder?: string;
  tr: (key: string, values?: Record<string, string | number>) => string;
}

/** Telegram HTML parse_mode 允许的标签白名单 */
const ALLOWED_TAGS = [
  'b',
  'strong',
  'i',
  'em',
  'u',
  'ins',
  's',
  'strike',
  'del',
  'code',
  'pre',
  'tg-spoiler',
  'blockquote',
];

/**
 * 白名单式净化：先整体转义，再把允许的标签还原回来。
 * 任何未列入白名单的标签都会以纯文本形式显示，杜绝 XSS。
 */
export function sanitizeTelegramHtml(raw: string): string {
  const escaped = raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');

  const tagRe = new RegExp(`&lt;(/?)(${ALLOWED_TAGS.join('|')})&gt;`, 'gi');
  let out = escaped.replace(tagRe, (_m, slash: string, tag: string) => `<${slash}${tag.toLowerCase()}>`);

  // <a href="...">：仅放行 http/https/tg 协议
  out = out.replace(/&lt;a\s+href="([^"]*)"&gt;/gi, (_m, href: string) => {
    const url = href.trim();
    if (!/^(https?:\/\/|tg:\/\/)/i.test(url)) return '';
    const safe = url.replace(/"/g, '&quot;');
    return `<a href="${safe}" target="_blank" rel="noreferrer noopener">`;
  });
  out = out.replace(/&lt;\/a&gt;/gi, '</a>');

  return out.replace(/\n/g, '<br/>');
}

interface ToolItem {
  key: string;
  open: string;
  close: string;
  Icon: typeof Bold;
}

const TOOLS: ToolItem[] = [
  { key: 'rtBold', open: '<b>', close: '</b>', Icon: Bold },
  { key: 'rtItalic', open: '<i>', close: '</i>', Icon: Italic },
  { key: 'rtUnderline', open: '<u>', close: '</u>', Icon: Underline },
  { key: 'rtStrike', open: '<s>', close: '</s>', Icon: Strikethrough },
  { key: 'rtCode', open: '<code>', close: '</code>', Icon: Code },
  { key: 'rtPre', open: '<pre>', close: '</pre>', Icon: Braces },
  { key: 'rtSpoiler', open: '<tg-spoiler>', close: '</tg-spoiler>', Icon: EyeOff },
  { key: 'rtQuote', open: '<blockquote>', close: '</blockquote>', Icon: Quote },
];

export default function RichTextArea({ value, onChange, rows = 4, placeholder, tr }: Props) {
  const ref = useRef<HTMLTextAreaElement>(null);
  const [showPreview, setShowPreview] = useState(true);

  const wrap = (open: string, close: string) => {
    const el = ref.current;
    if (!el) return;
    const start = el.selectionStart ?? value.length;
    const end = el.selectionEnd ?? value.length;
    const selected = value.slice(start, end);
    const next = value.slice(0, start) + open + selected + close + value.slice(end);
    onChange(next);
    // 复位光标：选中内容时保持选中，未选中时把光标停在标签中间
    requestAnimationFrame(() => {
      el.focus();
      const caret = start + open.length;
      el.setSelectionRange(caret, caret + selected.length);
    });
  };

  const insertLink = () => {
    const url = window.prompt(tr('rtLinkPrompt'), 'https://');
    if (!url) return;
    wrap(`<a href="${url.replace(/"/g, '')}">`, '</a>');
  };

  const html = useMemo(() => sanitizeTelegramHtml(value || ''), [value]);

  const btnCls =
    'inline-flex h-6 w-6 items-center justify-center rounded text-zinc-500 hover:bg-zinc-200 hover:text-zinc-800 dark:text-zinc-400 dark:hover:bg-zinc-700 dark:hover:text-zinc-100';

  return (
    <div className="rounded border border-zinc-200 dark:border-zinc-700">
      <div
        role="toolbar"
        aria-label={tr('rtToolbar')}
        className="flex flex-wrap items-center gap-0.5 border-b border-zinc-200 bg-zinc-50 px-1 py-1 dark:border-zinc-700 dark:bg-zinc-800/60"
      >
        {TOOLS.map(({ key, open, close, Icon }) => (
          <button
            key={key}
            type="button"
            title={tr(key)}
            aria-label={tr(key)}
            onClick={() => wrap(open, close)}
            className={btnCls}
          >
            <Icon className="h-3.5 w-3.5" />
          </button>
        ))}
        <button type="button" title={tr('rtLink')} aria-label={tr('rtLink')} onClick={insertLink} className={btnCls}>
          <Link2 className="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          onClick={() => setShowPreview((v) => !v)}
          aria-pressed={showPreview}
          className="ml-auto rounded px-1.5 py-0.5 text-[10px] text-zinc-500 hover:bg-zinc-200 dark:text-zinc-400 dark:hover:bg-zinc-700"
        >
          {showPreview ? tr('rtHidePreview') : tr('rtShowPreview')}
        </button>
      </div>

      <textarea
        ref={ref}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        rows={rows}
        placeholder={placeholder}
        spellCheck={false}
        className="w-full resize-y bg-transparent px-2 py-1.5 font-mono text-xs outline-none dark:text-zinc-100"
      />

      {showPreview && (
        <div className="border-t border-dashed border-zinc-200 px-2 py-1.5 dark:border-zinc-700">
          <div className="mb-1 text-[10px] uppercase tracking-wide text-zinc-400">{tr('rtPreview')}</div>
          {value.trim() ? (
            <div
              className="tg-rich-preview text-xs leading-relaxed text-zinc-700 dark:text-zinc-200"
              dangerouslySetInnerHTML={{ __html: html }}
            />
          ) : (
            <div className="text-[11px] text-zinc-400">{tr('rtPreviewEmpty')}</div>
          )}
        </div>
      )}

      <p className="border-t border-zinc-100 px-2 py-1 text-[10px] leading-relaxed text-zinc-400 dark:border-zinc-800">
        {tr('rtHint')}
      </p>
    </div>
  );
}
