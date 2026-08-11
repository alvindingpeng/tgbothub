'use client';

import { useEffect } from 'react';

export default function ErrorBoundary({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  useEffect(() => {
    fetch('/api/client-errors', {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ message: error.message, stack: error.stack, digest: error.digest, url: window.location.href }),
    }).catch(() => undefined);
  }, [error]);

  return (
    <main className="min-h-[50vh] grid place-items-center p-6" role="alert">
      <div className="max-w-lg rounded-xl border border-border bg-secondary p-6 text-center">
        <h2 className="text-xl font-semibold">页面暂时无法显示</h2>
        <p className="mt-2 text-sm text-text-muted">错误已记录。你可以重试；若问题持续，请将错误编号提供给管理员。</p>
        {error.digest && <code className="mt-3 block text-xs">{error.digest}</code>}
        <button type="button" onClick={reset} className="mt-5 rounded-lg bg-accent px-4 py-2 text-white focus-visible:outline focus-visible:outline-2">重试</button>
      </div>
    </main>
  );
}
