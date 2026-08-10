'use client';

import { useEffect, useRef } from 'react';
import { useTranslations } from 'next-intl';

interface RichContentEditorProps {
  value: string;
  onChange: (html: string) => void;
  placeholder?: string;
  height?: number;
}

/** 字体名不翻译的条目直接给 label；需要本地化的给 key（对应 editor.fonts.<key>）。 */
const FONTS: { key?: string; label?: string; value: string }[] = [
  { key: 'default', value: '' },
  { key: 'songti', value: "'SimSun','Songti SC',serif" },
  { key: 'heiti', value: "'SimHei','Heiti SC',sans-serif" },
  { key: 'yahei', value: "'Microsoft YaHei','PingFang SC',sans-serif" },
  { key: 'kaiti', value: "'KaiTi','Kaiti SC',serif" },
  { label: 'Arial', value: 'Arial, sans-serif' },
  { label: 'Georgia', value: 'Georgia, serif' },
  { label: 'Courier New', value: "'Courier New', monospace" },
];

const SIZES = [
  { label: '12px', value: '12px' },
  { label: '14px', value: '14px' },
  { label: '16px', value: '16px' },
  { label: '18px', value: '18px' },
  { label: '20px', value: '20px' },
  { label: '24px', value: '24px' },
  { label: '28px', value: '28px' },
  { label: '32px', value: '32px' },
  { label: '48px', value: '48px' },
];

export default function RichContentEditor({ value, onChange, placeholder, height = 280 }: RichContentEditorProps) {
  const t = useTranslations('editor');
  const ref = useRef<HTMLDivElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  // 缓存编辑区当前的选区，工具栏/文件选择会抢走焦点导致选区丢失，插入图片依赖它
  const savedRange = useRef<Range | null>(null);

  // 外部值变化且编辑区未聚焦时同步，避免输入时光标跳动
  useEffect(() => {
    const el = ref.current;
    if (el && document.activeElement !== el) {
      if (el.innerHTML !== value) {
        el.innerHTML = value || '';
      }
    }
  }, [value]);

  const saveSelection = () => {
    const el = ref.current;
    const sel = window.getSelection();
    if (!el || !sel || sel.rangeCount === 0) return;
    const range = sel.getRangeAt(0);
    if (el.contains(range.commonAncestorContainer)) {
      savedRange.current = range.cloneRange();
    }
  };

  const restoreSelection = () => {
    const el = ref.current;
    if (!el) return;
    el.focus();
    const sel = window.getSelection();
    if (savedRange.current && sel) {
      sel.removeAllRanges();
      sel.addRange(savedRange.current);
    }
  };

  const emit = () => {
    if (ref.current) onChange(ref.current.innerHTML);
  };

  const exec = (cmd: string, arg?: string) => {
    const el = ref.current;
    if (!el) return;
    restoreSelection();
    document.execCommand('styleWithCSS', false, 'true');
    document.execCommand(cmd, false, arg);
    emit();
  };

  const insertImageURL = () => {
    const url = window.prompt(t('imageUrlPrompt'));
    if (url && url.trim()) exec('insertImage', url.trim());
  };

  const insertImageFile = (file: File) => {
    const reader = new FileReader();
    reader.onload = () => {
      // 文件选择对话框会清空编辑区选区，先恢复再插入
      exec('insertImage', reader.result as string);
    };
    reader.readAsDataURL(file);
  };

  const btn = 'px-2 py-1 rounded border border-border bg-tertiary text-xs hover:bg-border-light';
  // 工具栏按钮点击时阻止默认行为，避免 contenteditable 失焦导致选区丢失
  const keepFocus = (e: React.MouseEvent) => e.preventDefault();

  return (
    <div className="border border-border rounded-lg overflow-hidden bg-tertiary">
      {/* 工具栏 */}
      <div className="flex flex-wrap items-center gap-1 p-2 border-b border-border bg-card">
        <select
          className={btn}
          defaultValue=""
          onMouseDown={keepFocus}
          onChange={(e) => {
            if (e.target.value) exec('fontName', e.target.value);
            e.target.value = '';
          }}
        >
          {FONTS.map((f) => (
            <option key={f.key ?? f.label} value={f.value}>
              {f.key ? t('fonts.' + f.key) : f.label}
            </option>
          ))}
        </select>
        <select className={btn} defaultValue="16px" onMouseDown={keepFocus} onChange={(e) => exec('fontSize', e.target.value)}>
          {SIZES.map((s) => (
            <option key={s.value} value={s.value}>
              {s.label}
            </option>
          ))}
        </select>
        <button type="button" className={btn} onMouseDown={keepFocus} onClick={() => exec('bold')}>
          <b>B</b>
        </button>
        <button type="button" className={btn} onMouseDown={keepFocus} onClick={() => exec('italic')}>
          <i>I</i>
        </button>
        <button type="button" className={btn} onMouseDown={keepFocus} onClick={() => exec('underline')}>
          <u>U</u>
        </button>
        <input
          type="color"
          className="w-7 h-7 p-0 border border-border rounded cursor-pointer bg-transparent"
          title={t('textColor')}
          onMouseDown={keepFocus}
          onChange={(e) => exec('foreColor', e.target.value)}
        />
        <input
          type="color"
          className="w-7 h-7 p-0 border border-border rounded cursor-pointer bg-transparent"
          title={t('bgColor')}
          onMouseDown={keepFocus}
          onChange={(e) => exec('hiliteColor', e.target.value)}
        />
        <button type="button" className={btn} onMouseDown={keepFocus} onClick={() => exec('justifyLeft')}>
          ⬅
        </button>
        <button type="button" className={btn} onMouseDown={keepFocus} onClick={() => exec('justifyCenter')}>
          ⬌
        </button>
        <button type="button" className={btn} onMouseDown={keepFocus} onClick={() => exec('justifyRight')}>
          ➡
        </button>
        <button type="button" className={btn} onMouseDown={keepFocus} onClick={insertImageURL} title={t('imageFromUrl')}>
          🌐
        </button>
        <button
          type="button"
          className={btn}
          onMouseDown={(e) => {
            e.preventDefault();
            saveSelection();
          }}
          onClick={() => fileRef.current?.click()}
          title={t('imageFromFile')}
        >
          📁
        </button>
        <input
          ref={fileRef}
          type="file"
          accept="image/*"
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0];
            if (f) insertImageFile(f);
            e.target.value = '';
          }}
        />
        <button type="button" className={btn} onMouseDown={keepFocus} onClick={() => exec('removeFormat')}>
          {t('clearFormat')}
        </button>
      </div>
      {/* 编辑区 */}
      <div
        ref={ref}
        contentEditable
        suppressContentEditableWarning
        className="p-3 overflow-auto text-sm focus:outline-none"
        style={{ minHeight: height, color: '#111', whiteSpace: 'pre-wrap' }}
        data-placeholder={placeholder}
        onInput={emit}
        onKeyUp={saveSelection}
        onMouseUp={saveSelection}
        onSelect={saveSelection}
      />
      <style>{`
        [contenteditable][data-placeholder]:empty:before {
          content: attr(data-placeholder);
          color: #94a3b8;
        }
      `}</style>
    </div>
  );
}
