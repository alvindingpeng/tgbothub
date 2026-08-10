'use client';

import { useEffect, useState } from 'react';
import { useTranslations } from 'next-intl';
import { Image as ImageIcon, Video as VideoIcon, Paperclip, Plus, Trash2, Type } from 'lucide-react';

export interface RichMediaItem {
  type: 'image' | 'video' | 'file';
  url: string;
  caption: string;
}

export interface RichMediaValue {
  text: string;
  media: RichMediaItem[];
}

interface RichMediaEditorProps {
  value: string;
  onChange: (json: string) => void;
  placeholder?: string;
}

// 把任意旧值（HTML / 纯文本）转成结构化对象
function parseValue(value: string): RichMediaValue {
  const trimmed = (value || '').trim();
  if (!trimmed) return { text: '', media: [] };
  try {
    const obj = JSON.parse(trimmed);
    if (obj && typeof obj === 'object' && ('text' in obj || 'media' in obj)) {
      return {
        text: typeof obj.text === 'string' ? obj.text : '',
        media: Array.isArray(obj.media)
          ? obj.media
              .filter((m: any) => m && typeof m.url === 'string' && m.url.trim())
              .map((m: any) => ({
                type: m.type === 'video' ? 'video' : m.type === 'file' ? 'file' : 'image',
                url: String(m.url),
                caption: typeof m.caption === 'string' ? m.caption : '',
              }))
          : [],
      };
    }
  } catch {
    // 非 JSON：旧版 HTML 或纯文本，去掉标签后作为文本
  }
  const text = trimmed
    .replace(/<br\s*\/?>/gi, '\n')
    .replace(/<[^>]+>/g, '')
    .replace(/&nbsp;/gi, ' ')
    .trim();
  return { text, media: [] };
}

export default function RichMediaEditor({ value, onChange, placeholder }: RichMediaEditorProps) {
  const t = useTranslations('editor');
  const tc = useTranslations('common');
  const [data, setData] = useState<RichMediaValue>(() => parseValue(value));

  // 外部 value 变化（如切换命令实例）时同步
  useEffect(() => {
    setData(parseValue(value));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [value]);

  function emit(next: RichMediaValue) {
    setData(next);
    onChange(JSON.stringify(next));
  }

  function addMedia(type: RichMediaItem['type']) {
    emit({ ...data, media: [...data.media, { type, url: '', caption: '' }] });
  }

  function updateMedia(idx: number, patch: Partial<RichMediaItem>) {
    const media = data.media.map((m, i) => (i === idx ? { ...m, ...patch } : m));
    emit({ ...data, media });
  }

  function removeMedia(idx: number) {
    emit({ ...data, media: data.media.filter((_, i) => i !== idx) });
  }

  const typeLabel: Record<RichMediaItem['type'], string> = {
    image: t('mediaImage'),
    video: t('mediaVideo'),
    file: t('mediaFile'),
  };

  return (
    <div className="rounded-md border border-border bg-card">
      {/* 文本区 */}
      <div className="p-2.5 border-b border-border">
        <div className="flex items-center gap-1.5 text-[11px] text-text-muted mb-1.5">
          <Type size={13} /> {t('textContent')}
        </div>
        <textarea
          value={data.text}
          onChange={(e) => emit({ ...data, text: e.target.value })}
          rows={3}
          placeholder={placeholder || t('textPlaceholder')}
          className="w-full px-2 py-1.5 text-xs rounded border border-border bg-background focus:outline-none focus:border-accent resize-y"
        />
      </div>

      {/* 媒体区 */}
      <div className="p-2.5 space-y-2">
        <div className="flex items-center justify-between">
          <span className="text-[11px] text-text-muted">{t('mediaSection')}</span>
        </div>

        {data.media.length === 0 && (
          <div className="text-[11px] text-text-muted/70 text-center py-2 border border-dashed border-border rounded">
            {t('noMedia')}
          </div>
        )}

        {data.media.map((m, idx) => (
          <div key={idx} className="rounded border border-border bg-background p-2 space-y-1.5">
            <div className="flex items-center gap-2">
              <span className="text-[10px] px-1.5 py-0.5 rounded bg-accent/10 text-accent font-medium">
                {typeLabel[m.type]}
              </span>
              <input
                value={m.url}
                onChange={(e) => updateMedia(idx, { url: e.target.value })}
                placeholder={t('urlPlaceholder')}
                className="flex-1 px-2 py-1 text-xs rounded border border-border bg-card focus:outline-none focus:border-accent font-mono"
              />
              <button
                type="button"
                onClick={() => removeMedia(idx)}
                className="p-1 rounded text-red-500 hover:bg-red-500/10"
                title={tc('delete')}
              >
                <Trash2 size={14} />
              </button>
            </div>
            <input
              value={m.caption}
              onChange={(e) => updateMedia(idx, { caption: e.target.value })}
              placeholder={t('captionPlaceholder')}
              className="w-full px-2 py-1 text-xs rounded border border-border bg-card focus:outline-none focus:border-accent"
            />
          </div>
        ))}

        <div className="flex flex-wrap gap-2 pt-0.5">
          <button
            type="button"
            onClick={() => addMedia('image')}
            className="flex items-center gap-1 px-2 py-1 text-[11px] rounded border border-border hover:border-accent hover:text-accent transition-colors"
          >
            <ImageIcon size={13} /> {t('addImage')}
          </button>
          <button
            type="button"
            onClick={() => addMedia('video')}
            className="flex items-center gap-1 px-2 py-1 text-[11px] rounded border border-border hover:border-accent hover:text-accent transition-colors"
          >
            <VideoIcon size={13} /> {t('addVideo')}
          </button>
          <button
            type="button"
            onClick={() => addMedia('file')}
            className="flex items-center gap-1 px-2 py-1 text-[11px] rounded border border-border hover:border-accent hover:text-accent transition-colors"
          >
            <Paperclip size={13} /> {t('addFile')}
          </button>
        </div>
      </div>

      <div className="px-2.5 pb-2 text-[10px] text-text-muted/70 flex items-center gap-1">
        <Plus size={11} /> {t('sendHint')}
      </div>
    </div>
  );
}
