'use client';

import { useEffect, useState } from 'react';
import api from '@/lib/api';

type Package = { id: string; slug: string; version: string; status: string; artifact_sha256: string; scan_report?: { safe?: boolean; findings?: string[] } };

export default function MarketplaceReviewPanel() {
  const [packages, setPackages] = useState<Package[]>([]);
  const load = () => api.get('/marketplace/packages/review').then(r => setPackages(Array.isArray(r.data) ? r.data : []));
  const review = async (id: string, status: 'approved' | 'rejected') => { await api.put(`/marketplace/packages/${id}/review`, { status }); await load(); };
  useEffect(() => { void load(); }, []);
  return <section className="rounded-card border border-border bg-card p-4">
    <div className="mb-3 flex justify-between"><div><h2 className="font-semibold">Plugin review</h2><p className="text-xs text-text-muted">Signed and statically scanned quarantine packages</p></div><button type="button" onClick={load} className="rounded bg-tertiary px-3 py-1.5 text-xs">Refresh</button></div>
    {packages.length === 0 ? <p className="py-6 text-center text-sm text-text-muted">No packages awaiting review.</p> : <div className="space-y-2">{packages.map(p => <div key={p.id} className="flex justify-between gap-3 rounded border border-border p-3"><div><div className="font-medium">{p.slug} <span className="text-text-muted">v{p.version}</span></div><div className="font-mono text-xs text-text-muted">{p.artifact_sha256}</div><div className="text-xs">Status: {p.status} · Scan: {p.scan_report?.safe ? 'safe' : 'review'}</div></div><div className="flex gap-2"><button type="button" onClick={() => review(p.id, 'approved')} className="rounded bg-success px-3 py-1 text-xs text-white">Approve</button><button type="button" onClick={() => review(p.id, 'rejected')} className="rounded bg-danger px-3 py-1 text-xs text-white">Reject</button></div></div>)}</div>}
  </section>;
}
