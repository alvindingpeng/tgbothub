import { getRequestConfig } from 'next-intl/server';
import { hasLocale } from 'next-intl';
import { routing, defaultLocale } from './routing';

type Messages = Record<string, unknown>;

/**
 * 深合并：以默认语言（英文）为基底，用目标语言覆盖。
 * 作用是「渐进式翻译回退」——任一语言包缺失某个 key 时自动回退英文，
 * 既不会渲染出裸 key，也允许语言包分批补齐 / 后续新增语种时留空。
 */
function deepMerge(base: Messages, override: Messages): Messages {
  const out: Messages = { ...base };
  for (const [key, value] of Object.entries(override)) {
    const prev = out[key];
    if (
      value &&
      typeof value === 'object' &&
      !Array.isArray(value) &&
      prev &&
      typeof prev === 'object' &&
      !Array.isArray(prev)
    ) {
      out[key] = deepMerge(prev as Messages, value as Messages);
    } else {
      out[key] = value;
    }
  }
  return out;
}

async function loadMessages(locale: string): Promise<Messages> {
  return (await import(`../messages/${locale}.json`)).default as Messages;
}

export default getRequestConfig(async ({ requestLocale }) => {
  const requested = await requestLocale;
  const locale = hasLocale(routing.locales, requested) ? requested : defaultLocale;

  const baseMessages = await loadMessages(defaultLocale);
  const messages =
    locale === defaultLocale ? baseMessages : deepMerge(baseMessages, await loadMessages(locale));

  return {
    locale,
    messages,
    // 时区统一由用户「基准时区」功能控制，这里仅给出渲染兜底
    timeZone: 'Asia/Shanghai',
    onError() {
      // 缺失 key 已由 deepMerge 回退英文，无需噪声日志
    },
    getMessageFallback({ key }) {
      return key;
    },
  };
});
